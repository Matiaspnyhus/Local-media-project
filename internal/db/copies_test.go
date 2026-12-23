package db

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// watched fills a new database with an account and a few hundred films,
// one of them watched up to a place, and returns that place as it is read
// back by placeIn.
func watched(t *testing.T, dir string, place int64) {
	t.Helper()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	tx, _ := d.Begin()
	must := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES('u','tester','x','owner',0)`)
	must(`INSERT INTO libraries(id,name,path,created_at) VALUES('l','media','/sample/media',0)`)
	for i := range 400 {
		must(`INSERT INTO items(id,library_id,kind,title,sort_title,overview,created_at) VALUES(?,'l','movie',?,?,?,0)`,
			fmt.Sprint("i", i), fmt.Sprint("Film ", i), fmt.Sprint("film ", i), strings.Repeat("A made-up story. ", 20))
	}
	must(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u','i7',?,100000,0,1)`, place)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func placeIn(t *testing.T, d *sql.DB) int64 {
	t.Helper()
	var place int64
	if err := d.QueryRow(`SELECT position_ms FROM progress WHERE item_id='i7'`).Scan(&place); err != nil {
		t.Errorf("the place is gone: %v", err)
	}
	return place
}

func noteIn(d *sql.DB) *Note {
	var b []byte
	if d.QueryRow(`SELECT value FROM settings WHERE key=?`, NoteKey).Scan(&b) != nil {
		return nil
	}
	n := &Note{}
	json.Unmarshal(b, n)
	return n
}

func setPlace(t *testing.T, dir string, place int64) {
	t.Helper()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Exec(`UPDATE progress SET position_ms=?`, place)
}

// makeCopy makes a daily copy as if it were the given time.
func makeCopy(t *testing.T, dir string, at time.Time) string {
	t.Helper()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	out, err := CopyIfDue(d, dir, at)
	if err != nil || out == "" {
		t.Fatalf("no copy was made: %q %v", out, err)
	}
	return out
}

func overwrite(t *testing.T, path string, from int64, b []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteAt(b, from); err != nil {
		t.Fatal(err)
	}
}

// harm holds the ways a database file is found damaged or empty after a
// crash, a full disk or a failing drive.
var harm = []struct {
	name, why string
	do        func(t *testing.T, path string, size int64)
}{
	{"cut in half", "damaged", func(t *testing.T, p string, size int64) { os.Truncate(p, size/2) }},
	{"nothing but zeros", "damaged", func(t *testing.T, p string, size int64) { overwrite(t, p, 0, make([]byte, size)) }},
	{"its first bytes gone", "damaged", func(t *testing.T, p string, size int64) { overwrite(t, p, 0, make([]byte, 100)) }},
	{"60 KB in the middle overwritten", "damaged", func(t *testing.T, p string, size int64) {
		overwrite(t, p, size/3, bytes.Repeat([]byte("not a database "), 4096))
	}},
	{"another file under its name", "damaged", func(t *testing.T, p string, size int64) {
		os.WriteFile(p, bytes.Repeat([]byte("shopping list\n"), 9000), 0o600)
	}},
	{"no bytes in it", "empty", func(t *testing.T, p string, size int64) { os.Truncate(p, 0) }},
	{"deleted", "empty", func(t *testing.T, p string, size int64) { os.Remove(p) }},
	{"replaced by a new one without accounts", "empty", func(t *testing.T, p string, size int64) {
		// What v0.3.1 did at a start without its database.
		os.Remove(p)
		d, err := sql.Open("sqlite", address(p, "_pragma=journal_mode(WAL)"))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		if err := migrate(d, filepath.Dir(p)); err != nil {
			t.Fatal(err)
		}
	}},
}

func TestDamagedOrEmptyDatabaseIsReplacedByTheNewestCopy(t *testing.T) {
	for _, h := range harm {
		t.Run(h.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, FileName)
			watched(t, dir, 41000)
			makeCopy(t, dir, time.Now().Add(-50*time.Hour))
			setPlace(t, dir, 42000)
			at := time.Now().Add(-26 * time.Hour)
			makeCopy(t, dir, at)
			setPlace(t, dir, 43000) // what the copy cannot know

			st, _ := os.Stat(path)
			h.do(t, path, st.Size())
			left, _ := os.ReadFile(path)
			d, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if place := placeIn(t, d); place != 42000 {
				t.Errorf("the place is %d, want the one in the newest copy, 42000", place)
			}
			n := noteIn(d)
			if n == nil || n.Why != h.why || n.CopyOf != at.Unix() || time.Since(time.Unix(n.At, 0)) > time.Minute {
				t.Fatalf("the note for the owner: %+v, want %q and the copy from %d", n, h.why, at.Unix())
			}
			if h.name == "deleted" {
				if n.Aside != "" {
					t.Errorf("there was nothing to put aside, and yet %q", n.Aside)
				}
				return
			}
			if !strings.Contains(n.Aside, h.why) {
				t.Errorf("put aside as %q, a name that does not say why", n.Aside)
			}
			if kept, err := os.ReadFile(filepath.Join(dir, n.Aside)); err != nil || !bytes.Equal(kept, left) {
				t.Errorf("what was put aside is not the file as it was (%d and %d bytes, %v)", len(kept), len(left), err)
			}
			// The next start finds nothing wrong, and says nothing new.
			d.Close()
			if d, err = Open(dir); err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if again := noteIn(d); again == nil || *again != *n || placeIn(t, d) != 42000 {
				t.Errorf("after another start the note is %+v", again)
			}
		})
	}
}

// The newest entries may still be in the file SQLite keeps beside the
// database. It is put aside with the database it belongs to: worked into
// the copy, it would damage that too.
func TestFilesBesideADamagedDatabaseGoWithIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	watched(t, dir, 42000)
	makeCopy(t, dir, time.Now())
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Exec(`UPDATE progress SET position_ms=99000`)
	d.Exec(`UPDATE items SET overview='rewritten, so that most pages are in the other file'`)
	wal, err := os.ReadFile(path + "-wal")
	if err != nil || len(wal) == 0 {
		t.Fatalf("nothing to test with: %d bytes, %v", len(wal), err)
	}
	d.Close()
	os.WriteFile(path, make([]byte, 40960), 0o600)
	os.WriteFile(path+"-wal", wal, 0o600)
	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if place := placeIn(t, d); place != 42000 {
		t.Errorf("the place is %d, want the copy's", place)
	}
	n := noteIn(d)
	if n == nil {
		t.Fatal("no note for the owner")
	}
	if kept, err := os.ReadFile(filepath.Join(dir, n.Aside+"-wal")); err != nil || !bytes.Equal(kept, wal) {
		t.Errorf("the file beside it was not kept with it: %d bytes, %v", len(kept), err)
	}
	var said string
	if d.QueryRow(`PRAGMA integrity_check`).Scan(&said); said != "ok" {
		t.Errorf("the database in use: %s", said)
	}
}

func TestOnlyAGoodCopyIsUsed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	now := time.Now()
	orig := migrations
	defer func() { migrations = orig }()

	// The updater's kind, made by an earlier version: old, but good.
	migrations = orig[:6]
	watched(t, dir, 42000)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old, err := Backup(d, dir, 6)
	d.Close()
	if err != nil {
		t.Fatal(err)
	}
	migrations = orig
	day := func(hours int) string { return now.Add(time.Duration(hours) * time.Hour).UTC().Format(stampStyle) }
	os.Rename(old, filepath.Join(dir, "backups", "localmedia-schema6-"+day(-500)+".db"))
	daily := filepath.Join(dir, "backups", "daily")

	// Newer, and none of them of any use.
	setPlace(t, dir, 43000)
	whole, err := os.ReadFile(makeCopy(t, dir, now.Add(-300*time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(daily, "localmedia-"+day(-300)+".db"), whole[:len(whole)/2], 0o600)
	os.WriteFile(filepath.Join(daily, "localmedia-"+day(-200)+".db"), nil, 0o600)
	os.WriteFile(filepath.Join(daily, "localmedia-"+day(-100)+".db"), []byte("not a database at all"), 0o600)
	os.WriteFile(filepath.Join(daily, "making-a-copy.tmp"), whole, 0o600)           // never finished
	os.WriteFile(filepath.Join(daily, "localmedia-"+day(9000)+".db"), whole, 0o600) // made while the clock was wrong
	func() {
		migrations = append(append([]string{}, orig...), `CREATE TABLE from_the_future (x INTEGER);`)
		other := t.TempDir()
		watched(t, other, 44000)
		later, _ := os.ReadFile(filepath.Join(other, FileName))
		os.WriteFile(filepath.Join(daily, "localmedia-"+day(-50)+".db"), later, 0o600)
		migrations = orig
	}()

	os.Truncate(path, 3000)
	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if place := placeIn(t, d); place != 42000 {
		t.Errorf("the place is %d, want 42000 from the only good copy whose age is known", place)
	}
	var schema int
	if d.QueryRow(`PRAGMA user_version`).Scan(&schema); schema != SchemaVersion() {
		t.Errorf("the copy was not brought up to date: schema %d", schema)
	}
}

// Without any copy, what can still be read is used, as before, and the
// owner hears of it. A file that cannot be used at all is left alone, and
// the reason is given in words.
func TestDamageWithoutACopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	watched(t, dir, 42000)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var page, size int64
	d.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name='items_library'`).Scan(&page)
	d.QueryRow(`PRAGMA page_size`).Scan(&size)
	d.Close()
	overwrite(t, path, (page-1)*size, bytes.Repeat([]byte{0xff}, 300))
	if d, err = Open(dir); err != nil {
		t.Fatalf("a database that can be read in part was refused: %v", err)
	}
	if n := noteIn(d); n == nil || n.Why != "damaged" || n.CopyOf != 0 || n.Aside != "" || placeIn(t, d) != 42000 {
		t.Errorf("the note for the owner: %+v", n)
	}
	d.Close()

	junk := bytes.Repeat([]byte("nothing that can be used "), 3000)
	os.WriteFile(path, junk, 0o600)
	_, err = Open(dir)
	if err == nil || !strings.Contains(err.Error(), "damaged, and there is no good copy") || !strings.Contains(err.Error(), path) {
		t.Errorf("the message: %v", err)
	}
	if left, _ := os.ReadFile(path); !bytes.Equal(left, junk) {
		t.Error("the file was changed")
	}
}

func TestANewStartIsNotTakenForALoss(t *testing.T) {
	dir := t.TempDir()
	for range 2 { // the second time there is a database without accounts
		d, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if n := noteIn(d); n != nil {
			t.Errorf("a note on a new start: %+v", n)
		}
		if out, err := CopyIfDue(d, dir, time.Now()); out != "" || err != nil {
			t.Errorf("a copy of nothing: %q %v", out, err)
		}
		d.Close()
	}
}

func TestOneCopyADayAndSevenKept(t *testing.T) {
	dir := t.TempDir()
	watched(t, dir, 42000)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// The updater's copies are its own business.
	var updaters []string
	for range 2 {
		b, err := Backup(d, dir, SchemaVersion())
		if err != nil {
			t.Fatal(err)
		}
		mine := filepath.Join(dir, "backups", fmt.Sprintf("localmedia-schema6-2026010%d-101010.db", len(updaters)+1))
		os.Rename(b, mine)
		updaters = append(updaters, mine)
	}
	start := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	made := 0
	for hour := range 24 * 12 {
		out, err := CopyIfDue(d, dir, start.Add(time.Duration(hour)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if out != "" {
			made++
		}
	}
	if made != 12 {
		t.Errorf("%d copies in twelve days", made)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "backups", "daily", "*"))
	if len(left) != 7 || filepath.Base(left[0]) != "localmedia-20270106-120000.db" || filepath.Base(left[6]) != "localmedia-20270112-120000.db" {
		t.Errorf("kept: %q, want the newest seven and nothing else", left)
	}
	for _, p := range left {
		if !isGood(p) {
			t.Errorf("%s is not good", filepath.Base(p))
		}
	}
	for _, p := range updaters {
		if !isGood(p) {
			t.Errorf("the updater's copy %s was touched", filepath.Base(p))
		}
	}
	// A PC whose clock was a year ahead for a while still makes copies.
	if out, err := CopyIfDue(d, dir, start.Add(-24*30*time.Hour)); out == "" || err != nil {
		t.Errorf("no copy because of others from the future: %q %v", out, err)
	}
}

// The path of the data folder may hold characters that mean something in
// an address. On Windows it contains the name of the PC's user.
func TestDataFolderWithSignsInItsPath(t *testing.T) {
	names := []string{"C# work", "50%25 off", "what%41", "100% films", "a&b=c+d;e", "Blåbær – 映画", "x%", "#", "two  spaces", "it's [mine]"}
	if runtime.GOOS != "windows" {
		names = append(names, "what?mode=memory", "a:b|c", `back\slash`)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, name, "data")
			watched(t, dir, 42000)
			if st, err := os.Stat(filepath.Join(dir, FileName)); err != nil || st.Size() == 0 {
				t.Fatalf("the database is not in its folder: %v", err)
			}
			if there, _ := os.ReadDir(root); len(there) != 1 {
				t.Errorf("something was written beside the folder: %v", there)
			}
			made := makeCopy(t, dir, time.Now())
			if !isGood(made) {
				t.Error("the copy cannot be read back")
			}
			os.Truncate(filepath.Join(dir, FileName), 5000)
			d, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if placeIn(t, d) != 42000 {
				t.Error("the copy was not used")
			}
			if _, err := Backup(d, dir, SchemaVersion()); err != nil {
				t.Errorf("a backup: %v", err)
			}
		})
	}
}

// Versions up to v0.3.1 kept the database of such a folder in a file beside
// it. It is found there, and what was watched with it.
func TestDatabaseAnEarlierVersionPutElsewhereIsFound(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "C# work", "data")
	other := t.TempDir()
	watched(t, other, 42000)
	b, err := os.ReadFile(filepath.Join(other, FileName))
	if err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(root, "C")
	os.WriteFile(stray, b, 0o600)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if placeIn(t, d) != 42000 || noteIn(d) != nil {
		t.Errorf("not brought here as it was (note %+v)", noteIn(d))
	}
	d.Exec(`UPDATE progress SET position_ms=50000`)
	d.Close()
	if left, _ := os.ReadFile(stray); !bytes.Equal(left, b) {
		t.Error("the file it was found in was changed")
	}
	// From now on the one in the data folder counts.
	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if placeIn(t, d) != 50000 {
		t.Error("the old one was fetched again over the new one")
	}
	// Some other file with that name is nobody's database.
	os.WriteFile(filepath.Join(root, "D"), []byte("shopping list"), 0o600)
	e, err := Open(filepath.Join(root, "D# work", "data"))
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
}

// The numbers are SQLite's. (4874 is what it says on a disk that is full to
// the last byte: see TestADiskWithNoRoomAtAll.)
func TestCauses(t *testing.T) {
	for code, want := range map[int]string{
		13: Full, 4874: Full, 11: Damaged, 267: Damaged, 26: Damaged, 8: ReadOnly, 14: ReadOnly, 5: Busy, 261: Busy, 6: Busy,
		10: Failing, 266: Failing, 778: Failing, 4618: Failing, 1: Other, 19: Other,
	} {
		if got := causeOf(code); got != want {
			t.Errorf("%d is %q, want %q", code, got, want)
		}
	}
}

// bothKinds makes a copy of each kind, and says where such a copy belongs.
var bothKinds = map[string]struct {
	dir string
	do  func(d *sql.DB, dir string) (string, error)
}{
	"before an update": {backupDir, func(d *sql.DB, dir string) (string, error) { return Backup(d, dir, SchemaVersion()) }},
	"the day's":        {filepath.Join(backupDir, dailyDir), func(d *sql.DB, dir string) (string, error) { return CopyIfDue(d, dir, time.Now()) }},
}

// Until a copy is complete and has been looked over it does not have the
// name of one: not when the program ends while it is made, and not when it
// has come out damaged.
func TestOnlyACompleteCopyHasTheNameOfOne(t *testing.T) {
	real := copyInto
	defer func() { copyInto = real }()
	for name, kind := range bothKinds {
		t.Run(name, func(t *testing.T) {
			defer func() { copyInto = real }()
			dir := t.TempDir()
			watched(t, dir, 42000)
			d, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			files := func() []string {
				var out []string
				entries, _ := os.ReadDir(filepath.Join(dir, kind.dir))
				for _, e := range entries {
					if !e.IsDir() {
						out = append(out, e.Name())
					}
				}
				return out
			}

			// It comes out damaged, in the middle, where nothing notices who
			// only opens it. Then it is no copy, and that is said.
			copyInto = func(d *sql.DB, out string) error {
				if err := real(d, out); err != nil {
					return err
				}
				overwrite(t, out, 80_000, bytes.Repeat([]byte("spoilt "), 2000))
				return nil
			}
			if out, err := kind.do(d, dir); err == nil || out != "" {
				t.Errorf("a damaged copy was kept: %q", out)
			}
			if left := files(); len(left) != 0 {
				t.Errorf("a damaged copy is left: %v", left)
			}

			// The disk is full before it is complete.
			copyInto = func(d *sql.DB, out string) error {
				os.WriteFile(out, make([]byte, 5000), 0o600)
				return errors.New("no room")
			}
			if out, err := kind.do(d, dir); err == nil || out != "" || len(files()) != 0 {
				t.Errorf("half a copy was kept: %q %v", out, files())
			}

			// The program ends in the middle.
			copyInto = func(d *sql.DB, out string) error {
				os.WriteFile(out, make([]byte, 5000), 0o600)
				panic("the end")
			}
			func() {
				defer func() { recover() }()
				kind.do(d, dir)
			}()
			if left := files(); len(left) != 1 || copyName.MatchString(left[0]) {
				t.Errorf("what is left of it is called %v", left)
			}
			// What it left is in nobody's way.
			copyInto = real
			out, err := kind.do(d, dir)
			if err != nil || !isGood(out) || filepath.Dir(out) != filepath.Join(dir, kind.dir) || len(files()) != 1 {
				t.Errorf("the next copy: %q %v, and there is %v", out, err, files())
			}
		})
	}
}

// The newest copy was good when it was made, and is not any more: a page in
// the middle of it is spoilt. It opens, it has the accounts, and still the
// one before it is used.
func TestADamagedNewestCopyIsPassedOver(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	watched(t, dir, 41000)
	makeCopy(t, dir, time.Now().Add(-75*time.Hour))
	setPlace(t, dir, 42000)
	makeCopy(t, dir, time.Now().Add(-50*time.Hour))
	setPlace(t, dir, 43000)
	newest := makeCopy(t, dir, time.Now().Add(-25*time.Hour))
	overwrite(t, newest, 80_000, bytes.Repeat([]byte("spoilt "), 2000))
	before, _ := os.ReadFile(newest)
	os.Truncate(path, 3000)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if place := placeIn(t, d); place != 42000 {
		t.Errorf("the place is %d, want the one in the newest good copy, 42000", place)
	}
	var said string
	if d.QueryRow(`PRAGMA integrity_check`).Scan(&said); said != "ok" {
		t.Errorf("the database in use: %s", said)
	}
	if after, _ := os.ReadFile(newest); !bytes.Equal(before, after) {
		t.Error("the damaged copy was changed or removed")
	}
}
