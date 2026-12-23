package server

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/db"
)

// Another program of the owner's, "Relay", starts films from its own list
// on the same PC. It reads this program's database while it runs (it never
// writes), signs in as the owner, and asks for a look after it has put a
// new film into a library folder. The tests in this file do exactly what it
// does. If one fails, that program has stopped working: tables, columns and
// routes that are used here may be added to, never renamed or given another
// meaning.

type relayed struct {
	library, item, title string
	lengthMs             int64
}

// relay reads the database as that program does, and returns every film and
// episode it can start, by the path it puts together.
func relay(t *testing.T, data string) map[string]relayed {
	t.Helper()
	d, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(data, "localmedia.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	folders := map[string]string{}
	rows, err := d.Query(`SELECT id, name, path FROM libraries`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, name, path string
		if err := rows.Scan(&id, &name, &path); err != nil || name == "" {
			t.Fatal(name, err)
		}
		folders[id] = path
	}
	rows.Close()
	rows, err = d.Query(`SELECT f.id, f.library_id, f.rel_path, f.duration_ms, i.id, i.title
		FROM files f JOIN versions v ON v.id = f.version_id JOIN items i ON i.id = v.item_id WHERE f.missing = 0`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]relayed{}
	for rows.Next() {
		var file, rel string
		var r relayed
		if err := rows.Scan(&file, &r.library, &rel, &r.lengthMs, &r.item, &r.title); err != nil {
			t.Fatal(err)
		}
		out[filepath.Join(folders[r.library], filepath.FromSlash(rel))] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// startable checks that everything in relay's list is a file that is there,
// and that it is what is meant to be there: path to title, one per line.
func (e *env) startable(when string, want map[string]string) map[string]relayed {
	e.t.Helper()
	got := relay(e.t, e.s.dataDir)
	for path, r := range got {
		if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
			e.t.Errorf("%s: %s is not there", when, path)
		}
		if want[path] != r.title {
			e.t.Errorf("%s: %s is called %q, want %q", when, path, r.title, want[path])
		}
	}
	for path := range want {
		if _, ok := got[path]; !ok {
			e.t.Errorf("%s: %s is missing", when, path)
		}
	}
	return got
}

// leftByV031 is a data folder as v0.3.1 leaves it (its layout is the one in
// the sample, with more in it), and a library folder to go with it.
func leftByV031(t *testing.T) (data, media string) {
	t.Helper()
	data, media = t.TempDir(), t.TempDir()
	sample, err := os.ReadFile(filepath.Join("..", "db", "testdata", "schema-006.db"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, db.FileName)
	if err := os.WriteFile(path, sample, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	hash, err := auth.HashPassword("a good password")
	if err != nil {
		t.Fatal(err)
	}
	run(`UPDATE users SET password_hash=?`, hash)
	run(`UPDATE libraries SET path=?, name='Films and shows'`, media)
	var lib, user string
	d.QueryRow(`SELECT id FROM libraries`).Scan(&lib)
	d.QueryRow(`SELECT id FROM users`).Scan(&user)

	at := time.Now().Add(-48 * time.Hour).Unix()
	put := func(rel, content string) {
		t.Helper()
		p := filepath.Join(media, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, time.Unix(at, 0), time.Unix(at, 0))
	}
	// (What is smaller than 1 KB is not known again when it is moved.)
	put("clip.mp4", filled("0123456789abcdefghij"))
	put("Films/Some.Movie.mkv", filled("mkvdata"))
	run(`UPDATE files SET mtime=?, fingerprint='', size=?`, at, len(filled("0123456789abcdefghij")))
	run(`UPDATE files SET size=? WHERE rel_path LIKE '%.mkv'`, len(filled("mkvdata")))
	item := func(id, kind, title, parent, show, key string, year, season, episode int) {
		t.Helper()
		orNull := func(s string) any {
			if s == "" {
				return nil
			}
			return s
		}
		var s, n any
		if kind != "movie" && kind != "show" {
			s = season
		}
		if kind == "episode" {
			n = episode
		}
		run(`INSERT INTO items(id,library_id,parent_id,show_id,kind,title,sort_title,created_at,year,season_number,episode_number,name_source,match_key,lookup_state)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, id, lib, orNull(parent), orNull(show), kind, title, strings.ToLower(title), at, year, s, n, "file", key)
		if kind == "movie" || kind == "show" {
			run(`INSERT INTO item_fts(item_id,title) VALUES(?,?)`, id, title)
		}
	}
	file := func(id, itemID, rel, content string, length, missing int) {
		t.Helper()
		content = filled(content)
		if missing == 0 {
			put(rel, content)
		}
		run(`INSERT INTO versions(id,item_id) VALUES(?,?)`, "v"+id[1:], itemID)
		run(`INSERT INTO files(id,version_id,library_id,rel_path,size,mtime,missing,probed,probed_size,probed_mtime,duration_ms,container)
			VALUES(?,?,?,?,?,?,?,1,?,?,?,'matroska')`, id, "v"+id[1:], lib, rel, len(content), at, missing, len(content), at, length)
	}
	id := func(n int) string { return fmt.Sprintf("%032d", n) }
	item(id(100), "movie", "Amélie", "", "", "amelie/2001", 2001, 0, 0)
	file(id(1), id(100), "Films/Amélie (2001)/Amélie (2001).mkv", "amélie", 7_300_000, 0)
	item(id(101), "movie", "Quiet Harbour", "", "", "quietharbour/2011", 2011, 0, 0)
	file(id(2), id(101), "Films/Quiet Harbour (2011) - 1080p.mkv", "a quiet harbour", 6_000_000, 0)
	file(id(3), id(101), "Films/Quiet Harbour (2011) - 720p.mkv", "a quiet harbour, smaller", 6_000_000, 0)
	item(id(102), "movie", "Gone Away", "", "", "goneaway/1990", 1990, 0, 0)
	file(id(4), id(102), "Films/Gone Away (1990).mkv", "gone away", 5_000_000, 1)
	item(id(200), "show", "Good Show", "", "", "goodshow/0", 0, 0, 0)
	item(id(201), "season", "Season 1", id(200), id(200), "", 0, 1, 0)
	for n := 1; n <= 3; n++ {
		item(id(210+n), "episode", fmt.Sprintf("Episode %d", n), id(201), id(200), "", 0, 1, n)
		file(id(10+n), id(210+n), fmt.Sprintf("TV/Good Show/Season 01/Good Show S01E%02d.mkv", n), fmt.Sprintf("episode %d", n), 1_200_000, 0)
	}
	for item, place := range map[string][2]int{id(100): {2_400_000, 0}, id(101): {0, 1}, id(102): {1_000_000, 0}, id(211): {0, 1}, id(212): {600_000, 0}} {
		run(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,6000000,?,?)`, user, item, place[0], place[1], at)
	}
	return data, media
}

func filled(content string) string { return strings.Repeat(content+" ", 300) }

func TestRelayFindsEveryFilm(t *testing.T) {
	data, media := leftByV031(t)
	before := relay(t, data)
	if len(before) != 8 {
		t.Fatalf("%d films to start with", len(before))
	}
	d, err := db.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s, err := New(Config{DB: d, DataDir: data, Version: "test", Port: 8177, Assets: fstest.MapFS{"index.html": {Data: []byte("page")}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	e := &env{t: t, s: s, media: media}
	in := func(rel string) string { return filepath.Join(media, filepath.FromSlash(rel)) }
	want := map[string]string{
		in("clip.mp4"): "clip", in("Films/Some.Movie.mkv"): "Some Movie", in("Films/Amélie (2001)/Amélie (2001).mkv"): "Amélie",
		in("Films/Quiet Harbour (2011) - 1080p.mkv"): "Quiet Harbour", in("Films/Quiet Harbour (2011) - 720p.mkv"): "Quiet Harbour",
		in("TV/Good Show/Season 01/Good Show S01E01.mkv"): "Episode 1", in("TV/Good Show/Season 01/Good Show S01E02.mkv"): "Episode 2",
		in("TV/Good Show/Season 01/Good Show S01E03.mkv"): "Episode 3",
	}

	// After the upgrade everything is as it was, and after the first look
	// too.
	same := func(when string, now map[string]relayed) {
		t.Helper()
		for path, was := range before {
			if now[path] != was {
				t.Errorf("%s: %s was %+v and is %+v", when, path, was, now[path])
			}
		}
	}
	same("after the upgrade", e.startable("after the upgrade", want))
	s.tend()
	same("after the first look", e.startable("after the first look", want))

	// It signs in, and reads the list of folders.
	w := e.do("POST", "/api/login", local, nil, map[string]string{"name": "owner", "password": "a good password"})
	c := sessionCookie(w)
	if w.Code != 200 || c == nil {
		t.Fatalf("signing in: %d %s", w.Code, w.Body)
	}
	screens := e.screens(c)
	if screens != "S1E2 at 600s Amélie at 2400s clip at 42s next watched 1/3" {
		t.Errorf("what was watched before the upgrade: %s", screens)
	}
	list := e.folders(c).Libraries
	if len(list) != 1 || list[0].ID != before[in("clip.mp4")].library || list[0].Path != media || list[0].Name != "Films and shows" {
		t.Errorf("the list of folders: %+v", list)
	}
	look := func() (added int) {
		t.Helper()
		var out struct {
			Ok   bool
			Scan struct{ Added, Moved, Missing, Total int }
		}
		w := e.do("POST", "/api/libraries/scan", local, c, nil)
		decode(t, w, &out)
		if w.Code != 200 || !out.Ok {
			t.Fatalf("asking for a look: %d %s", w.Code, w.Body)
		}
		return out.Scan.Added
	}

	// The owner rearranges things: a film gets a folder of its own, a show
	// moves to another library folder, and the first folder another name.
	shows := t.TempDir()
	e.must("a second folder", e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": shows}))
	os.MkdirAll(in("Films/Quiet Harbour (2011)"), 0o755)
	move := func(from, to string) {
		t.Helper()
		rename(t, from, to)
		want[to] = want[from]
		before[to] = before[from]
		delete(want, from)
		delete(before, from)
	}
	move(in("Films/Quiet Harbour (2011) - 1080p.mkv"), in("Films/Quiet Harbour (2011)/Quiet Harbour (2011) - 1080p.mkv"))
	move(in("Films/Some.Movie.mkv"), in("Films/Some Movie.mkv"))
	os.MkdirAll(filepath.Join(shows, "Good Show"), 0o755)
	for n := 1; n <= 3; n++ {
		name := fmt.Sprintf("Good Show S01E%02d.mkv", n)
		move(in("TV/Good Show/Season 01/"+name), filepath.Join(shows, "Good Show", name))
	}
	look()
	moved := media + " and more"
	rename(t, media, moved)
	t.Cleanup(func() { rename(t, moved, media) })
	e.must("say where the folder is", e.do("POST", "/api/libraries/"+list[0].ID+"/moved", remote, c, map[string]string{"folder": moved}))
	for path := range want {
		if rel, err := filepath.Rel(media, path); err == nil && !strings.HasPrefix(rel, "..") {
			to := filepath.Join(moved, rel)
			want[to], before[to] = want[path], before[path]
			delete(want, path)
			delete(before, path)
		}
	}
	now := e.startable("after the rearrangement", want)
	for path, was := range before {
		if strings.HasPrefix(path, shows) {
			was.library = now[path].library // that is another one now
		}
		if now[path] != was {
			t.Errorf("after the rearrangement: %s was %+v and is %+v", path, was, now[path])
		}
	}
	if got := e.screens(c); got != screens {
		t.Errorf("what was watched, after the rearrangement:\n got %s\nwant %s", got, screens)
	}
	if n := look(); n != 0 {
		t.Errorf("one more look found %d new films", n)
	}
	// A film that went away long ago comes back.
	os.WriteFile(filepath.Join(moved, "Films", "Gone Away (1990).mkv"), []byte(filled("gone away")), 0o644)
	want[filepath.Join(moved, "Films", "Gone Away (1990).mkv")] = "Gone Away"
	look()
	e.startable("after a film came back", want)
	if at := e.resumesAt(c, fmt.Sprintf("%032d", 102)); at != 1_000_000 {
		t.Errorf("the film that came back carries on at %d", at)
	}

	// Its drive is unplugged: nothing is said to have gone, and what it
	// knows is still right when the drive is back.
	known := relay(t, data)
	rename(t, moved, moved+"-off")
	look()
	for path, r := range relay(t, data) {
		if known[path] != r {
			t.Errorf("while the drive is away, %s is %+v", path, r)
		}
	}
	rename(t, moved+"-off", moved)
	look()
	if got := e.startable("after the drive is back", want); len(got) != len(known) {
		t.Errorf("%d films after the drive is back, %d before", len(got), len(known))
	}
}

// Relay writes a film into a library folder, which takes a while, and asks
// for a look when it has finished. In the meantime the program looks by
// itself, again and again, and somebody has begun to watch what is there.
func TestAFilmThatRelayWrites(t *testing.T) {
	for _, how := range []string{"in place", "under a name for the time being"} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			c := e.setup()
			bo := e.member("bo")
			folder := filepath.Join(e.media, "New Harbour (2020)")
			final := filepath.Join(folder, "New Harbour (2020).mkv")
			name := final
			if how != "in place" {
				name = final + ".part"
			}
			os.MkdirAll(folder, 0o755)
			f, err := os.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			stop := make(chan struct{})
			var looks sync.WaitGroup
			for range 3 {
				looks.Add(1)
				go func() {
					defer looks.Done()
					for {
						select {
						case <-stop:
							return
						default:
							if w := e.do("POST", "/api/libraries/scan", remote, c, nil); w.Code != 200 {
								t.Errorf("a look: %d %s", w.Code, w.Body)
							}
						}
					}
				}()
			}
			var watched string
			for i := range 40 {
				io.Copy(f, bytes.NewReader(bytes.Repeat([]byte{byte(i), byte(i * 7)}, 20_000)))
				time.Sleep(5 * time.Millisecond)
				if i == 25 && how == "in place" {
					watched = e.firstItem(c, "New Harbour")
					e.report(bo, watched, 1_200_000, 6_000_000, 10_000)
				}
			}
			f.Close()
			if name != final {
				rename(t, name, final)
			}
			e.do("POST", "/api/libraries/scan", local, c, nil)
			close(stop)
			looks.Wait()
			got := e.startable("in the end", map[string]string{
				final: "New Harbour", filepath.Join(e.media, "clip.mp4"): "clip", filepath.Join(e.media, "Films", "Some.Movie.mkv"): "Some Movie"})
			if watched != "" && (got[final].item != watched || e.resumesAt(bo, watched) != 1_200_000) {
				t.Errorf("somebody had begun to watch it, and it carries on at %d", e.resumesAt(bo, watched))
			}
			if got := e.shelf(c); got != "clip, New Harbour, Some Movie" {
				t.Errorf("the library lists %s", got)
			}
			var files, size int64
			e.s.db.QueryRow(`SELECT count(*), max(size) FROM files WHERE rel_path LIKE '%Harbour%'`).Scan(&files, &size)
			if files != 1 || size != 1_600_000 {
				t.Errorf("%d entries for the film, of %d bytes", files, size)
			}
		})
	}
}
