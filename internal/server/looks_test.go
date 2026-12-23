package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// shelf says in one line what the library lists: the films, then the shows
// with how many episodes were watched of how many. What cannot be reached
// now has a "!".
func (e *env) shelf(c *http.Cookie) string {
	e.t.Helper()
	mark := map[bool]string{true: "!"}
	var films struct{ Items []itemView }
	var shows struct{ Shows []showView }
	decode(e.t, e.do("GET", "/api/movies", remote, c, nil), &films)
	decode(e.t, e.do("GET", "/api/shows", remote, c, nil), &shows)
	var out []string
	for _, v := range films.Items {
		out = append(out, v.Title+mark[v.Away])
	}
	for _, v := range shows.Shows {
		out = append(out, fmt.Sprintf("%s %d/%d%s", v.Title, v.Watched, v.Episodes, mark[v.Away]))
	}
	return strings.Join(out, ", ")
}

type foldersOut struct {
	Libraries []struct {
		ID, Path string
		Files    int
		folderState
	}
}

func (e *env) folders(c *http.Cookie) foldersOut {
	e.t.Helper()
	var out foldersOut
	decode(e.t, e.do("GET", "/api/libraries", remote, c, nil), &out)
	return out
}

// says sends a request that must be refused, and returns the words the
// viewer is shown.
func (e *env) says(status int, method, target string, c *http.Cookie, body any) string {
	e.t.Helper()
	w := e.do(method, target, remote, c, body)
	var out struct{ Error string }
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != status || out.Error == "" {
		e.t.Errorf("%s %s: %d %s, want %d and a reason", method, target, w.Code, w.Body, status)
	}
	return out.Error
}

func (e *env) must(what string, w interface{ Result() *http.Response }) {
	e.t.Helper()
	if code := w.Result().StatusCode; code != 200 {
		e.t.Fatalf("%s: %d", what, code)
	}
}

func rename(t *testing.T, from, to string) {
	t.Helper()
	err := os.Rename(from, to)
	for i := 0; i < 200 && err != nil; i++ {
		// Windows does not rename a folder while somebody is reading it, and
		// in some of the tests the program may be.
		time.Sleep(20 * time.Millisecond)
		err = os.Rename(from, to)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// later moves the server's clock for the things it does by itself.
func (e *env) later(by time.Duration) {
	was := e.s.keep.now
	e.s.keep.now = func() time.Time { return was().Add(by) }
}

// A drive is unplugged, and plugged in again.
func TestADriveIsAwayAndComesBack(t *testing.T) {
	e, c := showEnv(t)
	e.s.tend()
	film, two := e.firstItem(c, "Amélie"), e.episode(c, "Good Show", 1, 2).ID
	e.report(c, film, 2_400_000, 7_200_000, 10_000)
	e.must("mark", e.do("PUT", "/api/items/"+e.episode(c, "Good Show", 1, 1).ID+"/watched", remote, c, map[string]bool{"watched": true}))
	all, screens := e.shelf(c), e.screens(c)
	if all != "Amélie, clip, Some Movie, Good Show 1/5, Other Show 0/1" {
		t.Fatal(all)
	}

	off := e.media + "-off"
	rename(t, e.media, off)
	// Nobody has looked yet, and somebody presses Play. They are told what
	// is the matter, and the folder is looked at.
	if why := e.says(404, "POST", "/api/items/"+film+"/play", c, nil); !strings.Contains(why, "This film cannot be played now") || !strings.Contains(why, "drive is probably not connected") {
		t.Errorf("Play says %q", why)
	}
	e.later(askEvery)
	e.s.tend()
	if got, want := e.shelf(c), "Amélie!, clip!, Some Movie!, Good Show 1/5!, Other Show 0/1!"; got != want {
		t.Errorf("the drive is away:\n got %s\nwant %s", got, want)
	}
	if got := e.screens(c); got != screens {
		t.Errorf("what was watched, while the drive is away:\n got %s\nwant %s", got, screens)
	}
	for _, target := range []string{"/api/items/" + two + "/handoff", "/api/items/" + two + "/handoff.xspf"} {
		if why := e.says(404, "GET", target, c, nil); !strings.Contains(why, "This episode cannot be played now") {
			t.Errorf("%s says %q", target, why)
		}
	}
	var home struct {
		homeOut
		Away []folderState
	}
	decode(t, e.do("GET", "/api/home", remote, e.member("bo"), nil), &home)
	if len(home.Away) != 1 || home.Away[0].State != "away" || home.Away[0].Since < time.Now().Unix()-60 || home.Away[0].Why == "" || home.Away[0].Away != 9 {
		t.Errorf("the first screen says of the folder: %+v", home.Away)
	}
	if home.Counts["movies"] != 3 || home.Counts["shows"] != 2 {
		t.Errorf("the first screen counts %v", home.Counts)
	}
	list := e.folders(c).Libraries
	if len(list) != 1 || list[0].State != "away" || list[0].Files != 9 || list[0].Why == "" || list[0].Path != e.media {
		t.Errorf("the owner's list says %+v", list)
	}

	// It is asked every few seconds whether it is back.
	e.later(askEvery)
	e.s.tend()
	if got := e.folders(c).Libraries[0].State; got != "away" {
		t.Errorf("the folder is %s, and nobody has plugged it in", got)
	}
	rename(t, off, e.media)
	e.must("Play before anybody has noticed that the drive is back", e.do("POST", "/api/items/"+film+"/play", remote, c, nil))
	e.later(askEvery)
	e.s.tend()
	if got := e.shelf(c); got != all {
		t.Errorf("the drive is back:\n got %s\nwant %s", got, all)
	}
	if got := e.screens(c); got != screens {
		t.Errorf("what was watched, after the drive is back:\n got %s\nwant %s", got, screens)
	}
	if got := e.folders(c).Libraries[0]; got.State != "here" || got.Since != 0 || got.Why != "" || got.Away != 0 {
		t.Errorf("the owner's list says %+v", got)
	}
	// The log says it once each, and names no folder: it goes into the
	// file the owner sends.
	log := string(e.s.log.tail(1 << 20))
	for _, line := range []string{"cannot be reached (gone)", "can be reached again"} {
		if n := strings.Count(log, line); n != 1 {
			t.Errorf("%q is %d times in the log", line, n)
		}
	}
	if strings.Contains(log, filepath.Base(e.media)) {
		t.Error("the log names the library folder")
	}
}

// The loop itself, at a quicker pace: nobody asks for anything.
func TestTheLibraryIsLookedAfterByItself(t *testing.T) {
	was := askEvery
	askEvery = 20 * time.Millisecond
	t.Cleanup(func() { askEvery = was })
	e, c := showEnv(t)
	e.s.KeepLooking()
	t.Cleanup(func() { e.s.Close() }) // before askEvery is put back
	soon := func(what, want string) {
		t.Helper()
		var got string
		for range 500 {
			if got = e.shelf(c); got == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s:\n got %s\nwant %s", what, got, want)
	}
	const all = "Amélie, clip, Some Movie, Good Show 0/5, Other Show 0/1"
	soon("at first", all)
	off := e.media + "-off"
	rename(t, e.media, off)
	e.says(404, "POST", "/api/items/"+e.firstItem(c, "clip")+"/play", c, nil)
	soon("the drive is away", "Amélie!, clip!, Some Movie!, Good Show 0/5!, Other Show 0/1!")
	rename(t, off, e.media)
	soon("the drive is back", all)
}

// Films that are gone, not out of reach, leave the lists.
func TestOnlyWhatIsThereIsListed(t *testing.T) {
	e, c := showEnv(t)
	watched := func(id string) {
		t.Helper()
		e.must("mark", e.do("PUT", "/api/items/"+id+"/watched", remote, c, map[string]bool{"watched": true}))
	}
	watched(e.episode(c, "Good Show", 1, 1).ID)
	var shows struct{ Shows []showView }
	decode(t, e.do("GET", "/api/shows", remote, c, nil), &shows)
	other := shows.Shows[1].ID
	remove := func(rel string) {
		t.Helper()
		if err := os.Remove(filepath.Join(e.media, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	is := func(when, shelf, screens string) {
		t.Helper()
		e.s.ScanAll()
		if got := e.shelf(c); got != shelf {
			t.Errorf("%s:\n got %s\nwant %s", when, got, shelf)
		}
		if got := e.screens(c); got != screens {
			t.Errorf("%s:\n got %s\nwant %s", when, got, screens)
		}
	}
	is("at first", "Amélie, clip, Some Movie, Good Show 1/5, Other Show 0/1", "next S1E2 watched 1/5 0/1")
	remove("TV/Other Show/Season 01/Other Show - S01E01.mkv")
	is("a show without a file", "Amélie, clip, Some Movie, Good Show 1/5", "next S1E2 watched 1/5")
	e.says(404, "GET", "/api/shows/"+other, c, nil)
	remove("TV/Good Show/Season 01/Good Show - S01E02.mkv")
	is("the next episode is gone", "Amélie, clip, Some Movie, Good Show 1/4", "next S1E3 watched 1/4")
	remove("TV/Good Show/Season 01/Good Show - S01E01.mkv")
	is("the one watched last was deleted", "Amélie, clip, Some Movie, Good Show 0/3", "next S1E3 watched 0/3")
	third := e.episode(c, "Good Show", 1, 3).ID
	e.report(c, third, 600_000, 1_200_000, 10_000)
	is("in the middle of the third", "Amélie, clip, Some Movie, Good Show 0/3", "S1E3 at 600s next watched 0/3")
	remove("TV/Good Show/Season 01/Good Show - S01E03.mkv")
	is("the one they were in the middle of was deleted", "Amélie, clip, Some Movie, Good Show 0/2", "next S2E1 watched 0/2")
	if why := e.says(404, "POST", "/api/items/"+third+"/play", c, nil); !strings.Contains(why, "not in its folder any more") {
		t.Errorf("Play says %q", why)
	}
	var home homeOut
	decode(t, e.do("GET", "/api/home", remote, c, nil), &home)
	if home.Counts["movies"] != 3 || home.Counts["shows"] != 1 {
		t.Errorf("the first screen counts %v", home.Counts)
	}
}

// Of a film's two copies, one is on a drive that is not connected. The
// lists and Play go by the other.
func TestACopyOnAnotherDrive(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	more := t.TempDir()
	os.WriteFile(filepath.Join(more, "Some.Movie.mkv"), []byte("mkvdata, and more of it"), 0o644)
	e.must("add", e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": more}))
	// (The same name in another library folder is a film of its own, unless
	// the content is the same. Here the two are made one by hand.)
	if _, err := e.s.db.Exec(`UPDATE versions SET item_id=(SELECT id FROM items WHERE title='Some Movie' ORDER BY rowid LIMIT 1) WHERE item_id IN (SELECT id FROM items WHERE title='Some Movie')`); err != nil {
		t.Fatal(err)
	}
	if got := e.shelf(c); got != "clip, Some Movie" {
		t.Fatal(got)
	}
	film := e.firstItem(c, "Some Movie")
	fetched := func() string {
		t.Helper()
		var p playOut
		decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &p)
		return e.do("GET", p.URL, remote, nil, nil).Body.String()
	}
	if got := fetched(); got != "mkvdata, and more of it" {
		t.Errorf("the larger copy is there, and Play gives %q", got)
	}
	off := more + "-off"
	rename(t, more, off)
	t.Cleanup(func() { rename(t, off, more) }) // where the test's own tidying looks for it
	for _, when := range []string{"before anybody has noticed", "after a look"} {
		if got := fetched(); got != "mkvdata" {
			t.Errorf("%s, Play gives %q", when, got)
		}
		if w := e.do("GET", "/api/items/"+film+"/handoff", remote, c, nil); w.Code != 200 && when == "after a look" {
			t.Errorf("%s, another player gets %d %s", when, w.Code, w.Body)
		}
		if got := e.shelf(c); got != "clip, Some Movie" {
			t.Errorf("%s, the list says %s", when, got)
		}
		e.s.ScanAll()
	}
}

func TestTheOwnerChangesTheLibraryFolders(t *testing.T) {
	e, c := showEnv(t)
	bo := e.member("bo")
	id := e.folders(c).Libraries[0].ID
	e.report(bo, e.firstItem(c, "Amélie"), 2_400_000, 7_200_000, 10_000)
	before := e.shelf(c)

	// A folder in a folder.
	for folder, want := range map[string]string{
		filepath.Join(e.media, "TV"):   "is inside",
		filepath.Dir(e.media):          "is inside that folder",
		e.media:                        "already in the library",
		filepath.Join(e.media, "none"): "cannot be opened",
		e.s.dataDir:                    "Local Media keeps its own things in",
		"":                             "Choose a folder",
	} {
		if why := e.says(400, "POST", "/api/libraries", c, map[string]string{"folder": folder}); !strings.Contains(why, want) || !regexp.MustCompile(`^[A-Z“].*\.$`).MatchString(why) {
			t.Errorf("adding %q: %q", folder, why)
		}
	}
	if n := len(e.folders(c).Libraries); n != 1 {
		t.Errorf("%d folders after that", n)
	}

	// One more, with a film in it.
	more := t.TempDir()
	os.WriteFile(filepath.Join(more, "Quiet Harbour (2011).mkv"), []byte("a quiet harbour"), 0o644)
	var added struct {
		ID   string
		Scan library.ScanResult
	}
	decode(t, e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": more}), &added)
	if added.Scan.Added != 1 || added.ID == "" {
		t.Errorf("adding a folder answers %+v", added)
	}
	if got := e.shelf(c); !strings.Contains(got, "Quiet Harbour") {
		t.Error(got)
	}

	// Taken out, and back in: what was watched is there again, and nothing
	// on the disk has changed.
	e.must("take out", e.do("DELETE", "/api/libraries/"+id, remote, c, nil))
	if got := e.shelf(c); got != "Quiet Harbour" {
		t.Errorf("after taking the first folder out: %s", got)
	}
	if got := e.screens(bo); got != "next watched" {
		t.Errorf("after taking the first folder out: %s", got)
	}
	e.says(404, "DELETE", "/api/libraries/"+id, c, nil)
	e.must("put back", e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": e.media}))
	e.must("take out", e.do("DELETE", "/api/libraries/"+added.ID, remote, c, nil))
	if got := e.shelf(c); got != before {
		t.Errorf("after putting it back:\n got %s\nwant %s", got, before)
	}
	if got := e.screens(bo); got != "Amélie at 2400s next watched 0/5 0/1" {
		t.Errorf("after putting it back: %s", got)
	}
	if _, err := os.Stat(filepath.Join(more, "Quiet Harbour (2011).mkv")); err != nil {
		t.Error(err)
	}

	// The folder has got another name.
	id = e.folders(c).Libraries[0].ID
	moved := e.media + " new"
	rename(t, e.media, moved)
	t.Cleanup(func() { rename(t, moved, e.media) })
	move := "/api/libraries/" + id + "/moved"
	if why := e.says(409, "POST", move, c, map[string]string{"folder": more}); !strings.Contains(why, "None of the films") {
		t.Errorf("another folder: %q", why)
	}
	some := t.TempDir()
	os.WriteFile(filepath.Join(some, "clip.mp4"), []byte("0123456789abcdefghij"), 0o644)
	w := e.do("POST", move, remote, c, map[string]string{"folder": some})
	var few struct {
		Error        string
		Known, Found int
		MayInsist    bool
	}
	decode(t, w, &few)
	if w.Code != 409 || few.Known != 9 || few.Found != 1 || !few.MayInsist || !strings.Contains(few.Error, "Only 1 of the 9") {
		t.Errorf("one film out of nine: %d %+v", w.Code, few)
	}
	if got := e.folders(c).Libraries[0]; got.Path != e.media {
		t.Errorf("a refused move has changed the folder to %s", got.Path)
	}
	e.says(400, "POST", move, c, map[string]string{"folder": filepath.Join(moved, "none")})
	e.says(400, "POST", move, c, map[string]string{})
	e.says(404, "POST", "/api/libraries/"+added.ID+"/moved", c, map[string]string{"folder": moved})
	var done struct {
		Known, Found int
		Scan         library.ScanResult
	}
	decode(t, e.do("POST", move, remote, c, map[string]string{"folder": moved}), &done)
	if done.Known != 9 || done.Found != 9 || done.Scan.Total != 9 || done.Scan.Added != 0 {
		t.Errorf("the move answers %+v", done)
	}
	if got := e.folders(c).Libraries[0]; got.Path != moved || got.State != "here" || got.ID != id {
		t.Errorf("after the move: %+v", got)
	}
	if got := e.screens(bo); got != "Amélie at 2400s next watched 0/5 0/1" {
		t.Errorf("after the move: %s", got)
	}

	// Only the owner does any of this.
	for _, r := range [][2]string{{"GET", "/api/libraries"}, {"DELETE", "/api/libraries/" + id}, {"POST", move}, {"GET", "/api/libraries/unreadable"}, {"DELETE", "/api/notices/copy"}} {
		e.says(403, r[0], r[1], bo, nil)
	}
}

// A look that takes long does not keep the owner waiting, and is done over
// afterwards.
func TestALookGivesWayToTheOwner(t *testing.T) {
	e := newEnv(t)
	started := make(chan int, 10)
	var round atomic.Int32
	look := make(chan error)
	go func() {
		look <- e.s.looking(func(ctx context.Context) error {
			n := int(round.Add(1))
			started <- n
			if n < 3 {
				<-ctx.Done() // a drive that takes for ever
				return ctx.Err()
			}
			return nil
		})
	}()
	changed := 0
	for n := 1; n <= 2; n++ {
		if got := <-started; got != n {
			t.Fatalf("round %d began instead of %d", got, n)
		}
		done := make(chan bool)
		go func() { e.s.changing(func() { changed++ }); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the owner waits for the look")
		}
	}
	if err := <-look; err != nil || changed != 2 || round.Load() != 3 {
		t.Errorf("%v after %d changes and %d rounds", err, changed, round.Load())
	}
}

// Also when more than one look has been asked for: by the program itself, and
// by somebody on each of two phones.
func TestSeveralLooksGiveWayToTheOwner(t *testing.T) {
	e, c := showEnv(t)
	id := e.folders(c).Libraries[0].ID
	was := look
	t.Cleanup(func() { look = was })
	look = func(ctx context.Context, d *sql.DB, id string) (library.ScanResult, error) {
		select {
		case <-ctx.Done():
			return library.ScanResult{}, ctx.Err()
		case <-time.After(30 * time.Second):
			return library.ScanResult{}, nil
		}
	}
	for range 3 {
		go e.do("POST", "/api/libraries/scan", remote, c, nil)
	}
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	w := e.do("DELETE", "/api/libraries/"+id, remote, c, nil)
	if took := time.Since(start); w.Code != 200 || took > 15*time.Second {
		t.Errorf("taking a folder out: %d after %v", w.Code, took)
	}
}

// A look that fails is told, whatever the reason. "There is no such row" was
// once taken for a folder that has just been taken out: then nobody was told
// that new films no longer appear.
func TestALookThatFailsIsTold(t *testing.T) {
	e, c := showEnv(t)
	was := look
	t.Cleanup(func() { look = was })
	why := error(sql.ErrNoRows)
	look = func(context.Context, *sql.DB, string) (library.ScanResult, error) { return library.ScanResult{}, why }
	if w := e.do("POST", "/api/libraries/scan", remote, c, nil); w.Code != 500 {
		t.Errorf("a look that failed: %d %s", w.Code, w.Body)
	}
	why = library.ErrTakenOut
	if w := e.do("POST", "/api/libraries/scan", remote, c, nil); w.Code != 200 {
		t.Errorf("a folder that has just been taken out: %d %s", w.Code, w.Body)
	}
}

// What a look could not read or found half written is looked at again
// before the next quarter of an hour, less and less often.
func TestWhatALookLeftOpenIsLookedAtAgain(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	id := e.folders(c).Libraries[0].ID
	k := e.s.keep
	at := time.Now()
	k.now = func() time.Time { return at }
	due := func(want bool) {
		t.Helper()
		if got := k.unreadDue(id); got != want {
			t.Errorf("after %v: due %v", time.Until(at).Round(time.Second), got)
		}
	}
	open := library.ScanResult{Unread: 3}
	e.s.noteLook(id, open)
	for _, wait := range []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		at = at.Add(wait - time.Second)
		due(false)
		e.s.noteLook(id, open) // a look for another reason changes nothing
		at = at.Add(time.Second)
		due(true)
		e.s.noteLook(id, open)
	}
	e.s.noteLook(id, library.ScanResult{})
	at = at.Add(time.Hour)
	due(false)
	e.s.noteLook(id, library.ScanResult{Unsettled: true})
	at = at.Add(30 * time.Second)
	due(true)
}

// A film that was still being copied when the look came is seen complete
// a little later, not a quarter of an hour later.
func TestAFilmThatIsBeingCopied(t *testing.T) {
	e := newEnv(t)
	old := time.Now().Add(-time.Hour)
	for _, rel := range []string{"clip.mp4", "Films/Some.Movie.mkv"} {
		os.Chtimes(filepath.Join(e.media, filepath.FromSlash(rel)), old, old)
	}
	c := e.setup()
	e.s.tend()
	film := filepath.Join(e.media, "Films", "Quiet Harbour (2011).mkv")
	os.WriteFile(film, []byte("the first half"), 0o644)
	e.later(lookEvery)
	e.s.tend()
	size := func() (n int) {
		e.s.db.QueryRow(`SELECT size FROM files WHERE rel_path LIKE '%Quiet%' AND missing=0`).Scan(&n)
		return
	}
	if got := size(); got != 14 {
		t.Fatalf("the half-copied film is known with %d bytes", got)
	}
	os.WriteFile(film, []byte("the first half and the second"), 0o644)
	os.Chtimes(film, old, old)
	e.later(againFrom)
	e.s.tend()
	if got := size(); got != 29 {
		t.Errorf("half a minute later it is known with %d bytes", got)
	}
	if got := e.shelf(c); got != "clip, Quiet Harbour, Some Movie" {
		t.Error(got)
	}
	if len(e.s.keep.unread) != 0 {
		t.Error("it will be looked at again and again")
	}
}

// Every list is sent as a list, also when there is nothing on it.
func TestEmptyListsAreLists(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	e.must("take out", e.do("DELETE", "/api/libraries/"+e.folders(c).Libraries[0].ID, remote, c, nil))
	was := homeAddresses
	homeAddresses = func(*Server) []string { return nil }
	t.Cleanup(func() { homeAddresses = was })
	null := regexp.MustCompile(`"\w+":null`)
	may := map[string]bool{`"device":null`: true, `"user":null`: true} // these are not lists
	for _, rt := range e.s.Routes() {
		if rt.Method != "GET" || !strings.HasPrefix(rt.Pattern, "/api/") || strings.Contains(rt.Pattern, "{") {
			continue
		}
		for _, w := range []string{"", "?q=nothing"} {
			for _, found := range null.FindAllString(e.do("GET", rt.Pattern+w, remote, c, nil).Body.String(), -1) {
				if !may[found] {
					t.Errorf("%s sends %s", rt.Pattern, found)
				}
			}
		}
	}
	var home struct {
		homeOut
		Away    []folderState
		Notices []notice
	}
	decode(t, e.do("GET", "/api/home", remote, c, nil), &home)
	if home.Continue == nil || home.NextUp == nil || home.Away == nil || home.Notices == nil {
		t.Errorf("%+v", home)
	}
}

// A film that could not be opened a few times is due again in eight minutes.
// The program sleeps until then, instead of trying every minute.
func TestAFilmThatIsDueLater(t *testing.T) {
	e, _ := showEnv(t)
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := e.s.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(`UPDATE files SET probed=1, probed_size=size, probed_mtime=mtime`)
	due := func() time.Duration {
		e.s.inspect("ffprobe") // (it is not needed: nothing is due)
		k := e.s.keep
		k.mu.Lock()
		defer k.mu.Unlock()
		if k.inspectAt.IsZero() {
			return 0
		}
		return k.inspectAt.Sub(k.now()).Round(time.Minute)
	}
	if in := due(); in != 0 {
		t.Errorf("all is inspected, and something is due in %v", in)
	}
	run(`UPDATE files SET probed=0, tries=4, retry_at=? WHERE rel_path LIKE '%clip%'`, time.Now().Add(8*time.Minute).Unix())
	if in := due(); in != 8*time.Minute {
		t.Errorf("it is due in %v, want 8 minutes", in)
	}
}
