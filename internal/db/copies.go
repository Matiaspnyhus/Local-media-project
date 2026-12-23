package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// What has been watched is the one thing in here that cannot be found again
// by looking at the owner's folders. So it exists in more than one copy:
//
//	backups/localmedia-schema6-….db   made before the database's layout
//	                                  changes and before an update. The
//	                                  updater goes back to exactly the one
//	                                  it made, so nothing here touches them.
//	backups/daily/localmedia-….db     one a day, the newest seven. They are
//	                                  in a folder of their own so that the
//	                                  two kinds are never mixed up.
//
// When the program starts and finds the database damaged, or empty while
// there are copies, it puts the database aside under a name that says so,
// never deletes it, and carries on with the newest copy that is good. What
// can still be read in the damaged one of what was watched since is joined
// into that copy first (see rescue.go). The owner is told (see Note).

const (
	backupDir  = "backups"
	dailyDir   = "daily"
	dailyKept  = 7
	copyEvery  = 24 * time.Hour
	stampStyle = "20060102-150405"
)

// Backup writes a consistent copy of the database into dataDir/backups and
// returns its path.
func Backup(d *sql.DB, dataDir string, schema int) (string, error) {
	dir := filepath.Join(dataDir, backupDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// A copy never takes the place of another. (The program can be started
	// twice within a second, when an upgrade fails.)
	for at := time.Now().UTC(); ; at = at.Add(time.Second) {
		out := filepath.Join(dir, fmt.Sprintf("localmedia-schema%d-%s.db", schema, at.Format(stampStyle)))
		if _, err := os.Lstat(out); err == nil {
			continue
		}
		// (There may be no account in it yet, as in the database itself.)
		as := func(is condition) bool { return is == whole || is == empty && state(d) == empty }
		if err := copyTo(d, out, as); err != nil {
			return "", err
		}
		return out, nil
	}
}

// copyTo makes a copy of the database. Under its proper name there is only
// ever a complete copy that has been looked over: it is what the program
// falls back on, and somebody may put it back by hand. Until then it is
// called something else, also when the program ends in the middle of it.
func copyTo(d *sql.DB, out string, good func(condition) bool) error {
	making := filepath.Join(filepath.Dir(out), "making-a-copy.tmp")
	os.Remove(making) // left by a run that ended half-way
	err := copyInto(d, making)
	if err == nil && !good(stateOf(making)) {
		err = errors.New("the copy that was made is not good")
	}
	if err == nil {
		err = rename(making, out)
	}
	if err != nil {
		os.Remove(making) // what there is of it, when the disk is full
	}
	return err
}

// copyInto writes a copy of the database to a new file. By SQLite's own
// account it does not wait until such a copy has reached the disk, so that
// is done here. (It is a variable so that a test can let it go wrong.)
var copyInto = func(d *sql.DB, out string) error {
	if _, err := d.Exec(`VACUUM INTO ?`, filepath.ToSlash(out)); err != nil {
		return err
	}
	return settle(out)
}

// settle waits until what was written to a file has reached the disk.
func settle(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// CopyIfDue makes today's copy of the database, unless there is one less
// than a day old, and keeps the newest seven. It returns the new copy's
// path, or "" if none was due. There is nothing worth a copy before the
// first account exists.
func CopyIfDue(d *sql.DB, dataDir string, now time.Time) (string, error) {
	var users int
	if err := d.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil || users == 0 {
		return "", err
	}
	dir := filepath.Join(dataDir, backupDir, dailyDir)
	for _, c := range copiesIn(dir) {
		if age := now.Sub(c.at); age >= 0 && age < copyEvery {
			return "", nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "localmedia-"+now.UTC().Format(stampStyle)+".db")
	if err := copyTo(d, out, func(is condition) bool { return is == whole }); err != nil {
		return "", err
	}
	if all := newestFirst(copiesIn(dir), now); len(all) > dailyKept {
		for _, c := range all[dailyKept:] {
			os.Remove(c.path)
		}
	}
	return out, nil
}

type dated struct {
	path string
	at   time.Time
}

var copyName = regexp.MustCompile(`^localmedia-(?:schema\d+-)?(\d{8}-\d{6})\.db$`)

// copiesIn lists the copies in one folder. A copy's name says when it was
// made: the file's own date changes when somebody copies the folder.
func copiesIn(dir string) []dated {
	entries, _ := os.ReadDir(dir)
	var out []dated
	for _, e := range entries {
		m := copyName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		if at, err := time.Parse(stampStyle, m[1]); err == nil {
			out = append(out, dated{filepath.Join(dir, e.Name()), at})
		}
	}
	return out
}

// newestFirst sorts copies. One that claims to be from the future was made
// while the PC's clock was wrong; how old it really is cannot be known, so
// it comes last.
func newestFirst(c []dated, now time.Time) []dated {
	soon := now.Add(copyEvery)
	sort.SliceStable(c, func(i, j int) bool {
		if a, b := c[i].at.After(soon), c[j].at.After(soon); a != b {
			return b
		}
		return c[i].at.After(c[j].at)
	})
	return c
}

// NewestCopy says when the newest copy was made, whichever kind it is. It
// is the zero time if there is none.
func NewestCopy(dataDir string, now time.Time) time.Time {
	dir := filepath.Join(dataDir, backupDir)
	if all := newestFirst(append(copiesIn(dir), copiesIn(filepath.Join(dir, dailyDir))...), now); len(all) > 0 {
		return all[0].at
	}
	return time.Time{}
}

// once opens a database file for a single question or two.
func once(path, params string) (*sql.DB, error) {
	d, err := sql.Open("sqlite", address(path, params))
	if err == nil {
		d.SetMaxOpenConns(1)
	}
	return d, err
}

// isGood reports whether a copy can take the database's place: it is
// whole, this program understands it, and there is an account in it.
func isGood(path string) bool { return stateOf(path) == whole }

// stateOf looks a copy over from beginning to end.
func stateOf(path string) condition {
	d, err := once(path, "mode=ro&immutable=1") // nothing is written beside it
	if err != nil {
		return unknown
	}
	defer d.Close()
	return state(d)
}

// condition is what a look at a database file found.
type condition int

const (
	unknown condition = iota // the look itself failed: the file is in use, or not ours to read
	whole
	empty   // there is nothing in it: no file, no tables, or no account yet
	damaged // SQLite cannot make sense of it
	newer   // whole, but made by a later version of the program
)

// examine takes a quick look at the database before it is used. (Half a
// second for a library of 50,000 files.) The look changes nothing.
func examine(path string) condition {
	st, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && st.Size() == 0 {
		return empty
	}
	if err != nil {
		return unknown
	}
	d, err := once(path, "mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return unknown
	}
	defer d.Close()
	return state(d)
}

func state(d *sql.DB) condition {
	fails := func(err error) condition {
		if Cause(err) == Damaged {
			return damaged
		}
		return unknown
	}
	var said string
	if err := d.QueryRow(`PRAGMA quick_check(1)`).Scan(&said); err != nil {
		return fails(err)
	}
	if said != "ok" {
		return damaged
	}
	var schema, tables, users int
	if err := d.QueryRow(`PRAGMA user_version`).Scan(&schema); err != nil {
		return fails(err)
	}
	if schema > SchemaVersion() {
		return newer
	}
	if err := d.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='users'`).Scan(&tables); err != nil {
		return fails(err)
	}
	if tables == 0 {
		return empty
	}
	if err := d.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil {
		return fails(err)
	}
	if users == 0 {
		return empty
	}
	return whole
}

// Note is what happened to the database at a start of the program, kept in
// it for the owner to be told (see NoteKey).
type Note struct {
	Why    string `json:"why"`    // "damaged", or "empty" (or gone altogether)
	CopyOf int64  `json:"copyOf"` // when the copy now in use was made, in Unix seconds; 0 if there was none
	At     int64  `json:"at"`     // when this happened
	Aside  string `json:"aside"`  // the name the old file has now, in the data folder; "" if there was none
	Since  string `json:"since"`  // how much was still read of what was watched after the copy was made: see ReadAll
}

// NoteKey is the setting that holds the latest Note, as JSON.
const NoteKey = "database_note"

// mend looks at the database before it is opened and, where it cannot be
// used, puts the newest good copy in its place. It returns nil when there
// was nothing to do.
//
// The copy is made ready under another name: brought up to date, joined
// with what the damaged file still gives, the note in it. Only then is the
// damaged file put aside and the finished one given its name. If the
// program ends before that, the next start begins anew; if it ends between
// the two, the next start finds the finished file and goes on from there.
func mend(dataDir, path string, now time.Time) (*Note, error) {
	found := examine(path)
	if found != empty && found != damaged {
		return nil, nil
	}
	finished := path + ".restored"
	all := append(copiesIn(filepath.Join(dataDir, backupDir)), copiesIn(filepath.Join(dataDir, backupDir, dailyDir))...)
	left := noteOf(finished)
	if left != nil {
		all = append(all, dated{finished, time.Unix(left.At, 0)})
	} else if found == empty {
		if err := fetchStrayed(path); err != nil {
			return nil, err
		}
		if examine(path) == whole {
			return nil, nil
		}
	}
	var copied *dated
	for _, c := range newestFirst(all, now) {
		if isGood(c.path) {
			copied = &c
			break
		}
	}
	if copied == nil {
		if found == damaged {
			return withoutCopy(path, finished, now)
		}
		return nil, nil // a new start, as on the first day
	}
	if copied.path == finished {
		return nil, left.takePlace(finished, path)
	}
	note := &Note{Why: "damaged", CopyOf: copied.at.Unix(), At: now.Unix()}
	if found == empty {
		note.Why = "empty"
	}
	if _, err := os.Lstat(path); err == nil {
		note.Aside = note.aside()
	}
	if err := note.makeReady(copied.path, path, finished, now); err != nil {
		return nil, fmt.Errorf("%s cannot be used, and the copy of it from %s could not be put in its place: %w", theFile, copied.at.Local().Format("2 January 2006 at 15:04"), err)
	}
	return note, note.takePlace(finished, path)
}

// withoutCopy is for a damaged database of which there is no copy. What can
// still be read of it is better than nothing, and the owner hears of it.
//
// It stays in use if it can. But if this version has to change it first, it
// cannot: a damaged database can be read in part, not changed. (It is the
// first start after an update then, and the version before did not mind, or
// nobody had missed anything.) So a new one takes its place, with the
// accounts, the folders and what was watched from the old one. The next
// look at the folders brings the films back.
func withoutCopy(path, finished string, now time.Time) (*Note, error) {
	note := &Note{Why: "damaged", At: now.Unix()}
	if one(path, `PRAGMA user_version`) >= int64(SchemaVersion()) {
		return note, nil
	}
	note.Aside = note.aside()
	if note.makeReady("", path, finished, now) == nil && one(finished, `SELECT count(*) FROM users WHERE role='owner'`) > 0 {
		return note, note.takePlace(finished, path)
	}
	os.Remove(finished) // nothing came of it, and Open says what is the matter
	note.Aside, note.Since = "", ""
	return note, nil
}

// one asks a database file for a single number. It is -1 if there is no
// answer.
func one(path, query string) int64 {
	d, err := once(path, "mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return -1
	}
	defer d.Close()
	var n int64
	if err := d.QueryRow(query).Scan(&n); err != nil {
		return -1
	}
	return n
}

// makeReady turns a copy into the file that is to be the database. Without
// one (from is "") it begins with nothing.
func (n *Note) makeReady(from, path, finished string, now time.Time) error {
	making := path + ".restoring"
	for _, end := range []string{"", "-wal", "-shm", "-journal"} {
		os.Remove(making + end) // left by a start that ended half-way
	}
	if from != "" {
		if err := copyFile(from, making); err != nil {
			return err
		}
	}
	// (What SQLite needs to take a change back is kept in memory: this file
	// is of no use anyway if the program ends now.)
	d, err := once(making, "_txlock=immediate&_pragma=journal_mode(MEMORY)&_pragma=synchronous(OFF)&_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	defer d.Close()
	if err := migrate(d, ""); err != nil {
		return err
	}
	if n.Why == "damaged" {
		n.Since = rescue(d, path, now)
	}
	if err := n.keep(d); err != nil {
		return err
	}
	if err := d.Close(); err != nil {
		return err
	}
	if err := settle(making); err != nil {
		return err
	}
	return rename(making, finished)
}

// noteOf reads the note in a file that an earlier start had made ready. It
// is nil if there is no such file.
func noteOf(finished string) *Note {
	if _, err := os.Lstat(finished); err != nil {
		return nil
	}
	d, err := once(finished, "mode=ro&immutable=1")
	if err != nil {
		return nil
	}
	defer d.Close()
	var b []byte
	n := &Note{}
	if d.QueryRow(`SELECT value FROM settings WHERE key=?`, NoteKey).Scan(&b) != nil || json.Unmarshal(b, n) != nil {
		return nil
	}
	return n
}

// takePlace gives the finished file the name of the database, once that has
// been put aside.
func (n *Note) takePlace(finished, path string) error {
	if err := putAside(path, n.aside()); err != nil {
		return fmt.Errorf("%s cannot be used, and it could not be given another name to make room for the copy of it: %w", theFile, err)
	}
	return rename(finished, path)
}

// aside is the name that the old database gets. It says what is the matter
// with it.
func (n *Note) aside() string {
	return "localmedia-" + n.Why + "-" + time.Unix(n.At, 0).UTC().Format(stampStyle) + ".db"
}

// putAside gives the database another name, and the two files SQLite keeps
// beside it names to match: the newest entries may be in those. They must
// not stay in any case, or SQLite would work them into the copy that takes
// the database's place.
func putAside(path, name string) error {
	to := filepath.Join(filepath.Dir(path), name)
	if _, err := os.Lstat(path); err == nil {
		if _, err := os.Lstat(to); err == nil {
			// The damaged one is there already, and what is here now came
			// after it. Nothing ever takes the place of a file put aside.
			to = strings.TrimSuffix(to, ".db") + "-" + time.Now().UTC().Format(stampStyle) + ".db"
		}
	}
	for _, end := range []string{"", "-wal", "-shm"} {
		if err := rename(path+end, to+end); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// rename is os.Rename with some patience: Windows refuses while another
// program has the file open, and a virus scanner, or a program that reads
// the library, has it open for a moment at a time.
func rename(from, to string) error {
	for try := 0; ; try++ {
		err := os.Rename(from, to)
		if err == nil || errors.Is(err, os.ErrNotExist) || try == 20 {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(dst, src); err == nil {
		err = dst.Sync()
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	return err
}

// keep stores the note in the database it is about.
func (n *Note) keep(d *sql.DB) error {
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	_, err = d.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, NoteKey, b)
	return err
}

// address names a file to SQLite. That is done with an address of the kind
// web pages have, in which three characters mean something else: they are
// spelled out. (Otherwise a folder called "C# work" sent the database to a
// file called "C", and "50%25 off" could not be opened at all.)
func address(path, params string) string {
	p := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(path))
	if strings.HasPrefix(p, "//") {
		p = "//" + p // a Windows network path: what follows the first two is not a name to look up
	}
	return "file:" + p + "?" + params
}

// fetchStrayed brings home the database of a data folder with a # in its
// path (or a ?, where a name can have one): the versions up to v0.3.1 kept
// it in a file named by what stands before that sign (see address). The
// file is copied, and stays where it is.
func fetchStrayed(path string) error {
	p := filepath.ToSlash(path)
	cut := strings.IndexAny(p, "#?")
	if cut < 0 {
		return nil
	}
	from := filepath.FromSlash(p[:cut])
	if st, err := os.Stat(from); err != nil || !st.Mode().IsRegular() || examine(from) != whole {
		return nil
	}
	d, err := once(from, "mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer d.Close()
	ready := path + ".restoring"
	os.Remove(ready) // left by a start that ended half-way
	if err := copyInto(d, ready); err != nil {
		return fmt.Errorf("%s is at %s, where an earlier version put it, and could not be copied from there: %w", theFile, from, err)
	}
	return (&Note{Why: "empty", At: time.Now().Unix()}).takePlace(ready, path)
}

// What can go wrong when the database is read or written, as far as it
// makes a difference to anybody.
const (
	Full     = "full"     // there is no room left on the disk
	Damaged  = "damaged"  // the file is not what it should be
	ReadOnly = "readonly" // the file or its folder may not be written to
	Busy     = "busy"     // somebody else held it for too long
	Failing  = "failing"  // the disk reports an error
	Other    = "other"
)

// Cause sorts an error from the database into one of those.
func Cause(err error) string {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return Other
	}
	return causeOf(e.Code())
}

func causeOf(code int) string {
	// The lowest byte is the kind of error, the rest is detail. The
	// numbers are SQLite's result codes, which never change.
	if code == 4874 {
		// SQLite counts this among the errors of the disk. But what failed is
		// making room for the small file that it keeps beside the database,
		// and that happens when the disk has no room at all.
		return Full
	}
	switch code & 0xff {
	case 13:
		return Full
	case 11, 26:
		return Damaged
	case 8, 14:
		return ReadOnly
	case 5, 6:
		return Busy
	case 10:
		return Failing
	}
	return Other
}
