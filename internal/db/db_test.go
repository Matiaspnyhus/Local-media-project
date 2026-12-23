package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestOpenCreatesSchemaWithWALAndFTS5(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	var mode string
	if err := d.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v; want wal", mode, err)
	}
	var v int
	d.QueryRow(`PRAGMA user_version`).Scan(&v)
	if v != SchemaVersion() {
		t.Fatalf("user_version = %d, want %d", v, SchemaVersion())
	}
	if _, err := d.Exec(`INSERT INTO item_fts(item_id, title) VALUES ('a','Amélie'), ('b','The Matrix Reloaded')`); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := d.QueryRow(`SELECT item_id FROM item_fts WHERE item_fts MATCH 'amelie'`).Scan(&id); err != nil || id != "a" {
		t.Fatalf("fts5 diacritics search: %q, %v", id, err)
	}
	if err := d.QueryRow(`SELECT item_id FROM item_fts WHERE item_fts MATCH 'matr*' ORDER BY rank`).Scan(&id); err != nil || id != "b" {
		t.Fatalf("fts5 prefix search: %q, %v", id, err)
	}
}

func TestDataSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO settings(key,value) VALUES('k','v')`); err != nil {
		t.Fatal(err)
	}
	d.Close()
	d, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var v string
	if err := d.QueryRow(`SELECT value FROM settings WHERE key='k'`).Scan(&v); err != nil || v != "v" {
		t.Fatalf("got %q, %v", v, err)
	}
}

// An older database must be backed up before it is upgraded, and a failing
// upgrade must leave it exactly as it was.
func TestUpgradeBacksUpFirstAndFailureChangesNothing(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Exec(`INSERT INTO settings(key,value) VALUES('watched','yes')`)
	d.Close()

	orig := migrations
	defer func() { migrations = orig }()

	// A good upgrade: backup appears, data kept, version bumped.
	migrations = append(append([]string{}, orig...), `CREATE TABLE extra (x INTEGER);`)
	d, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	backups, _ := filepath.Glob(filepath.Join(dir, "backups", "*.db"))
	if len(backups) != 1 {
		t.Fatalf("want 1 backup, got %v", backups)
	}
	b, err := sql.Open("sqlite", "file:"+filepath.ToSlash(backups[0]))
	if err != nil {
		t.Fatal(err)
	}
	var v string
	if err := b.QueryRow(`SELECT value FROM settings WHERE key='watched'`).Scan(&v); err != nil || v != "yes" {
		t.Fatalf("backup lacks data: %q, %v", v, err)
	}
	b.Close()

	// A broken upgrade: error, version unchanged, data intact.
	migrations = append(append([]string{}, migrations...), `CREATE TABLE ok (x INTEGER); THIS IS NOT SQL;`)
	if _, err := Open(dir); err == nil {
		t.Fatal("broken upgrade did not fail")
	} else {
		plain(t, err, "could not bring", "the version you had still works")
	}
	migrations = migrations[:len(migrations)-1]
	d, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.QueryRow(`SELECT value FROM settings WHERE key='watched'`).Scan(&v); err != nil || v != "yes" {
		t.Fatalf("data lost after failed upgrade: %q, %v", v, err)
	}
	var n int
	d.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name='ok'`).Scan(&n)
	if n != 0 {
		t.Fatal("failed upgrade left a table behind")
	}
}

// Schema 6 changes what is stored about some files: WebM is no longer
// called MKV, and the label on an HEVC picture in an MP4 is kept. Files
// inspected before it that may be affected must be marked for another
// inspection, and no others: inspecting a big library again takes a while.
func TestUpgradeToSchema6MarksFilesToInspectAgain(t *testing.T) {
	dir := t.TempDir()
	orig := migrations
	defer func() { migrations = orig }()
	migrations = orig[:5]
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	must := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must(`INSERT INTO libraries(id,name,path,created_at) VALUES('l','media','/sample/media',0)`)
	must(`INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES('i','l','movie','x','x',0)`)
	must(`INSERT INTO versions(id,item_id) VALUES('v','i')`)
	files := []struct {
		name, container string
		probed          int
		codecs          []string // picture first
		again           bool
	}{
		{"Clip.webm", "matroska", 1, []string{"vp9", "opus"}, true},
		{"NAMED.WEBM", "matroska", 1, []string{"h264", "aac"}, true},
		{"Web Video.mkv", "matroska", 1, []string{"av1", "opus"}, true},
		{"Film.mkv", "matroska", 1, []string{"h264", "ac3"}, false},
		{"Clip.mp4", "mp4", 1, []string{"av1", "aac"}, false},
		{"Phone Video.mp4", "mp4", 1, []string{"hevc", "aac"}, true},
		{"Ordinary.mp4", "mp4", 1, []string{"h264", "aac"}, false},
		{"Film in HEVC.mkv", "matroska", 1, []string{"hevc", "eac3"}, false},
		{"Not Inspected Yet.webm", "", 0, nil, false},
		{"Unreadable.webm", "", 2, nil, false},
	}
	for _, f := range files {
		must(`INSERT INTO files(id,version_id,library_id,rel_path,size,mtime,probed,probed_size,probed_mtime,container) VALUES(?,'v','l',?,1000,5,?,1000,5,?)`,
			f.name, f.name, f.probed, f.container)
		for i, codec := range f.codecs {
			kind := "audio"
			if i == 0 {
				kind = "video"
			}
			must(`INSERT INTO streams(file_id,idx,kind,codec) VALUES(?,?,?,?)`, f.name, i, kind, codec)
		}
	}
	d.Close()

	migrations = orig
	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, f := range files {
		var size int64
		var container string
		if err := d.QueryRow(`SELECT probed_size, container FROM files WHERE id=?`, f.name).Scan(&size, &container); err != nil {
			t.Fatal(err)
		}
		// "Inspect again" is a remembered size that cannot match the file's.
		if again := size != 1000; again != f.again {
			t.Errorf("%s: marked for another inspection = %v, want %v", f.name, again, f.again)
		}
		if container != f.container {
			t.Errorf("%s: the upgrade itself changed what is stored (%q), which is for the inspection to do", f.name, container)
		}
	}
}

// plain checks a message that is shown to the owner when the program cannot
// start: it says what it has to, in words anybody knows. (What stands
// between brackets is for whoever they ask.)
func plain(t *testing.T, err error, says ...string) {
	t.Helper()
	text := regexp.MustCompile(`(?s)\(.*\)`).ReplaceAllString(err.Error(), "")
	for _, s := range says {
		if !strings.Contains(text, s) {
			t.Errorf("%q does not say %q", text, s)
		}
	}
	for _, word := range []string{"database", "schema", "migration", "SQL", "WAL"} {
		if strings.Contains(text, word) {
			t.Errorf("%q speaks of %q", text, word)
		}
	}
}

// A folder that may not be written to, and a file that is no database.
func TestWhatKeepsTheProgramFromStartingIsSaidPlainly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	for code, says := range map[string]string{
		// (Each is a real answer of SQLite's to the statement beside it.)
		`PRAGMA max_page_count=1; CREATE TABLE a(x); CREATE TABLE b(x)`: "is full",
		`PRAGMA query_only=1; CREATE TABLE c(x)`:                        "may not write",
	} {
		d, err := once(path, "")
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.Exec(code)
		d.Close()
		if err == nil {
			t.Fatalf("%s went well", code)
		}
		plain(t, plainly(path, fmt.Errorf("a copy could not be made: %w", err)), says, path)
	}
}

// A disk without any room at all, as opposed to one with a little: then
// SQLite cannot even make the small file it keeps beside the database, and
// says that by another number. LM_SMALL_DISK names an empty folder on a disk
// of its own with some megabytes (as root on Linux: an ext4 image of 12 MB,
// mounted in "unshare -m").
func TestADiskWithNoRoomAtAll(t *testing.T) {
	disk := os.Getenv("LM_SMALL_DISK")
	if disk == "" {
		t.Skip("LM_SMALL_DISK is not set")
	}
	dir := filepath.Join(disk, "data")
	watched(t, dir, 42000)
	photos := filepath.Join(disk, "photos")
	f, err := os.Create(photos)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1 << 16, 1 << 12, 1} {
		for b := make([]byte, n); err == nil; {
			_, err = f.Write(b)
		}
		err = nil
	}
	f.Close()
	if _, err := Open(dir); err == nil {
		t.Error("it starts, so the disk is not full")
	} else {
		t.Log(err)
		plain(t, err, "is full", "Make some room on it", dir)
	}
	os.Truncate(photos, 0)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if place := placeIn(t, d); place != 42000 || noteIn(d) != nil {
		t.Errorf("with room again, the place is %d and the note %+v", place, noteIn(d))
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Exec(`PRAGMA user_version = 9999`)
	d.Close()
	if _, err := Open(dir); err == nil {
		t.Fatal("opened a database from the future")
	} else {
		plain(t, err, "a newer version of Local Media", "Nothing was changed")
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); err != nil {
		t.Fatal(err)
	}
}

// While a long write is in progress (a scan of a big library), pages must
// still load, and a second writer (someone's watch progress) must wait its
// turn rather than fail.
func TestReadsAndASecondWriterAreNotBlockedOut(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Exec(`INSERT INTO settings(key,value) VALUES('seen','before')`)

	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	tx.Exec(`INSERT INTO settings(key,value) VALUES('scan','in progress')`)

	read := make(chan string, 1)
	go func() {
		var v string
		d.QueryRow(`SELECT value FROM settings WHERE key='seen'`).Scan(&v)
		read <- v
	}()
	select {
	case v := <-read:
		if v != "before" {
			t.Fatalf("read %q", v)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a read waited for the writer")
	}

	wrote := make(chan error, 1)
	go func() {
		_, err := d.Exec(`INSERT INTO settings(key,value) VALUES('progress','saved')`)
		wrote <- err
	}()
	select {
	case err := <-wrote:
		t.Fatalf("the second writer did not wait: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-wrote:
		if err != nil {
			t.Fatalf("the second writer failed after waiting: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second writer never finished")
	}
}
