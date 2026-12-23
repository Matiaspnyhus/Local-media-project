package server

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// The published versions whose remains are kept in testdata/left-by. Each
// new one is added when it is published; left-by.py there says how.
var published = []string{"v0.3.0", "v0.3.1"}

// leftBehind is what one of them left: its database, which leftBy unpacks,
// and what somebody wrote down about it.
type leftBehind struct {
	// SignIns are the cookies of the PC's browser, a phone, and another
	// program on the PC that signs in by itself.
	SignIns []string
	// Marks are the place, the length and the mark (1 for watched) of each
	// file somebody has watched something of.
	Marks map[string][3]int64
	// Answers are the fields of everything that version's page asks the
	// server for, by the request; see shape in left-by.py.
	Answers map[string]any
}

// leftBy starts this version on what a published one left behind, as it is
// started by an update. The films are stood in for by files of the same
// names, sizes and dates with nothing in them, so that this runs in a
// moment on every system: a file that looks as it did is not opened again.
func leftBy(t *testing.T, version string) (*env, leftBehind) {
	t.Helper()
	var left leftBehind
	b, err := os.ReadFile("testdata/left-by/" + version + ".json")
	if err == nil {
		err = json.Unmarshal(b, &left)
	}
	if err != nil {
		t.Fatal(err)
	}
	data, media := t.TempDir(), t.TempDir()
	path := filepath.Join(data, "localmedia.db")
	unpack(t, "testdata/left-by/"+version+".db.gz", path)

	d, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	rows, err := d.Query(`SELECT rel_path, size, mtime FROM files`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		var size, date int64
		if err := rows.Scan(&name, &size, &date); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(media, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(file, size); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, time.Unix(date, 0), time.Unix(date, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	srt := filepath.Join(media, "Filmer", "The Long Winter (1998).en.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:01,000 --> 00:00:50,000\nSnow again\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// It all happened a minute ago, whenever this test runs: sign-ins that
	// nobody uses run out after some months.
	var last int64
	if err := d.QueryRow(`SELECT max(updated_at) FROM progress`).Scan(&last); err != nil {
		t.Fatal(err)
	}
	since := time.Now().Unix() - 60 - last
	for _, change := range []string{
		`UPDATE sessions SET created_at=created_at+@since, last_seen_at=last_seen_at+@since`,
		`UPDATE progress SET updated_at=updated_at+@since`,
		`UPDATE libraries SET path=@media`,
	} {
		if _, err := d.Exec(change, sql.Named("since", since), sql.Named("media", media)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	return startOn(t, data, media), left
}

func unpack(t *testing.T, from, to string) {
	t.Helper()
	f, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(out, z)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
}

func startOn(t *testing.T, data, media string) *env {
	t.Helper()
	d, err := db.Open(data)
	if err != nil {
		t.Fatalf("the database a published version left cannot be opened: %v", err)
	}
	s, err := New(Config{DB: d, DataDir: data, Version: "test", Port: 8177, FFmpeg: probe.FindFFmpeg(),
		Assets: fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, s: s, media: media}
	t.Cleanup(e.stop)
	return e
}

// stop ends the server as the end of the program does. It may be called
// twice.
func (e *env) stop() {
	e.s.Close()
	e.s.db.Close()
}

// marks is what the database holds for each file somebody has watched
// something of, whatever film or episode the file belongs to by now.
func (e *env) marks() map[string][3]int64 {
	e.t.Helper()
	rows, err := e.s.db.Query(`SELECT f.rel_path, p.position_ms, p.duration_ms, p.played FROM progress p
		JOIN versions v ON v.item_id=p.item_id JOIN files f ON f.version_id=v.id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][3]int64{}
	for rows.Next() {
		var name string
		var m [3]int64
		if err := rows.Scan(&name, &m[0], &m[1], &m[2]); err != nil {
			e.t.Fatal(err)
		}
		out[name] = m
	}
	return out
}

// An update must never cost anybody what they have watched, or have them
// sign in again on every device. Nor may it shut out the other program that
// signs in here and reads the database.
func TestAnUpdateKeepsMarksPlacesAndSignIns(t *testing.T) {
	for _, version := range published {
		t.Run(version, func(t *testing.T) {
			e, left := leftBy(t, version)
			check := func(when string) {
				t.Helper()
				for i, value := range left.SignIns {
					if w := e.do("GET", "/api/home", remote, &http.Cookie{Name: cookieName, Value: value}, nil); w.Code != 200 {
						t.Errorf("%s: sign-in %d is answered %d %s", when, i+1, w.Code, w.Body)
					}
				}
				now := e.marks()
				for name, was := range left.Marks {
					is, ok := now[name]
					switch {
					case !ok:
						t.Errorf("%s: nothing is known any more of having watched %s", when, name)
					case was[2] == 1 && is[2] != 1:
						t.Errorf("%s: %s is not marked as watched any more", when, name)
					case was[2] == 0 && is[0] != was[0]:
						t.Errorf("%s: the place in %s was %d ms and is %d", when, name, was[0], is[0])
					}
				}
			}
			check("before the first look at the folder")
			program := &http.Cookie{Name: cookieName, Value: left.SignIns[2]}
			for range 2 { // the second look finds what the first one made of it
				if w := e.do("POST", "/api/libraries/scan", local, program, nil); w.Code != 200 {
					t.Fatalf("looking for new files is answered %d %s", w.Code, w.Body)
				}
				check("after a look at the folder")
			}

			// The other program's own reading of the database, word for word.
			rows, err := e.s.db.Query(`SELECT l.id, l.name, l.path, f.id, f.rel_path, f.missing, f.duration_ms, i.id, i.title FROM files f
				JOIN libraries l ON l.id=f.library_id JOIN versions v ON v.id=f.version_id JOIN items i ON i.id=v.item_id`)
			if err != nil {
				t.Fatalf("another program that reads the database is shut out: %v", err)
			}
			files := 0
			for rows.Next() {
				var libID, libName, libPath, fileID, relPath, itemID, title string
				var missing int
				var length int64
				if err := rows.Scan(&libID, &libName, &libPath, &fileID, &relPath, &missing, &length, &itemID, &title); err != nil {
					t.Fatalf("another program that reads the database is shut out: %v", err)
				}
				if _, err := os.Stat(filepath.Join(libPath, filepath.FromSlash(relPath))); err != nil && missing == 0 {
					t.Errorf("another program that reads the database would not find %s", relPath)
				}
				files++
			}
			rows.Close()
			if files < 30 {
				t.Errorf("another program that reads the database finds %d files, where there were 30", files)
			}
			if w := e.do("POST", "/api/login", local, nil, map[string]string{"name": "owner", "password": "a good password"}); w.Code != 200 || sessionCookie(w) == nil {
				t.Errorf("signing in with the password from before is answered %d %s", w.Code, w.Body)
			}

			data, media := e.s.dataDir, e.media
			e.stop()
			e = startOn(t, data, media)
			check("after another start")
		})
	}
}

// A page of a published version can stay open on a phone over an update, and
// goes on asking as it always did. So does the other program. What they ask
// for is still there, with every field it had, of the same kind.
func TestWhatPublishedPagesAskForStaysAsItWas(t *testing.T) {
	for _, version := range published {
		t.Run(version, func(t *testing.T) {
			e, left := leftBy(t, version)
			phone := &http.Cookie{Name: cookieName, Value: left.SignIns[1]}
			if w := e.do("POST", "/api/libraries/scan", local, phone, nil); w.Code != 200 {
				t.Fatalf("looking for new files is answered %d %s", w.Code, w.Body)
			}
			item := func(file string) string {
				var id string
				if err := e.s.db.QueryRow(`SELECT v.item_id FROM files f JOIN versions v ON v.id=f.version_id WHERE f.rel_path=?`, file).Scan(&id); err != nil {
					t.Fatalf("%s: %v", file, err)
				}
				return id
			}
			winter, train, voices := item("Filmer/The Long Winter (1998).mp4"), item("4K/Night Train (2020).mkv"), item("Filmer/Three Voices (2014).mkv")
			var show string
			if err := e.s.db.QueryRow(`SELECT id FROM items WHERE kind='show' AND title='Good Show'`).Scan(&show); err != nil {
				t.Fatal(err)
			}
			type ask struct {
				method, path string
				body         any
			}
			asks := map[string]ask{
				"POST /api/login":                          {"POST", "/api/login", map[string]string{"name": "owner", "password": "a good password"}},
				"GET /api/shows/{id}":                      {"GET", "/api/shows/" + show, nil},
				"POST /api/items/{id}/play, sent as it is": {"POST", "/api/items/" + winter + "/play", map[string]any{}},
				"POST /api/items/{id}/play, repackaged":    {"POST", "/api/items/" + train + "/play", map[string]any{}},
				"PUT /api/items/{id}/progress":             {"PUT", "/api/items/" + winter + "/progress", map[string]any{"positionMs": 41000, "durationMs": 100000}},
				"PUT /api/items/{id}/choice": {"PUT", "/api/items/" + voices + "/choice",
					map[string]any{"audioLang": "ger", "subLang": "", "subsOn": false, "audioIndex": 1, "subKey": ""}},
				"PUT /api/prefs": {"PUT", "/api/prefs", map[string]any{"audioLang": "eng", "subLang": "nor", "subs": "auto"}},
			}
			names := make([]string, 0, len(left.Answers))
			for name := range left.Answers {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if strings.HasSuffix(name, ", repackaged") && e.s.hls == nil {
					t.Logf("%s: not tried, there is no converter here", name)
					continue
				}
				a, ok := asks[name]
				if !ok {
					method, path, _ := strings.Cut(name, " ")
					a = ask{method: method, path: path}
				}
				w := e.do(a.method, a.path, local, phone, a.body)
				if w.Code != 200 {
					t.Errorf("%s is answered %d %s", name, w.Code, w.Body)
					continue
				}
				var now any
				decode(t, w, &now)
				for _, fault := range lacks(name, left.Answers[name], now) {
					t.Error(fault)
				}
			}
			if m := e.marks()["Filmer/The Long Winter (1998).mp4"]; m[0] != 41000 {
				t.Errorf("a page of %s said that The Long Winter is at 41000 ms, and %d is what was kept", version, m[0])
			}
		})
	}
}

// lacks compares an answer with the shape that one had when it was written
// down (see left-by.py), and says what is missing or of another kind. What
// has been added is no fault, and neither is a list with nothing in it.
func lacks(where string, was, now any) []string {
	switch was := was.(type) {
	case map[string]any:
		is, ok := now.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s was a group of fields and is %v", where, now)}
		}
		var faults []string
		for name, field := range was {
			plain := strings.TrimSuffix(name, "?") // one that not every entry had
			value, ok := is[plain]
			if !ok {
				if plain == name {
					faults = append(faults, fmt.Sprintf("%s has no field %q any more", where, name))
				}
				continue
			}
			faults = append(faults, lacks(where+", "+plain, field, value)...)
		}
		sort.Strings(faults)
		return faults
	case []any:
		is, ok := now.([]any)
		if !ok {
			return []string{fmt.Sprintf("%s was a list and is %v", where, now)}
		}
		if len(was) == 0 {
			return nil
		}
		var faults []string
		for _, entry := range is {
			if faults = lacks(where+", one of them", was[0], entry); len(faults) > 0 {
				break // the others have the same
			}
		}
		return faults
	}
	kind := "nothing"
	switch now.(type) {
	case bool:
		kind = "yes/no"
	case float64:
		kind = "number"
	case string:
		kind = "text"
	case map[string]any, []any:
		kind = "a group or a list"
	}
	if was == "nothing" || kind == was {
		return nil
	}
	return []string{fmt.Sprintf("%s was of the kind %q and is %v", where, was, now)}
}
