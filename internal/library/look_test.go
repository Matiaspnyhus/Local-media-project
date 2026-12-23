package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// house is a library with one or more folders and two viewers, for tests
// that do with files what people do with files.
type house struct {
	t    *testing.T
	d    *sql.DB
	root string // everything is in here; a library folder is one folder in it
	libs map[string]string
	age  time.Duration
	// prints: after each look the fingerprints are taken that it left for
	// later, as the program does it.
	prints bool
}

func newHouse(t *testing.T, folders ...string) *house {
	t.Helper()
	h := &house{t: t, d: open(t), root: t.TempDir(), libs: map[string]string{}, age: 40 * 24 * time.Hour, prints: true}
	for _, u := range []string{"ann", "ben"} {
		if _, err := h.d.Exec(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,?,'x','member',0)`, u, u); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range folders {
		h.add(f)
	}
	return h
}

func (h *house) add(folder string) {
	h.t.Helper()
	os.MkdirAll(h.path(folder), 0o755)
	id, err := Add(h.d, h.path(folder))
	if err != nil {
		h.t.Fatal(err)
	}
	h.libs[folder] = id
}

func (h *house) path(p string) string { return filepath.Join(h.root, filepath.FromSlash(p)) }

// film makes a file whose content is that of one film and no other. Its
// date is some weeks ago, and another for each.
func (h *house) film(p, content string) {
	h.t.Helper()
	b := make([]byte, 0, 200<<10)
	r := rand.New(rand.NewPCG(1, uint64(len(content))))
	for _, c := range content {
		r = rand.New(rand.NewPCG(r.Uint64(), uint64(c)))
	}
	for size := 150<<10 + r.IntN(40<<10); len(b) < size; {
		b = append(b, byte(r.UintN(256)))
	}
	h.write(p, b)
}

func (h *house) write(p string, b []byte) {
	h.t.Helper()
	os.MkdirAll(filepath.Dir(h.path(p)), 0o755)
	if err := os.WriteFile(h.path(p), b, 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.age -= time.Minute
	when := time.Now().Add(-h.age)
	os.Chtimes(h.path(p), when, when)
}

func (h *house) move(from, to string) {
	h.t.Helper()
	os.MkdirAll(filepath.Dir(h.path(to)), 0o755)
	if err := os.Rename(h.path(from), h.path(to)); err != nil {
		h.t.Fatal(err)
	}
}

// copy copies a file as the file manager does: with its date, or without.
func (h *house) copy(from, to string, date bool) {
	h.t.Helper()
	b, err := os.ReadFile(h.path(from))
	if err != nil {
		h.t.Fatal(err)
	}
	st, _ := os.Stat(h.path(from))
	h.write(to, b)
	if date {
		os.Chtimes(h.path(to), st.ModTime(), st.ModTime())
	}
}

func (h *house) remove(p string) {
	h.t.Helper()
	if err := os.Remove(h.path(p)); err != nil {
		h.t.Fatal(err)
	}
}

func never() bool { return false }

// look looks through the given folders, or all of them.
func (h *house) look(folders ...string) ScanResult {
	h.t.Helper()
	if len(folders) == 0 {
		for f := range h.libs {
			folders = append(folders, f)
		}
		slices.Sort(folders)
	}
	var all ScanResult
	for _, f := range folders {
		res, err := Scan(h.d, h.libs[f])
		if err != nil {
			h.t.Fatalf("looking through %s: %v", f, err)
		}
		all.Add(res)
		if res.Away != "" {
			all.Away = res.Away
		}
	}
	h.sound()
	if h.prints {
		if err := PrintPending(context.Background(), h.d, never); err != nil {
			h.t.Fatal(err)
		}
		h.sound()
	}
	return all
}

// sound checks what must hold after every look, whatever was done.
func (h *house) sound() {
	h.t.Helper()
	for q, what := range map[string]string{
		`SELECT count(*) FROM versions v WHERE NOT EXISTS (SELECT 1 FROM files f WHERE f.version_id=v.id)`:                                   "versions without a file",
		`SELECT count(*) FROM items i WHERE kind IN ('movie','episode') AND NOT EXISTS (SELECT 1 FROM versions v WHERE v.item_id=i.id)`:      "films without so much as a missing file",
		`SELECT count(*) FROM items i WHERE kind IN ('show','season') AND NOT EXISTS (SELECT 1 FROM items c WHERE c.parent_id=i.id)`:         "empty shows or seasons",
		`SELECT count(*) FROM items i WHERE kind='episode' AND (show_id IS NULL OR show_id NOT IN (SELECT id FROM items WHERE kind='show'))`: "episodes without a show",
		`SELECT count(*) FROM items i WHERE kind='episode' AND show_id<>(SELECT parent_id FROM items s WHERE s.id=i.parent_id)`:              "episodes whose season is of another show",
		`SELECT count(*) FROM items i JOIN items p ON p.id=i.parent_id WHERE p.library_id<>i.library_id`:                                     "things at home in another folder than what they belong to",
		`SELECT count(*) FROM files WHERE rel_path LIKE 'moving/%' OR missing=1 AND away=1`:                                                  "files in no proper state",
		`SELECT count(*) FROM (SELECT 1 FROM items WHERE kind='movie' AND year>0 GROUP BY library_id, match_key HAVING count(*)>1)`:          "films listed twice",
		`SELECT count(*) FROM (SELECT 1 FROM items WHERE kind='episode' GROUP BY parent_id, episode_number HAVING count(*)>1)`:               "episodes listed twice",
		`SELECT count(*) FROM items WHERE kind IN ('movie','episode') AND presence<>` + presence:                                             "films with the wrong presence",
		`SELECT count(*) FROM items WHERE kind='show' AND presence<>` + showPresence:                                                         "shows with the wrong presence",
		`SELECT count(*) FROM items WHERE kind IN ('movie','show') AND id NOT IN (SELECT item_id FROM item_fts)`:                             "films the search does not know",
		`SELECT count(*) FROM item_fts WHERE item_id NOT IN (SELECT id FROM items WHERE kind IN ('movie','show'))`:                           "things the search finds that are not there",
		`SELECT count(*)-count(DISTINCT item_id) FROM item_fts`:                                                                              "films the search has twice",
		`SELECT count(*) FROM files f JOIN versions v ON v.id=f.version_id JOIN items i ON i.id=v.item_id WHERE f.missing=0 AND f.library_id<>i.library_id
			AND NOT EXISTS (SELECT 1 FROM versions w JOIN files g ON g.version_id=w.id WHERE w.item_id=i.id AND g.library_id=i.library_id AND g.missing=0)`: "films at home where they have no file",
	} {
		if n := count(h.t, h.d, q); n != 0 {
			h.t.Errorf("%d %s", n, what)
		}
	}
	var said string
	if h.d.QueryRow(`PRAGMA foreign_key_check`).Scan(&said); said != "" {
		h.t.Errorf("something points to a row of %s that is not there", said)
	}
}

// file splits "Films/a/b.mkv" into the library folder and the path in it.
func (h *house) file(p string) (lib, rel string) {
	h.t.Helper()
	for folder, id := range h.libs {
		if rel, ok := strings.CutPrefix(p, folder+"/"); ok {
			return id, rel
		}
	}
	h.t.Fatalf("%s is in no library folder", p)
	return "", ""
}

// item is the film or episode that a file belongs to.
func (h *house) item(p string) string {
	h.t.Helper()
	lib, rel := h.file(p)
	var id string
	if err := h.d.QueryRow(`SELECT v.item_id FROM files f JOIN versions v ON v.id=f.version_id WHERE f.library_id=? AND f.rel_path=? AND f.missing=0`, lib, rel).Scan(&id); err != nil {
		h.t.Fatalf("%s is not in the library: %v", p, err)
	}
	return id
}

func saveReport(d *sql.DB, user, item string, r Report) error {
	_, err := SaveReport(d, user, item, r)
	return err
}

// watch lets somebody watch a film to its end.
func (h *house) watch(user, p string) {
	h.t.Helper()
	if err := SetWatched(h.d, user, h.item(p), true); err != nil {
		h.t.Fatal(err)
	}
}

// stop lets somebody stop in the middle of a film, at this minute of 100.
func (h *house) stop(user, p string, minute int64) {
	h.t.Helper()
	if err := saveReport(h.d, user, h.item(p), Report{Place: minute * 60_000, Length: 100 * 60_000, Played: NotSaid}); err != nil {
		h.t.Fatal(err)
	}
}

// mark says how a film stands with a viewer: "", "watched", "at 5",
// "watched, at 5".
func (h *house) mark(user, p string) string {
	h.t.Helper()
	m, err := markOf(h.d, user, h.item(p))
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	if m.Watched {
		out = append(out, "watched")
	}
	if at := m.Resume(); at > 0 {
		out = append(out, fmt.Sprintf("at %d", at/60_000))
	}
	return strings.Join(out, ", ")
}

// marked checks marks, given as "ann Films/a.mkv" and the mark.
func (h *house) marked(want map[string]string) {
	h.t.Helper()
	for who, mark := range want {
		user, p, _ := strings.Cut(who, " ")
		if got := h.mark(user, p); got != mark {
			h.t.Errorf("%s: %q, want %q", who, got, mark)
		}
	}
}

// shelf is what the lists show: each film, or show with its episodes, as
// "Title (year) [versions]", with "~" before what is not reachable now.
func (h *house) shelf() string {
	h.t.Helper()
	rows, err := h.d.Query(`SELECT i.id, i.kind, i.title, i.year, i.presence, COALESCE(i.season_number,0), COALESCE(i.episode_number,0), COALESCE(sh.title,''),
		(SELECT count(*) FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=i.id AND f.missing=0)
		FROM items i LEFT JOIN items sh ON sh.id=i.show_id WHERE i.kind IN ('movie','episode') AND i.presence>0
		ORDER BY i.kind DESC, COALESCE(sh.title, i.title), i.season_number, i.episode_number, i.year`)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, kind, title, show string
		var year, presence, season, episode, copies int
		if err := rows.Scan(&id, &kind, &title, &year, &presence, &season, &episode, &show, &copies); err != nil {
			h.t.Fatal(err)
		}
		s := title
		if kind == "episode" {
			s = fmt.Sprintf("%s %dx%d", show, season, episode)
		} else if year > 0 {
			s = fmt.Sprintf("%s (%d)", title, year)
		}
		if presence == 2 {
			s = "~" + s
		}
		if copies > 1 {
			s += fmt.Sprintf(" [%d]", copies)
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func (h *house) shows(want string) {
	h.t.Helper()
	if got := h.shelf(); got != want {
		h.t.Errorf("the shelf is\n  %s\nwant\n  %s", got, want)
	}
}

func (h *house) finds(word string, want int) {
	h.t.Helper()
	if n := count(h.t, h.d, `SELECT count(*) FROM item_fts WHERE item_fts MATCH ?`, `"`+word+`"*`); n != want {
		h.t.Errorf("the search finds %d for %q, want %d", n, word, want)
	}
}

func (h *house) folder(name string) Folder {
	h.t.Helper()
	list, err := folderRows(h.d)
	if err != nil {
		h.t.Fatal(err)
	}
	return *list[h.libs[name]]
}

func (h *house) missing() int { return count(h.t, h.d, `SELECT count(*) FROM files WHERE missing=1`) }

// unread makes a folder one that cannot be read, until it is called with "".
func (h *house) unread(folder string) {
	bad := h.path(folder)
	touch = func(p string) error {
		if folder != "" && (p == bad || strings.HasPrefix(p, bad+string(filepath.Separator))) {
			return errors.New("the drive reports a fault")
		}
		return nil
	}
}

// faulty lets a test decide what the drives do for as long as it runs.
func faulty(t *testing.T, does func(path string) error) {
	t.Helper()
	touch = does
	t.Cleanup(func() { touch = func(string) error { return nil } })
}

func TestADriveThatIsNotThere(t *testing.T) {
	h := newHouse(t, "Films", "TV")
	h.film("Films/One (2001)/One (2001).mkv", "one")
	h.film("Films/Two (2002).mkv", "two")
	h.film("TV/Good Show/Season 1/Good Show S01E01.mkv", "s1e1")
	h.look()
	h.watch("ann", "Films/One (2001)/One (2001).mkv")
	h.stop("ben", "Films/Two (2002).mkv", 30)
	const all = "One (2001); Two (2002); Good Show 1x1"
	h.shows(all)

	for _, how := range []struct {
		name, why string
		off, on   func()
	}{
		{"the folder is gone", Gone, func() { h.move("Films", "elsewhere") }, func() { h.move("elsewhere", "Films") }},
		{"the folder is there, and empty", Emptied, func() {
			h.move("Films", "elsewhere")
			os.MkdirAll(h.path("Films/System Volume Information"), 0o755)
			os.WriteFile(h.path("Films/desktop.ini"), nil, 0o644)
		}, func() { h.move("Films", "what was left of it "+t.Name()); h.move("elsewhere", "Films") }},
		{"the folder cannot be read", Unreadable, func() {
			touch = func(p string) error {
				if strings.HasPrefix(p, h.path("Films")) {
					return errors.New("input/output error")
				}
				return nil
			}
		}, func() { touch = func(string) error { return nil } }},
	} {
		t.Run(how.name, func(t *testing.T) {
			h.t = t
			how.off()
			res := h.look()
			if res.Away != how.why || res.Missing != 0 {
				t.Errorf("%+v, want it away because %s, and nothing missing", res, how.why)
			}
			f := h.folder("Films")
			if f.AwaySince == 0 || f.AwayWhy != how.why || f.Reason() == "" {
				t.Errorf("the folder's state: %+v", f)
			}
			if h.folder("TV").AwaySince != 0 {
				t.Error("the other folder is away as well")
			}
			h.shows("~One (2001); ~Two (2002); Good Show 1x1")
			since := f.AwaySince
			h.d.Exec(`UPDATE libraries SET away_since=away_since-100 WHERE away_since>0`)
			if h.look(); h.folder("Films").AwaySince != since-100 {
				t.Error("each look starts the time anew since when it is away")
			}
			if away, err := StillAway(context.Background(), h.d, h.libs["Films"]); !away || err != nil {
				t.Errorf("the quick question whether it is still away: %v %v", away, err)
			}
			how.on()
			if away, err := StillAway(context.Background(), h.d, h.libs["Films"]); away || err != nil {
				t.Errorf("the same when it is back: %v %v", away, err)
			}
			if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Away != "" || res.Total != 3 {
				t.Errorf("when it came back: %+v", res)
			}
			if f := h.folder("Films"); f.AwaySince != 0 || f.AwayWhy != "" {
				t.Errorf("the folder is back, and its state is %+v", f)
			}
			h.shows(all)
			h.marked(map[string]string{
				"ann Films/One (2001)/One (2001).mkv": "watched", "ben Films/One (2001)/One (2001).mkv": "",
				"ben Films/Two (2002).mkv": "at 30", "ann Films/Two (2002).mkv": "",
			})
		})
	}
}

// A drive can drop out at any moment. This one does at every single one, in
// turn: whatever a look has read by then, nothing may be taken for deleted,
// and afterwards everything must be as it was.
func TestADriveThatDropsOutAtAnyMoment(t *testing.T) {
	h := newHouse(t, "Films", "Old")
	h.film("Films/One (2001)/One (2001).mkv", "one")
	h.film("Films/Two (2002)/Two (2002).mkv", "two")
	h.film("Films/holiday.mkv", "holiday")
	h.film("Films/TV/Good Show/Season 1/Good Show S01E01.mkv", "s1e1")
	h.film("Films/TV/Good Show/Season 1/Good Show S01E02.mkv", "s1e2")
	h.film("Old/Three (2003).mkv", "three")
	h.write("Films/Two (2002)/Two (2002).nfo", []byte(`<movie><title>Two</title><plot>Of a pair.</plot></movie>`))
	h.write("Films/One (2001)/poster.jpg", []byte("a picture"))
	h.look()
	h.watch("ann", "Films/One (2001)/One (2001).mkv")
	h.watch("ann", "Films/TV/Good Show/Season 1/Good Show S01E01.mkv")
	h.stop("ben", "Films/holiday.mkv", 12)
	h.watch("ben", "Old/Three (2003).mkv")

	// What has changed on the drive in the meantime, for each look to find:
	// a renamed film, one moved here from the other folder, a new one and a
	// changed one.
	h.move("Films/holiday.mkv", "Films/Greece/holiday 2019.mkv")
	h.move("Old/Three (2003).mkv", "Films/Three (2003)/Three.mkv")
	h.film("Films/Four (2004).mkv", "four")
	h.film("Films/Two (2002)/Two (2002).mkv", "two, a better copy")
	h.write("Films/Four (2004).nfo", []byte(`<movie><title>Number Four</title></movie>`))

	before := dump(t, h.d)
	var mu sync.Mutex
	asked, limit := 0, 0
	faulty(t, func(p string) error {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(p, h.path("Films")) {
			return nil
		}
		if asked++; asked > limit {
			return errors.New("the device is not connected")
		}
		return nil
	})
	for limit = 0; ; limit++ {
		asked = 0
		res, err := Scan(h.d, h.libs["Films"])
		if err != nil {
			t.Fatalf("after %d questions: %v", limit, err)
		}
		if asked <= limit {
			break // it got to the end
		}
		if n := h.missing(); n != 0 {
			t.Fatalf("after %d questions %d files were taken for deleted", limit, n)
		}
		if res.Away == "" {
			// The look came to its end all the same: only an info file, say,
			// could not be read. What it stored is right, and the rest
			// follows. The next moment starts from the beginning again.
			h.sound()
		}
		undo(t, h.d, before)
	}
	if limit < 20 {
		t.Fatalf("the look asked the drive only %d times", limit)
	}
	touch = func(string) error { return nil }
	h.look()
	h.shows("Number Four (2004); One (2001); Three (2003); Two (2002); holiday (2019); Good Show 1x1; Good Show 1x2")
	h.marked(map[string]string{
		"ann Films/One (2001)/One (2001).mkv":                  "watched",
		"ann Films/TV/Good Show/Season 1/Good Show S01E01.mkv": "watched",
		"ann Films/TV/Good Show/Season 1/Good Show S01E02.mkv": "",
		"ben Films/Greece/holiday 2019.mkv":                    "at 12",
		"ben Films/Three (2003)/Three.mkv":                     "watched",
	})
}

// dump and undo take the database back to what it was.
func dump(t *testing.T, d *sql.DB) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "before.db")
	if _, err := d.Exec(`VACUUM INTO ?`, p); err != nil {
		t.Fatal(err)
	}
	return p
}

func undo(t *testing.T, d *sql.DB, from string) {
	t.Helper()
	c, err := d.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := c.ExecContext(context.Background(), q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	run(`ATTACH ? AS old`, from)
	defer run(`DETACH old`)
	run(`PRAGMA foreign_keys=0`)
	run(`BEGIN IMMEDIATE`)
	for _, table := range []string{"libraries", "items", "versions", "files", "progress", "sidecars", "dull_infos", "kept_marks", "track_memory"} {
		run(`DELETE FROM main.` + table)
		run(`INSERT INTO main.` + table + ` SELECT * FROM old.` + table)
	}
	run(`DELETE FROM main.item_fts`)
	run(`INSERT INTO main.item_fts(item_id,title) SELECT item_id,title FROM old.item_fts`)
	run(`COMMIT`)
	run(`PRAGMA foreign_keys=1`)
}

// A folder somewhere below that cannot be read says nothing about what is
// in it. Everything beside it is looked at as always.
func TestAFolderBelowThatCannotBeRead(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/Locked/One (2001).mkv", "one")
	h.film("Films/Locked/Deeper/Two (2002).mkv", "two")
	h.film("Films/Open/Three (2003).mkv", "three")
	h.film("Films/Open/Four (2004).mkv", "four")
	h.film("Films/Open/Five (2005).mkv", "five")
	h.look()
	h.watch("ann", "Films/Locked/Deeper/Two (2002).mkv")

	h.remove("Films/Open/Three (2003).mkv")
	h.film("Films/Open/Six (2006).mkv", "six")
	faulty(t, func(p string) error {
		if p == h.path("Films/Locked") || p == h.path("Films/Open/Five (2005).mkv") {
			return os.ErrPermission
		}
		return nil
	})
	res := h.look()
	if res.Added != 1 || res.Missing != 1 || res.Unread != 3 || res.Away != "" {
		t.Errorf("%+v, want one new, one gone, three that cannot be read", res)
	}
	h.shows("~Five (2005); Four (2004); ~One (2001); Six (2006); ~Two (2002)")
	if h.folder("Films").AwaySince != 0 {
		t.Error("the whole folder is called away")
	}
	touch = func(string) error { return nil }
	if res := h.look(); res.Added+res.Moved+res.Missing+res.Unread != 0 {
		t.Errorf("when they can be read again: %+v", res)
	}
	h.shows("Five (2005); Four (2004); One (2001); Six (2006); Two (2002)")
	h.marked(map[string]string{"ann Films/Locked/Deeper/Two (2002).mkv": "watched"})

	// Something in it was moved out of it meanwhile. It is known by its
	// content once the folder can be read; until then it is another copy.
	h.move("Films/Locked/Deeper/Two (2002).mkv", "Films/Open/two again.mkv")
	faulty(t, func(p string) error {
		if p == h.path("Films/Locked") {
			return os.ErrPermission
		}
		return nil
	})
	h.look()
	h.shows("Five (2005); Four (2004); ~One (2001); Six (2006); Two (2002) [2]")
	h.marked(map[string]string{"ann Films/Open/two again.mkv": "watched"})
	touch = func(string) error { return nil }
	h.look()
	h.shows("Five (2005); Four (2004); One (2001); Six (2006); two again")
	h.marked(map[string]string{"ann Films/Open/two again.mkv": "watched"})
}

// A drive that hangs keeps the look waiting, and nobody else: a place can
// be saved all the while. The look gives up after a time, and as long as
// the drive has not answered, it is not asked again. (What is checked is the
// order in which things happen, not how long they take: the machine may be
// busy.)
func TestADriveThatHangs(t *testing.T) {
	old := drivePatience
	defer func() { drivePatience = old }()
	h := newHouse(t, "Films", "TV")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/Two (2002).mkv", "two")
	h.write("Films/Two (2002).nfo", []byte(`<movie><title>Two</title></movie>`))
	h.film("TV/Good Show S01E01.mkv", "s1e1")
	h.look()
	one := h.item("Films/One (2001).mkv")
	h.film("Films/Three (2003).mkv", "three")
	h.write("Films/Three (2003).nfo", []byte(`<movie><title>Three</title></movie>`))

	// hang keeps everybody waiting who asks for something, until release.
	hang := func(t *testing.T, at string) (asked func() int, release func()) {
		var mu sync.Mutex
		n, released := 0, make(chan struct{})
		faulty(t, func(p string) error {
			if p == h.path(at) {
				mu.Lock()
				n++
				mu.Unlock()
				<-released
			}
			return nil
		})
		return func() int { mu.Lock(); defer mu.Unlock(); return n }, func() { close(released) }
	}
	look := func() chan ScanResult {
		done := make(chan ScanResult, 1)
		go func() { res, _ := Scan(h.d, h.libs["Films"]); done <- res }()
		return done
	}
	away := func() bool {
		away, _ := StillAway(context.Background(), h.d, h.libs["Films"])
		return away
	}
	for _, at := range []string{"Films", "Films/Two (2002).mkv", "Films/Three (2003).nfo"} {
		t.Run("at "+path.Base(at), func(t *testing.T) {
			h.t = t
			drivePatience = time.Second
			asked, release := hang(t, at)
			if res := <-look(); res.Away != Silent {
				t.Errorf("%+v, want it away because the drive is silent", res)
			}
			h.shows("~One (2001); ~Two (2002); Good Show 1x1")
			for range 3 {
				if !away() {
					t.Error("the drive still hangs, and the folder is taken to be back")
				}
			}
			if n := asked(); n != 1 {
				t.Errorf("the drive was asked %d times while it hung", n)
			}
			release()
			for i := 0; i < 500 && away(); i++ {
				time.Sleep(20 * time.Millisecond)
			}
			touch = func(string) error { return nil }
			drivePatience = old
			undone := h.look()
			if undone.Away != "" || undone.Missing != 0 {
				t.Errorf("after it answered: %+v", undone)
			}
			h.shows("One (2001); Three (2003); Two (2002); Good Show 1x1")

			// As before, and now somebody watches a film while the look waits.
			forget := func() {
				h.move("Films/Three (2003).mkv", "three.mkv")
				h.look()
				h.move("three.mkv", "Films/Three (2003).mkv")
				h.d.Exec(`DELETE FROM items WHERE title='Three'`)
				h.d.Exec(`DELETE FROM item_fts WHERE title='Three'`)
			}
			forget()
			drivePatience = 10 * time.Minute
			asked, release = hang(t, at)
			done := look()
			for i := 0; i < 3000 && asked() == 0; i++ {
				time.Sleep(10 * time.Millisecond)
			}
			if err := saveReport(h.d, "ann", one, Report{Place: 600_000, Length: 6_000_000, Played: NotSaid}); err != nil {
				t.Error(err)
			}
			select {
			case res := <-done:
				t.Errorf("the look did not wait for the drive, so this proves nothing: %+v", res)
				done <- res
			default:
			}
			release()
			if res := <-done; res.Away != "" || res.Added != 1 {
				t.Errorf("when it answered: %+v", res)
			}
			forget()
		})
	}
}
