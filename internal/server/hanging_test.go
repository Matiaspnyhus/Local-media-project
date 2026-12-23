package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// soon fails the test if something takes longer than a person would wait.
func soon[T any](t *testing.T, what string, do func() T) T {
	t.Helper()
	done := make(chan T, 1)
	go func() { done <- do() }()
	select {
	case v := <-done:
		return v
	case <-time.After(20 * time.Second):
		t.Fatalf("%s: nothing after 20 seconds", what)
		panic("not reached")
	}
}

// Something that has the library folders and hangs keeps nobody waiting once
// the program is being closed, and does not keep it from being closed.
func TestNothingThatHangsKeepsTheProgramFromClosing(t *testing.T) {
	was := closePatience
	closePatience = 500 * time.Millisecond
	t.Cleanup(func() { closePatience = was })
	e := newEnv(t)
	c := e.setup()
	id := e.folders(c).Libraries[0].ID
	more := t.TempDir()

	hangs, begun := make(chan struct{}), make(chan struct{})
	e.s.background.Add(1)
	go func() {
		defer e.s.background.Done()
		e.s.looking(func(ctx context.Context) error {
			close(begun)
			<-hangs // whatever it is, it does not even hear that it is to end
			return nil
		})
	}()
	<-begun
	e.s.KeepLooking() // it waits for the same
	answers := make(chan *httptest.ResponseRecorder, 3)
	go func() { answers <- e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": more}) }()
	go func() { answers <- e.do("DELETE", "/api/libraries/"+id, remote, c, nil) }()
	go func() { answers <- e.do("POST", "/api/libraries/scan", remote, c, nil) }()
	time.Sleep(100 * time.Millisecond)
	select {
	case w := <-answers:
		t.Fatalf("it did not wait, so this proves nothing: %d %s", w.Code, w.Body)
	default:
	}
	soon(t, "closing", func() error { return e.s.Close() })
	for range 3 {
		w := soon(t, "an answer to somebody who waited", func() *httptest.ResponseRecorder { return <-answers })
		var out struct{ Error string }
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code < 500 || !strings.Contains(out.Error, "Local Media is being closed") {
			t.Errorf("%d %s", w.Code, w.Body)
		}
	}
	close(hangs)
}

// While the folder chosen at setup is looked through for the first time,
// which can take minutes, the program can be closed.
func TestTheFirstLookEndsWhenTheProgramIsClosed(t *testing.T) {
	was := look
	t.Cleanup(func() { look = was })
	began := make(chan struct{})
	look = func(ctx context.Context, d *sql.DB, id string) (library.ScanResult, error) {
		close(began)
		<-ctx.Done() // a large folder on a slow drive
		return library.ScanResult{}, ctx.Err()
	}
	e := newEnv(t)
	setUp := make(chan int, 1)
	go func() {
		setUp <- e.do("POST", "/api/setup", local, nil, map[string]string{"name": "owner", "password": "a good password", "folder": e.media}).Code
	}()
	soon(t, "the first look", func() bool { <-began; return true })
	if !e.s.setupDone.Load() {
		t.Error("the first look goes on, and the account is not there yet")
	}
	e.s.KeepLooking() // it waits for its turn
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	soon(t, "closing", func() error { return e.s.Close() })
	if took := time.Since(start); took > closePatience/2 {
		t.Errorf("closing took %v: something had to be given up", took)
	}
	soon(t, "the answer to setup", func() int { return <-setUp })
}

// Setup that fails leaves nothing behind: neither an account without a
// folder nor a folder without an account.
func TestSetupIsDoneOnceAndAsAWhole(t *testing.T) {
	e := newEnv(t)
	set := func(folder string) *httptest.ResponseRecorder {
		return e.do("POST", "/api/setup", local, nil, map[string]string{"name": "owner", "password": "a good password", "folder": folder})
	}
	for folder, want := range map[string]string{filepath.Join(e.media, "none"): "That folder cannot be opened.", e.s.dataDir: "That is the folder Local Media keeps its own things in."} {
		if w := set(folder); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%d %s", w.Code, w.Body)
		}
	}
	rows := func(table string) (n int) {
		e.s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n)
		return n
	}
	if rows("users") != 0 || rows("libraries") != 0 || e.s.setupDone.Load() {
		t.Errorf("after setups that failed: %d accounts, %d folders", rows("users"), rows("libraries"))
	}
	codes := make(chan int, 4)
	for range 4 {
		go func() { codes <- set(e.media).Code }()
	}
	done := 0
	for range 4 {
		if code := <-codes; code == 200 {
			done++
		} else if code != http.StatusConflict {
			t.Errorf("a second setup at the same moment: %d", code)
		}
	}
	if done != 1 || rows("users") != 1 || rows("libraries") != 1 {
		t.Errorf("%d setups, %d accounts, %d folders", done, rows("users"), rows("libraries"))
	}
}

// A full disk is said to be one, wherever it shows. (The disk is a pretended
// one: the database may not grow any more. The answer is SQLite's own.)
func TestAFullDiskIsNotBlamedOnTheFolder(t *testing.T) {
	e, c := showEnv(t)
	id := e.folders(c).Libraries[0].ID
	more := t.TempDir()
	os.WriteFile(filepath.Join(more, "Quiet Harbour (2011).mkv"), []byte("a quiet harbour"), 0o644)
	os.WriteFile(filepath.Join(e.media, "New Film (2020).mkv"), []byte("a new film"), 0o644)
	e.s.db.SetMaxOpenConns(1) // the limit belongs to a connection
	run := func(q string) {
		t.Helper()
		if _, err := e.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Whatever is written needs more room than there is.
	run(`CREATE TABLE ballast(x)`)
	for _, on := range []string{"INSERT ON libraries", "UPDATE ON libraries", "DELETE ON libraries", "INSERT ON files", "INSERT ON sessions", "UPDATE ON settings", "INSERT ON settings"} {
		run(`CREATE TRIGGER "` + on + `" AFTER ` + on + ` BEGIN DELETE FROM ballast; INSERT INTO ballast VALUES(zeroblob(3000000)); END`)
	}
	var pages int
	e.s.db.QueryRow(`PRAGMA page_count`).Scan(&pages)
	run(`PRAGMA max_page_count=` + strconv.Itoa(pages+10))
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("told before anything is the matter: %+v", n)
	}

	// Looking for new films comes first: nobody has lost a place yet, and
	// the owner is told all the same.
	full := func(why string) {
		t.Helper()
		if !strings.Contains(why, "is full") || strings.Contains(why, "already in the library") || strings.Contains(why, "atabase") {
			t.Errorf("the owner is told %q", why)
		}
	}
	full(e.says(500, "POST", "/api/libraries/scan", c, nil))
	if n := e.notices(c)["saving"]; !strings.Contains(n.Text, "is full") {
		t.Errorf("the first screen says %+v", n)
	}
	// A film that was moved cannot be found again as long as that lasts.
	film := e.firstItem(c, "clip")
	rename(t, filepath.Join(e.media, "clip.mp4"), filepath.Join(e.media, "clip again.mp4"))
	full(e.says(404, "POST", "/api/items/"+film+"/play", c, nil))
	full(e.says(500, "POST", "/api/libraries", c, map[string]string{"folder": more}))
	full(e.says(500, "DELETE", "/api/libraries/"+id, c, nil))
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.CopyFS(moved, os.DirFS(e.media)); err != nil {
		t.Fatal(err)
	}
	full(e.says(500, "POST", "/api/libraries/"+id+"/moved", c, map[string]string{"folder": moved}))
	w := e.do("POST", "/api/login", "192.168.1.71:1", nil, map[string]string{"name": "owner", "password": "a good password"})
	if w.Code != 500 {
		t.Errorf("signing in: %d", w.Code)
	}
	full(w.Body.String())
	if list := e.folders(c).Libraries; len(list) != 1 || list[0].Path != e.media {
		t.Errorf("the folders are now %+v", list)
	}

	// There is room again.
	rename(t, filepath.Join(e.media, "clip again.mp4"), filepath.Join(e.media, "clip.mp4"))
	run(`PRAGMA max_page_count=1000000`)
	e.later(saveEvery)
	e.s.saveIfDue()
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("there is room again, and the owner is told %+v", n)
	}
	var out struct{ Scan library.ScanResult }
	decode(t, e.do("POST", "/api/libraries/scan", remote, c, nil), &out)
	if out.Scan.Added != 1 {
		t.Errorf("the new film: %+v", out.Scan)
	}
}

// Somebody who signs in may be the first to notice that the disk is full. They
// can do nothing about it, so the owner is told as well.
func TestTheOwnerIsToldWhenAFullDiskKeepsOthersOut(t *testing.T) {
	e, c := showEnv(t)
	e.s.db.SetMaxOpenConns(1) // the limit belongs to a connection
	for _, q := range []string{
		`CREATE TABLE ballast(x)`,
		`CREATE TRIGGER heavy AFTER INSERT ON sessions BEGIN DELETE FROM ballast; INSERT INTO ballast VALUES(zeroblob(3000000)); END`,
	} {
		if _, err := e.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var pages int
	e.s.db.QueryRow(`PRAGMA page_count`).Scan(&pages)
	if _, err := e.s.db.Exec(`PRAGMA max_page_count=` + strconv.Itoa(pages+10)); err != nil {
		t.Fatal(err)
	}
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("told before anything is the matter: %+v", n)
	}
	if why := e.says(500, "POST", "/api/login", nil, map[string]string{"name": "owner", "password": "a good password"}); !strings.Contains(why, "Nobody can be signed in") || !strings.Contains(why, "is full") {
		t.Errorf("whoever signs in is told %q", why)
	}
	if n := e.notices(c)["saving"]; !strings.Contains(n.Text, "is full") {
		t.Errorf("the owner is told %+v", n)
	}
}

// Windows: another drive has the letter now, and there is a folder of the
// same name on it. The film is not in it, and has not been moved either.
func TestAFilmWhoseLetterHasAnotherDrive(t *testing.T) {
	e, c := showEnv(t)
	film := e.firstItem(c, "clip")
	rename(t, filepath.Join(e.media, "clip.mp4"), filepath.Join(t.TempDir(), "clip.mp4"))
	if _, err := e.s.db.Exec(`UPDATE libraries SET away_since=1, away_why=?`, library.Another); err != nil {
		t.Fatal(err)
	}
	why := e.says(404, "POST", "/api/items/"+film+"/play", c, nil)
	if !strings.Contains(why, "Another drive has the letter") || strings.Contains(why, "deleted") {
		t.Errorf("Play says %q", why)
	}
}
