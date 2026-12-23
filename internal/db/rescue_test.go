package db

import (
	"bytes"
	"database/sql"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// row is what one person has watched of one film.
type row struct {
	place, length, at int64
	watched           bool
}

func id(kind byte, n int) string { return fmt.Sprintf("%02x%030x", kind, n) }

func marksIn(t *testing.T, d *sql.DB) map[string]row {
	t.Helper()
	rows, err := d.Query(`SELECT user_id, item_id, position_ms, duration_ms, played, updated_at FROM progress`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]row{}
	for rows.Next() {
		var user, item string
		var m row
		if err := rows.Scan(&user, &item, &m.place, &m.length, &m.watched, &m.at); err != nil {
			t.Fatal(err)
		}
		out[user+" "+item] = m
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return out
}

func run(t *testing.T, d *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// weeks fills a data folder with a household of two people and 600 films, a
// copy of its database that is three weeks old, and what was watched since.
// It returns the marks in the copy and the present ones.
func weeks(t *testing.T, dir string) (copied, now map[string]row) {
	t.Helper()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-40 * 24 * time.Hour).Unix()
	for i, name := range []string{"Ane", "Bo"} {
		run(t, d, `INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,?,'$argon2id$x',?,?)`, id('u', i), name, []string{"owner", "member"}[i], start)
	}
	run(t, d, `INSERT INTO libraries(id,name,path,created_at) VALUES('films','Films','/sample/films',?)`, start)
	tx, _ := d.Begin()
	for i := range 600 {
		tx.Exec(`INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES(?,'films','movie',?,?,?)`, id('i', i), fmt.Sprint("Film ", i), fmt.Sprint("film ", i), start)
		tx.Exec(`INSERT INTO versions(id,item_id) VALUES(?,?)`, id('v', i), id('i', i))
		tx.Exec(`INSERT INTO files(id,version_id,library_id,rel_path,size,mtime,fingerprint) VALUES(?,?,'films',?,?,1,?)`, id('f', i), id('v', i), fmt.Sprint("Film ", i, ".mkv"), 5000+i, fmt.Sprint("print", i))
	}
	watch := func(user, film int, m row) {
		if _, err := tx.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,?,?)
			ON CONFLICT DO UPDATE SET position_ms=excluded.position_ms, duration_ms=excluded.duration_ms, played=excluded.played, updated_at=excluded.updated_at`,
			id('u', user), id('i', film), m.place, m.length, m.watched, m.at); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 300 {
		watch(0, i, row{place: int64(i%3) * 600_000, length: 7_000_000, watched: i%3 == 0, at: start + int64(i)})
		watch(1, i*2, row{place: 900_000, length: 7_000_000, at: start + int64(i)})
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	copied = marksIn(t, d)
	if out, err := CopyIfDue(d, dir, time.Now().Add(-21*24*time.Hour)); out == "" || err != nil {
		t.Fatal(out, err)
	}
	tx, _ = d.Begin()
	since := time.Now().Add(-20 * 24 * time.Hour).Unix()
	for i := range 300 {
		watch(0, i+150, row{length: 7_000_000, watched: true, at: since + int64(i)})
		if i%2 == 0 {
			watch(1, i, row{place: 2_000_000 + int64(i), length: 7_000_000, watched: i%4 == 0, at: since + int64(i)})
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	now = marksIn(t, d)
	d.Close()
	return copied, now
}

// owners says which table or index each page of a database belongs to.
func owners(t *testing.T, path string) map[int64]string {
	t.Helper()
	d, err := once(path, "mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	rows, err := d.Query(`SELECT pageno, name, pagetype FROM dbstat`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var page int64
		var name, kind string
		rows.Scan(&page, &name, &kind)
		out[page] = name + " " + kind
	}
	return out
}

// put copies a folder's files, which are few, to a new one.
func put(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	return to
}

// A page or a few of the database are spoilt, as nobody may have noticed for
// weeks, and the newest copy is three weeks old. Nothing of what can still
// be read is lost, and nothing is worse than in the copy.
func TestWhatWasWatchedSinceTheCopyIsReadFromTheDamagedFile(t *testing.T) {
	home := t.TempDir()
	copied, now := weeks(t, home)
	pages := owners(t, filepath.Join(home, FileName))
	of := map[string][]int64{}
	for page, name := range pages {
		of[name] = append(of[name], page)
	}
	for _, list := range of {
		slices.Sort(list)
	}
	marks := of["progress leaf"]
	if len(marks) < 10 || len(of["progress internal"]) != 1 {
		t.Fatalf("the marks are on too few pages to say anything: %v", of)
	}
	rnd := rand.New(rand.NewSource(7))
	noise := func(n int) []byte { b := make([]byte, n); rnd.Read(b); return b }
	const size = 4096
	at := func(pages ...int64) func(string) {
		return func(p string) {
			for _, page := range pages {
				overwrite(t, p, (page-1)*size, noise(size))
			}
		}
	}
	type story struct {
		name string
		do   func(path string)
		most int    // how many of the 450 marks that are newer may be lost
		read string // what the owner is told
	}
	stories := []story{
		{"a page of an index", at(of["items_library leaf"][1]), 0, ReadAll},
		{"the index of the marks", at(of["sqlite_autoindex_progress_1 internal"][0]), 0, ReadAll},
		{"a page of the list of films", at(of["items leaf"][3]), 0, ReadAll},
		{"the first page of the marks", at(marks[0]), 45, ReadSome},
		{"a page of the marks in the middle", at(marks[len(marks)/2]), 45, ReadSome},
		{"the last page of the marks", at(marks[len(marks)-1]), 45, ReadSome},
		{"three pages of the marks", at(marks[2], marks[5], marks[6]), 3 * 45, ReadSome},
		{"300 bytes within a page of the marks", func(p string) { overwrite(t, p, (marks[4]-1)*size+2000, noise(300)) }, 45, ReadSome},
		{"a number on a page of the marks is far off, and another page is gone", func(p string) {
			// The number stands behind the length at the beginning of the row
			// that comes first: two bytes that say 128 to 16,383 become five.
			f, _ := os.Open(p)
			defer f.Close()
			b := make([]byte, size)
			for _, page := range marks {
				f.ReadAt(b, (page-1)*size)
				row := int(b[8])<<8 | int(b[9]) // where the first row of the page is
				if b[row+1]&0x80 != 0 && b[row+2]&0x80 == 0 {
					overwrite(t, p, (page-1)*size+int64(row)+1, []byte{0xff, 0xff, 0xff, 0xff, 0x7f})
					break
				}
			}
			overwrite(t, p, (marks[len(marks)-3]-1)*size, noise(size))
		}, 90, ReadSome},
		{"a page of the marks is all zeros", func(p string) { overwrite(t, p, (marks[4]-1)*size, make([]byte, size)) }, 45, ReadSome},
		{"the page that says where the marks are", at(of["progress internal"][0]), 450, ReadNone},
		{"the first page", at(1), 450, ReadNone},
		{"its end is gone", func(p string) { os.Truncate(p, (marks[len(marks)/2]-1)*size) }, 449, ReadSome},
	}
	for i := range 12 {
		var some []int64
		for range 1 + i/3 {
			some = append(some, 2+rnd.Int63n(int64(len(pages)-1)))
		}
		most := 0
		for _, p := range some {
			switch pages[p] {
			case "progress leaf":
				most += 45
			case "progress internal", "sqlite_schema leaf":
				most = 450
			}
		}
		stories = append(stories, story{fmt.Sprint("pages ", some), at(some...), most, ""})
	}
	for _, st := range stories {
		t.Run(st.name, func(t *testing.T) {
			dir := put(t, home)
			path := filepath.Join(dir, FileName)
			st.do(path)
			left, _ := os.ReadFile(path)
			d, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			n := noteIn(d)
			if n == nil || n.Why != "damaged" || n.CopyOf == 0 {
				t.Fatalf("the damage was not noticed: %+v", n)
			}
			if kept, err := os.ReadFile(filepath.Join(dir, n.Aside)); err != nil || !bytes.Equal(kept, left) {
				t.Errorf("the file put aside is not as it was: %d and %d bytes, %v", len(kept), len(left), err)
			}
			got := marksIn(t, d)
			lost := 0
			for key, want := range now {
				if got[key] == want {
					continue
				}
				lost++
				if old, known := copied[key]; got[key] != old {
					t.Errorf("%s: %+v, but the copy has %+v (%v) and the damaged file %+v", key, got[key], old, known, want)
				}
			}
			for key, m := range got {
				if _, known := now[key]; !known {
					t.Errorf("%s: %+v is in neither of the two", key, m)
				}
			}
			if lost > st.most {
				t.Errorf("%d marks are lost, and no more than %d were on those pages", lost, st.most)
			}
			if st.read != "" && n.Since != st.read || n.Since == ReadAll && lost > 0 || n.Since == ReadNone && lost == 0 {
				t.Errorf("the owner is told %q, with %d lost", n.Since, lost)
			}
			t.Logf("lost %d, %s", lost, n.Since)
			var said string
			if d.QueryRow(`PRAGMA integrity_check`).Scan(&said); said != "ok" {
				t.Errorf("the database in use: %s", said)
			}
			if d.QueryRow(`PRAGMA foreign_key_check`).Scan(&said); said != "ok" {
				t.Errorf("a row of %s points to nothing", said)
			}
			files, _ := filepath.Glob(path + ".rest*")
			if len(files) != 0 {
				t.Errorf("left over: %v", files)
			}
		})
	}
}

// A row can be read and still say what cannot be true: it is on a page that
// was partly overwritten. Such a row is nobody's, and changes nothing.
func TestARowThatCannotBeTrueIsPassedOver(t *testing.T) {
	dir := t.TempDir()
	weeks(t, dir)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	before := marksIn(t, d)
	now := time.Now().Unix()
	film := func(n int) string { return id('i', n) }
	ane := id('u', 0)
	run(t, d, `PRAGMA foreign_keys=0`)
	run(t, d, `PRAGMA ignore_check_constraints=1`)
	d.SetMaxOpenConns(1)
	run(t, d, `PRAGMA foreign_keys=0`)
	bad := [][]any{
		{ane, film(450), -5, 7_000_000, 0, now},
		{ane, film(451), 700_000, 7_000_000, 0, now + 90*24*3600},
		{ane, film(452), 700_000, 7_000_000, 7, now},
		{ane, film(453), 90_000_000, 7_000_000, 0, now},
		{ane, film(454), 700_000, int64(1) << 50, 0, now},
		{ane, film(455), "noise", 7_000_000, 0, now},
		{ane, film(456), 700_000, []byte{1, 2}, 0, now},
		{ane, film(457), 700_000, 7_000_000, 1.5, now},
		{ane, film(458), 700_000, 7_000_000, 0, -now},
		{[]byte{9, 9}, film(459), 700_000, 7_000_000, 0, now},
		{"nobody", film(460), 700_000, 7_000_000, 0, now},
		{ane, []byte{8}, 700_000, 7_000_000, 0, now},
		{ane, "no such film", 700_000, 7_000_000, 0, now},
	}
	for _, v := range bad {
		run(t, d, `INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,?,?)`, v...)
	}
	run(t, d, `UPDATE progress SET position_ms=-1, updated_at=? WHERE user_id=? AND item_id=?`, now, ane, film(7)) // the copy knows better
	kept := func(user, folder, rel any, size any, place, at any) {
		run(t, d, `INSERT INTO kept_marks(user_id,folder,rel_path,size,fingerprint,position_ms,duration_ms,played,updated_at,kept_at) VALUES(?,?,?,?,'p',?,7000000,0,?,?)`, user, folder, rel, size, place, at, now)
	}
	kept(ane, "/sample/out", "Good.mkv", 9000, 700_000, now)
	kept(ane, "/sample/out", "Bad 1.mkv", 9000, -700_000, now)
	kept(ane, "/sample/out", "Bad 2.mkv", -1, 700_000, now)
	kept(ane, []byte{0xff}, "Bad 3.mkv", 9000, 700_000, now)
	kept(ane, "/sample/out", "Bad 4\x00.mkv", 9000, 700_000, now)
	kept("nobody", "/sample/out", "Bad 5.mkv", 9000, 700_000, now)
	kept(ane, "/sample/out", "Bad 6.mkv", 9000, 700_000, now+90*24*3600)
	// (Bo has another name since, and somebody else has theirs.)
	run(t, d, `UPDATE users SET name='Bodil' WHERE name='Bo'`)
	run(t, d, `INSERT INTO users(id,name,password_hash,role,created_at) VALUES('short','Dan','$argon2id$x','member',1),(?,'Eve','no password','member',1),(?,'Finn','$argon2id$x','king',1),(?,'BO','$argon2id$x','member',1),(?,'Gro','$argon2id$x','member',1)`,
		id('u', 11), id('u', 12), id('u', 13), id('u', 14))
	var page int64
	d.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name='items_lookup'`).Scan(&page)
	d.Close()
	overwrite(t, filepath.Join(dir, FileName), (page-1)*4096, make([]byte, 4096))

	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if n := noteIn(d); n == nil || n.Since != ReadSome {
		t.Errorf("the owner is told %+v", n)
	}
	delete(before, ane+" "+film(7))
	got := marksIn(t, d)
	if m := got[ane+" "+film(7)]; m.place != 600_000 {
		t.Errorf("the mark of which the damaged file said nonsense is %+v", m)
	}
	delete(got, ane+" "+film(7))
	if len(got) != len(before) {
		t.Errorf("%d marks, want %d", len(got), len(before))
	}
	for key, m := range got {
		if before[key] != m {
			t.Errorf("%s: %+v, want %+v", key, m, before[key])
		}
	}
	var names string
	d.QueryRow(`SELECT group_concat(rel_path) FROM kept_marks`).Scan(&names)
	if names != "Good.mkv" {
		t.Errorf("kept: %s", names)
	}
	d.QueryRow(`SELECT group_concat(name) FROM (SELECT name FROM users ORDER BY name)`).Scan(&names)
	if names != "Ane,Bo,Gro" {
		t.Errorf("accounts: %s", names)
	}
}

// The program can be ended at any moment while the copy takes the place of
// the damaged database: by a power cut, or by somebody who sees no window.
// The next start then finishes it, with everything that had been read, or
// begins anew.
func TestAnEndInTheMiddleOfPuttingTheCopyInPlace(t *testing.T) {
	home := t.TempDir()
	_, now := weeks(t, home)
	d, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	var page int64
	d.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name='items_lookup'`).Scan(&page)
	// The newest mark is only in the file beside the database.
	d.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	last := row{place: 3_000_000, length: 7_000_000, at: time.Now().Unix()}
	run(t, d, `INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,0,?)`, id('u', 0), id('i', 599), last.place, last.length, last.at)
	now[id('u', 0)+" "+id('i', 599)] = last
	base := t.TempDir()
	os.CopyFS(base, os.DirFS(home))
	d.Close()
	path := func(dir string) string { return filepath.Join(dir, FileName) }
	overwrite(t, path(base), (page-1)*4096, make([]byte, 4096))
	damaged, _ := os.ReadFile(path(base))
	beside, _ := os.ReadFile(path(base) + "-wal")
	if len(beside) == 0 {
		t.Fatal("there is nothing in the file beside the database")
	}
	made := copiesIn(filepath.Join(base, backupDir, dailyDir))

	at := time.Now().Add(-time.Hour)
	ready := func(t *testing.T, dir string) *Note {
		n := &Note{Why: "damaged", CopyOf: made[0].at.Unix(), At: at.Unix()}
		n.Aside = n.aside()
		from := filepath.Join(dir, backupDir, dailyDir, filepath.Base(made[0].path))
		if err := n.makeReady(from, path(dir), path(dir)+".restored", at); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, end := range []struct {
		name string
		do   func(t *testing.T, dir string)
	}{
		{"before anything", func(t *testing.T, dir string) {}},
		{"while the copy is made", func(t *testing.T, dir string) {
			os.WriteFile(path(dir)+".restoring", damaged[:50_000], 0o600)
			os.WriteFile(path(dir)+".restoring-journal", damaged[:9_000], 0o600)
			os.WriteFile(path(dir)+".restoring-wal", beside, 0o600)
		}},
		{"when it is ready", func(t *testing.T, dir string) { ready(t, dir) }},
		{"after the damaged one was put aside", func(t *testing.T, dir string) {
			n := ready(t, dir)
			os.Rename(path(dir), filepath.Join(dir, n.Aside))
		}},
		{"after what is beside it was, too", func(t *testing.T, dir string) {
			n := ready(t, dir)
			os.Rename(path(dir), filepath.Join(dir, n.Aside))
			os.Rename(path(dir)+"-wal", filepath.Join(dir, n.Aside+"-wal"))
		}},
	} {
		t.Run(end.name, func(t *testing.T) {
			dir := put(t, base)
			end.do(t, dir)
			for range 2 { // and the start after that finds nothing to do
				d, err := Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				got := marksIn(t, d)
				for key, want := range now {
					if got[key] != want {
						t.Errorf("%s: %+v, want %+v", key, got[key], want)
					}
				}
				n := noteIn(d)
				if n == nil || n.Why != "damaged" || n.CopyOf != made[0].at.Unix() || n.Since != ReadAll {
					t.Fatalf("the owner is told %+v", n)
				}
				if kept, _ := os.ReadFile(filepath.Join(dir, n.Aside)); !bytes.Equal(kept, damaged) {
					t.Error("the damaged file is not kept as it was")
				}
				if kept, _ := os.ReadFile(filepath.Join(dir, n.Aside+"-wal")); !bytes.Equal(kept, beside) {
					t.Error("nor is what was beside it")
				}
				if left, _ := filepath.Glob(path(dir) + ".rest*"); len(left) != 0 {
					t.Errorf("left over: %v", left)
				}
				d.Close()
			}
		})
	}
}

// What an earlier start had made ready and never used is not taken for the
// newest copy months later, and nothing put aside is ever written over.
func TestAnOldFinishedFileIsNotUsed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	watched(t, dir, 42000)
	copied := makeCopy(t, dir, time.Now().Add(-90*24*time.Hour))
	n := &Note{Why: "damaged", At: time.Now().Add(-80 * 24 * time.Hour).Unix()}
	if err := n.makeReady(copied, path, path+".restored", time.Now()); err != nil {
		t.Fatal(err)
	}
	setPlace(t, dir, 43000)
	makeCopy(t, dir, time.Now().Add(-26*time.Hour))
	os.Truncate(path, 5000)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if place := placeIn(t, d); place != 43000 {
		t.Errorf("the place is %d, want the one in the newest copy", place)
	}
	d.Close()

	// The damaged file was put aside, the program ended, and an earlier
	// version made a new one meanwhile.
	os.WriteFile(filepath.Join(dir, n.aside()), []byte("the damaged one"), 0o600)
	os.WriteFile(path, []byte("a new one"), 0o600)
	if err := putAside(path, n.aside()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, n.aside())); string(b) != "the damaged one" {
		t.Errorf("a file put aside was written over: %q", b)
	}
	if all, _ := filepath.Glob(filepath.Join(dir, "localmedia-damaged-*.db")); len(all) != 3 {
		t.Errorf("put aside: %v", all)
	}
}

// The first start after an update finds a page spoilt that nobody has
// missed, and there is no copy at all: the version before was the first one
// here. This version has to change the database, and a damaged one cannot be
// changed. So it begins with a new one, and fetches the accounts, the
// folders and what was watched out of the old.
func TestDamageWithoutACopyAtTheFirstStartAfterAnUpdate(t *testing.T) {
	for _, spoilt := range []string{"items_library", "items", "sqlite_autoindex_files_1"} {
		t.Run(spoilt, func(t *testing.T) {
			films, dir := t.TempDir(), t.TempDir()
			path := filepath.Join(dir, FileName)
			orig := migrations
			defer func() { migrations = orig }()
			migrations = orig[:6]
			d, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			run(t, d, `INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,'Ane','$argon2id$a','owner',1),(?,'Bo','$argon2id$b','member',1)`, id('u', 0), id('u', 1))
			run(t, d, `INSERT INTO libraries(id,name,path,created_at) VALUES(?,'Films',?,1)`, id('l', 0), films)
			for i := range 40 {
				name := fmt.Sprintf("Film %c%c (2001).mkv", 'A'+i/26, 'A'+i%26)
				os.WriteFile(filepath.Join(films, name), bytes.Repeat([]byte{byte(i)}, 3000+i), 0o600)
				run(t, d, `INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES(?,?,'movie',?,?,1)`, id('i', i), id('l', 0), name, name)
				run(t, d, `INSERT INTO versions(id,item_id) VALUES(?,?)`, id('v', i), id('i', i))
				run(t, d, `INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES(?,?,?,?,?,1)`, id('f', i), id('v', i), id('l', 0), name, 3000+i)
				run(t, d, `INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,7000000,?,?)`, id('u', i%2), id('i', i), 600_000+i, i%3 == 0, 1_700_000_000+i)
			}
			var page int64
			d.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name=?`, spoilt).Scan(&page)
			d.Close()
			overwrite(t, path, (page-1)*4096, make([]byte, 4096))
			left, _ := os.ReadFile(path)

			migrations = orig
			if d, err = Open(dir); err != nil {
				t.Fatalf("the program does not start: %v", err)
			}
			defer d.Close()
			n := noteIn(d)
			if n == nil || n.Why != "damaged" || n.CopyOf != 0 || n.Aside == "" || n.Since != ReadAll {
				t.Fatalf("the owner is told %+v", n)
			}
			if kept, _ := os.ReadFile(filepath.Join(dir, n.Aside)); !bytes.Equal(kept, left) {
				t.Error("the old file is not kept as it was")
			}
			if _, err := library.Scan(d, id('l', 0)); err != nil {
				t.Fatal(err)
			}
			for i := range 40 {
				var m row
				name := fmt.Sprintf("Film %c%c (2001).mkv", 'A'+i/26, 'A'+i%26)
				err := d.QueryRow(`SELECT p.position_ms, p.duration_ms, p.played, p.updated_at FROM files f JOIN versions v ON v.id=f.version_id JOIN progress p ON p.item_id=v.item_id
					WHERE f.rel_path=? AND p.user_id=?`, name, id('u', i%2)).Scan(&m.place, &m.length, &m.watched, &m.at)
				if want := (row{int64(600_000 + i), 7_000_000, int64(1_700_000_000 + i), i%3 == 0}); err != nil || m != want {
					t.Errorf("%s: %+v %v, want %+v", name, m, err, want)
				}
			}
			if all := marksIn(t, d); len(all) != 40 {
				t.Errorf("%d marks, want 40", len(all))
			}
		})
	}
}
