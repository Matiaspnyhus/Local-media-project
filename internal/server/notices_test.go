package server

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// notices is what the first screen tells the owner, by the id of each.
func (e *env) notices(c *http.Cookie) map[string]notice {
	e.t.Helper()
	var home struct{ Notices []notice }
	decode(e.t, e.do("GET", "/api/home", remote, c, nil), &home)
	out := map[string]notice{}
	for _, n := range home.Notices {
		out[n.ID] = n
		for _, word := range []string{"database", "SQL", "metadata", "scan "} {
			if strings.Contains(n.Text, word) {
				e.t.Errorf("the owner is told %q", n.Text)
			}
		}
	}
	return out
}

func (e *env) logged(line string) int {
	return strings.Count(string(e.s.log.tail(1<<20)), line)
}

// The disk with the program's own files fills up while somebody watches.
// The disk is a pretended one (the file may not grow any more), the answer
// is SQLite's own.
func TestTheDiskIsFull(t *testing.T) {
	e, c := showEnv(t)
	bo := e.member("bo")
	film := e.firstItem(c, "Amélie")
	e.s.db.SetMaxOpenConns(1) // the limit belongs to a connection
	run := func(q string) {
		t.Helper()
		if _, err := e.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Whatever is saved needs more room than there is.
	run(`CREATE TABLE ballast(x)`)
	for _, on := range []string{"INSERT ON progress", "UPDATE ON progress", "INSERT ON settings", "UPDATE ON settings"} {
		run(`CREATE TRIGGER "` + on + `" AFTER ` + on + ` BEGIN DELETE FROM ballast; INSERT INTO ballast VALUES(zeroblob(3000000)); END`)
	}
	e.report(bo, film, 600_000, 7_200_000, 10_000)
	run(`DELETE FROM ballast`)
	run(`VACUUM`)
	var pages int
	e.s.db.QueryRow(`PRAGMA page_count`).Scan(&pages)
	run(fmt.Sprintf(`PRAGMA max_page_count=%d`, pages+10))

	if n := e.notices(c); len(n) != 0 {
		t.Errorf("told before anything is the matter: %+v", n)
	}
	report := map[string]int64{"positionMs": 900_000, "durationMs": 7_200_000, "playedMs": 10_000}
	for range 5 {
		if why := e.says(500, "PUT", "/api/items/"+film+"/progress", bo, report); !strings.Contains(why, "could not be saved") || !strings.Contains(why, "is full") {
			t.Errorf("the viewer is told %q", why)
		}
		report["positionMs"] += 10_000
	}
	if why := e.says(500, "PUT", "/api/items/"+film+"/watched", bo, map[string]bool{"watched": true}); !strings.Contains(why, "is full") {
		t.Errorf("the viewer is told %q", why)
	}
	if n := e.logged("what is watched cannot be saved"); n != 1 {
		t.Errorf("the log says it %d times", n)
	}
	n := e.notices(c)["saving"]
	if !strings.Contains(n.Text, "is full") || n.Done || n.At < time.Now().Unix()-60 {
		t.Errorf("the owner is told %+v", n)
	}
	if got := e.notices(bo); len(got) != 0 {
		t.Errorf("somebody else is told %+v", got)
	}
	e.says(404, "DELETE", "/api/notices/saving", c, nil)

	// It is still full a minute later, and then it is not. Nobody is
	// watching any more.
	e.later(saveEvery)
	e.s.saveIfDue()
	if _, still := e.notices(c)["saving"]; !still {
		t.Error("the message has gone, and the disk is still full")
	}
	run(`PRAGMA max_page_count=1000000`)
	e.later(saveEvery)
	e.s.saveIfDue()
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("there is room again, and the owner is told %+v", n)
	}
	if n := e.logged("can be saved again"); n != 1 {
		t.Errorf("the log says %d times that it is over", n)
	}
	e.report(bo, film, 1_000_000, 7_200_000, 10_000)
	if at := e.resumesAt(bo, film); at != 1_000_000 {
		t.Errorf("the film carries on at %d", at)
	}
}

// The program finds its database damaged when it starts, and uses the
// newest copy. The owner reads it once, and puts it away.
func TestTheOwnerIsToldThatACopyIsInUse(t *testing.T) {
	e, c := showEnv(t)
	film := e.firstItem(c, "Amélie")
	e.report(c, film, 2_400_000, 7_200_000, 10_000)
	e.s.tend() // makes the day's copy
	if n := e.logged("copy of what has been watched was made"); n != 1 {
		t.Fatalf("the log says %d times that a copy was made", n)
	}
	e.report(c, film, 3_000_000, 7_200_000, 10_000)
	made := time.Now()
	data := e.s.dataDir
	e.s.Close()
	e.s.db.Close()
	path := filepath.Join(data, db.FileName)
	os.WriteFile(path, []byte(strings.Repeat("no longer what it was ", 5000)), 0o600)
	os.Remove(path + "-wal")

	d, err := db.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if e.s, err = New(Config{DB: d, DataDir: data, Version: "test", Port: 8177}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.s.Close() })
	if at := e.resumesAt(c, film); at != 2_400_000 { // signed in as before, too
		t.Errorf("the film carries on at %d", at)
	}
	n := e.notices(c)["copy"]
	for _, part := range []string{"was damaged", "A copy of it from " + made.Format("2 January 2006 at "), "not remembered", "kept, in Local Media's own folder, as localmedia-damaged-"} {
		if !strings.Contains(n.Text, part) {
			t.Errorf("%q does not say %q", n.Text, part)
		}
	}
	if !n.Done || n.At < made.Unix()-60 {
		t.Errorf("%+v", n)
	}
	if got := e.notices(e.member("bo")); len(got) != 0 {
		t.Errorf("somebody else is told %+v", got)
	}
	e.must("put away", e.do("DELETE", "/api/notices/copy", remote, c, nil))
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("after putting it away: %+v", n)
	}
}

// A part of the database is spoilt that has nothing to do with what was
// watched. What the copy lacks of that is read from the damaged file, and
// the owner is told what is true.
func TestTheOwnerIsToldHowMuchCouldStillBeRead(t *testing.T) {
	e, c := showEnv(t)
	film := e.firstItem(c, "Amélie")
	e.report(c, film, 2_400_000, 7_200_000, 10_000)
	e.s.tend() // makes the day's copy
	e.report(c, film, 3_000_000, 7_200_000, 10_000)
	e.s.db.Exec(`UPDATE progress SET updated_at=updated_at+60`)
	var page int64
	e.s.db.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name='items_lookup'`).Scan(&page)
	data := e.s.dataDir
	e.s.Close()
	e.s.db.Close()
	f, err := os.OpenFile(filepath.Join(data, db.FileName), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteAt(make([]byte, 4096), (page-1)*4096)
	f.Close()
	d, err := db.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if e.s, err = New(Config{DB: d, DataDir: data, Version: "test", Port: 8177}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.s.Close() })
	if at := e.resumesAt(c, film); at != 3_000_000 {
		t.Errorf("the film carries on at %d", at)
	}
	is := func(says ...string) {
		t.Helper()
		text := e.notices(c)["copy"].Text
		for _, part := range append(says, "was damaged", "A copy of it from ", "is as it was then", "as localmedia-damaged-") {
			if !strings.Contains(text, part) {
				t.Errorf("%q does not say %q", text, part)
			}
		}
		if len(says) == 1 && strings.Contains(text, "not remembered") {
			t.Errorf("%q says that something is not remembered", text)
		}
	}
	is("What was watched after that could still be read from the damaged file, and is remembered too.")
	e.s.setSetting(db.NoteKey, strings.Replace(e.s.setting(db.NoteKey), `"since":"all"`, `"since":"some"`, 1))
	is("Some of what was watched after that", "The rest is not.")
	e.s.setSetting(db.NoteKey, strings.Replace(e.s.setting(db.NoteKey), `"since":"some"`, `"since":"none"`, 1))
	is("What was watched after that is not remembered.", "")
}

// The part of the database that holds the sign-ins, or the accounts, is
// damaged while the program runs. To be told to sign in, or that the
// password is wrong, would send people to look for the fault with themselves:
// what helps is to start the program again.
func TestSignInsThatCannotBeRead(t *testing.T) {
	for _, table := range []string{"sessions", "users"} {
		t.Run(table, func(t *testing.T) {
			e, c := showEnv(t)
			e.s.tend() // makes the day's copy
			data := e.s.dataDir
			path := filepath.Join(data, db.FileName)
			var page int64
			e.s.db.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name=?`, table).Scan(&page)
			e.s.Close()
			e.s.db.Close()
			well, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			spoilt := append([]byte{}, well...)
			copy(spoilt[(page-1)*4096:page*4096], make([]byte, 4096))
			os.WriteFile(path, spoilt, 0o600)
			start := func(d *sql.DB, err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { d.Close() })
				if e.s, err = New(Config{DB: d, DataDir: data, Version: "test", Port: 8177}); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { e.s.Close() })
			}
			start(sql.Open("sqlite", path)) // as if it had been running all along
			e.s.setupDone.Store(true)

			right := map[string]string{"name": "owner", "password": "a good password"}
			for what, why := range map[string]string{
				"the first screen":         e.says(500, "GET", "/api/home", c, nil),
				"what the page asks first": e.says(500, "GET", "/api/state", c, nil),
				"signing in":               e.says(500, "POST", "/api/login", nil, right),
			} {
				for _, part := range []string{"the accounts is damaged", "Close Local Media on the PC and start it again"} {
					if !strings.Contains(why, part) {
						t.Errorf("%s answers %q, which does not say %q", what, why, part)
					}
				}
			}
			if n := e.logged("could not look up who is signed in"); n != 1 {
				t.Errorf("the log says it %d times", n)
			}
			// Nobody was wrong, so nobody is made to wait ten minutes.
			for range 12 {
				e.says(500, "POST", "/api/login", nil, right)
			}

			// And that is what helps.
			e.s.Close()
			e.s.db.Close()
			start(db.Open(data))
			e.must("the first screen", e.do("GET", "/api/home", remote, c, nil))
			e.must("signing in", e.do("POST", "/api/login", remote, nil, right))
			if n := e.notices(c)["copy"]; !strings.Contains(n.Text, "was damaged") {
				t.Errorf("the owner is told %+v", n)
			}
			// Somebody who is not signed in is still told just that.
			if why := e.says(401, "GET", "/api/home", &http.Cookie{Name: cookieName, Value: "nobody's"}, nil); why != "Please sign in." {
				t.Errorf("without a sign-in: %q", why)
			}
			e.says(401, "POST", "/api/login", nil, map[string]string{"name": "nobody", "password": "a good password"})
		})
	}
}

// The database is damaged while the program runs. Viewers may notice nothing
// for weeks, but there are no new copies from then on.
func TestTheDaysCopyFindsTheDatabaseDamaged(t *testing.T) {
	e, c := showEnv(t)
	other := filepath.Join(t.TempDir(), "damaged.db")
	os.WriteFile(other, []byte(strings.Repeat("no longer what it was ", 5000)), 0o600)
	d, err := sql.Open("sqlite", other)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	_, broken := d.Exec(`SELECT * FROM sqlite_schema`)
	if db.Cause(broken) != db.Damaged {
		t.Fatalf("%v is not an error about a damaged database", broken)
	}
	e.s.copied("", broken)
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("there is no copy to go back to, and the owner is told %+v", n)
	}
	made := time.Now()
	if _, err := db.CopyIfDue(e.s.db, e.s.dataDir, made); err != nil {
		t.Fatal(err)
	}
	e.s.copied("", broken)
	n := e.notices(c)["damaged"]
	if !strings.Contains(n.Text, "is damaged") || !strings.Contains(n.Text, "from "+made.Format("2 January 2006 at ")) || n.Done || n.At < made.Unix()-60 {
		t.Errorf("the owner is told %+v", n)
	}
	if n := e.logged("could not copy what has been watched"); n != 1 {
		t.Errorf("the log says it %d times", n)
	}
	e.s.copied("", errors.New("the network has gone")) // says nothing about it
	if _, still := e.notices(c)["damaged"]; !still {
		t.Error("another failure has made the owner's message go away")
	}
	e.s.copied("a copy.db", nil)
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("a good copy could be made, and the owner is told %+v", n)
	}
}

// Something on the PC keeps the inspector from starting. No film is taken
// for broken, and the owner hears of it.
func TestAnInspectorThatDoesNotRun(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("the stand-in for the inspector is a shell script")
	}
	e, c := showEnv(t)
	bin := filepath.Join(t.TempDir(), "ffprobe")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho blocked >&2\nexit 126\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.s.ffprobe = bin
	e.s.InspectNow()
	if n := e.notices(c)["inspecting"]; !strings.Contains(n.Text, "does not run on this PC") || n.Done {
		t.Errorf("the owner is told %+v", n)
	}
	var out struct {
		Files []any
		Total int
	}
	decode(t, e.do("GET", "/api/libraries/unreadable", remote, c, nil), &out)
	if out.Files == nil || len(out.Files) != 0 || out.Total != 0 {
		t.Errorf("files are blamed for it: %+v", out)
	}
	// It runs again, and says of these files that they are no videos.
	os.WriteFile(bin, []byte("#!/bin/sh\ncase \"$*\" in *-version*) echo ffprobe version 7;; *) echo '{}'; exit 1;; esac\n"), 0o755)
	e.s.InspectNow()
	if n := e.notices(c); len(n) != 0 {
		t.Errorf("it runs again, and the owner is told %+v", n)
	}
	var bad struct {
		Files []struct {
			Folder, Path string
			Again        int64
		}
		Total int
	}
	decode(t, e.do("GET", "/api/libraries/unreadable", remote, c, nil), &bad)
	if bad.Total != 9 || len(bad.Files) != 9 || bad.Files[0].Folder == "" || bad.Files[0].Path == "" || bad.Files[0].Again < time.Now().Unix() {
		t.Errorf("the names of the files that cannot be read: %+v", bad)
	}
	// (They would be tried again in an hour.) The owner does not want to
	// wait for that.
	os.WriteFile(bin, []byte("#!/bin/sh\ncase \"$*\" in *-version*) echo ffprobe version 7;; *) echo '{\"streams\":[{\"index\":0,\"codec_type\":\"video\",\"codec_name\":\"h264\"}],\"format\":{\"format_name\":\"matroska\",\"duration\":\"60\"}}';; esac\n"), 0o755)
	e.s.InspectNow()
	if _, failed, _ := library.Pending(e.s.db); failed != 9 {
		t.Errorf("%d files are still held to be unreadable before they are due", failed)
	}
	var again struct{ Trying int }
	decode(t, e.do("POST", "/api/libraries/unreadable", remote, c, nil), &again)
	for range 500 {
		if _, failed, _ := library.Pending(e.s.db); failed == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	decode(t, e.do("GET", "/api/libraries/unreadable", remote, c, nil), &out)
	if again.Trying != 9 || out.Total != 0 || len(out.Files) != 0 {
		t.Errorf("tried again (%d of them), there are still %d that cannot be read", again.Trying, out.Total)
	}
}
