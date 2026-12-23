package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// Folder is a folder of the owner's whose films are in the library.
type Folder struct {
	ID, Name, Path string
	// AwaySince is when the folder was first found to be out of reach (Unix
	// seconds), and 0 while it can be read. AwayWhy says why.
	AwaySince int64
	AwayWhy   string

	serial, serialNow string // of the drive it is on, as stored and as found (see drives.go)
}

// Refusal is an answer to the owner, in words for them: what they asked for
// cannot be done, and nothing is the matter with the program. Any other
// error is one they can do nothing with.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Why a folder is away.
const (
	Gone       = "gone"          // there is no such folder: its drive is not connected, or it has another name now
	Another    = "another drive" // Windows: another drive has the letter of its drive now, and holds less than half of the films
	Unreadable = "unreadable"    // it is there and cannot be read
	Emptied    = "empty"         // it is there, and nothing is in it any more
	Silent     = "silent"        // its drive does not answer
)

// Reason says in plain words why the folder cannot be reached.
func (f Folder) Reason() string {
	switch f.AwayWhy {
	case Gone:
		return "The folder is not there. If it is on a drive that can be unplugged, that drive is probably not connected. It may also have been given another name."
	case Another:
		return "Another drive has the letter of this folder's drive now, and most of the films are not on it. When the drive with the films is connected, Local Media finds it by itself, whatever its letter is then. If this is its new drive, or if the folder has been given another name, say where it is now."
	case Emptied:
		return "There is nothing in the folder any more. That is how it looks when the drive with the films is not connected. If you have emptied it yourself, take it out of the library."
	case Silent:
		return "The drive does not answer."
	case Unreadable:
		return "The folder is there, but it cannot be read. The drive may have a fault, or this program may not be allowed to open the folder."
	}
	return ""
}

func whyAway(err error) string {
	var number syscall.Errno
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrSilent):
		return Silent
	case errors.Is(err, fs.ErrNotExist):
		return Gone
	case runtime.GOOS == "windows" && errors.As(err, &number) && notConnected[number]:
		return Gone
	}
	return Unreadable
}

// notConnected are the numbers with which Windows says that there is no
// drive, other than "not found" (from its list of system error codes; they
// could not be provoked where this was written): no card in the reader, no
// such device any more, the other computer or its shared folder not found.
var notConnected = map[syscall.Errno]bool{21: true, 55: true, 64: true, 67: true, 433: true, 1167: true, 1231: true}

func folderRows(q queryer) (map[string]*Folder, error) {
	list, err := Folders(q)
	if err != nil {
		return nil, err
	}
	out := map[string]*Folder{}
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, nil
}

// Folders lists the library folders by name.
func Folders(q queryer) ([]Folder, error) {
	rows, err := q.Query(`SELECT id, name, path, away_since, away_why, drive_serial FROM libraries ORDER BY name COLLATE NOCASE, path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Folder
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name, &f.Path, &f.AwaySince, &f.AwayWhy, &f.serial); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// setAway notes that a folder cannot be reached. Its films stay in the
// lists, as not reachable now.
func (f *Folder) setAway(d *sql.DB, why string) error {
	if f.AwaySince != 0 && f.AwayWhy == why {
		return nil
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if f.AwaySince == 0 {
		f.AwaySince = time.Now().Unix()
		if _, err := tx.Exec(`UPDATE files SET away=1 WHERE library_id=? AND missing=0 AND away=0`, f.ID); err != nil {
			return err
		}
		if err := settleFolder(tx, f.ID); err != nil {
			return err
		}
	}
	f.AwayWhy = why
	if _, err := tx.Exec(`UPDATE libraries SET away_since=?, away_why=? WHERE id=?`, f.AwaySince, f.AwayWhy, f.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// settleFolder brings items.presence up to date for everything that has a
// file in a library folder.
func settleFolder(tx *sql.Tx, id string) error {
	if _, err := tx.Exec(`UPDATE items SET presence=`+presence+` WHERE id IN (SELECT v.item_id FROM files f JOIN versions v ON v.id=f.version_id WHERE f.library_id=?)
		AND presence<>`+presence, id); err != nil {
		return err
	}
	return settlePresence(tx, nil)
}

// StillAway finds out, as cheaply as it can be done, whether a folder that
// was away still is. (Whether everything is well with it, only a look can
// tell.)
func StillAway(ctx context.Context, d *sql.DB, id string) (bool, error) {
	folders, err := folderRows(d)
	if err != nil {
		return true, err
	}
	f := folders[id]
	if f == nil {
		return true, sql.ErrNoRows
	}
	// (This is asked every few seconds for as long as a drive is unplugged,
	// so the files of the folder are read from the database only when there
	// is a drive to look for them on.)
	why, err := f.locate(ctx, d, folders, false, func() ([]*entry, error) {
		return entriesWhere(d, `f.library_id=? AND f.missing=0`, id)
	})
	if err != nil {
		return true, err
	}
	if why == "" {
		root := f.Path
		something, err := patiently(ctx, root, 10*time.Second, func(ctx context.Context, beat func()) (bool, error) {
			entries, err := readFolder(root)
			return holdsAnything(entries), err
		})
		if why = whyAway(err); why == "" && !something {
			why = Emptied
		}
	}
	if why != "" && ctx.Err() == nil {
		return true, f.setAway(d, why)
	}
	return why != "", ctx.Err()
}

// Changing runs the last part of a change of the library folders while
// nothing else is done with them. That part only writes to the database.
// Everything that is asked of a drive is asked before it: a drive may take
// long to answer or never do, and whoever holds the library folders keeps
// everybody else from them. Its error is that of do, or why do was not run.
type Changing func(do func() error) error

func atOnce(do func() error) error { return do() }

// errAskAgain says that the library folders are no longer those that the
// drives were asked about.
var errAskAgain = errors.New("the library folders have been changed meanwhile")

// Add makes a folder part of the library and returns its ID.
func Add(d *sql.DB, folder string) (string, error) {
	return AddWith(context.Background(), d, folder, atOnce)
}

// AddWith is Add for a program that does something else at the same time.
func AddWith(ctx context.Context, d *sql.DB, folder string, change Changing) (string, error) {
	id := ids.New()
	err := asking(func() error {
		p, err := openFolder(ctx, folder)
		if err != nil {
			return err
		}
		among, err := apart(ctx, d, p, "")
		if err != nil {
			return err
		}
		return change(func() error {
			if err := unchanged(d, among); err != nil {
				return err
			}
			_, err := d.Exec(`INSERT INTO libraries(id,name,path,created_at) VALUES(?,?,?,?)`, id, nameOf(p), p, time.Now().Unix())
			return onlyOnce(err)
		})
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// asking repeats a change of the library folders, from its questions to the
// drives on, for as long as somebody else has changed the folders between
// the questions and the change itself.
func asking(change func() error) error {
	for range 5 {
		if err := change(); err != errAskAgain {
			return err
		}
	}
	return Refusal("the library folders are being changed by somebody else at this moment. Try again")
}

// places says which library folders there are, and where.
func places(folders []Folder) string {
	var out strings.Builder
	for _, f := range folders {
		out.WriteString(f.ID + "\x00" + f.Path + "\x00")
	}
	return out.String()
}

func unchanged(q queryer, among string) error {
	folders, err := Folders(q)
	if err == nil && places(folders) != among {
		err = errAskAgain
	}
	return err
}

// onlyOnce puts words to the one error of the database that the owner can do
// something about: no two library folders have the same path. (Any other,
// such as a full disk, is not the fault of the folder.)
func onlyOnce(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: libraries.path") {
		return Refusal("that folder is already in the library")
	}
	return err
}

// openFolder returns the full path of a folder that somebody chose, once it
// is sure that it can be read. If it is a link, that of the folder it leads
// to: a link may later lead elsewhere without anybody noticing.
func openFolder(ctx context.Context, folder string) (string, error) {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	p, err := patiently(ctx, abs, drivePatience, func(context.Context, func()) (string, error) {
		p := abs
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			p = real
		} // (On Windows this fails on a few kinds of drives that work.)
		st, err := os.Stat(p)
		if err != nil {
			return "", Refusal("that folder cannot be opened")
		}
		if !st.IsDir() {
			return "", Refusal("that is a file, not a folder")
		}
		if _, err := readFolder(p); err != nil {
			return "", Refusal("that folder cannot be opened")
		}
		return p, nil
	})
	if err == ErrSilent {
		err = Refusal("the drive that folder is on does not answer")
	}
	return p, err
}

// nameAt is what a library folder is called once it is at p: a name that says
// where it was does not stay.
func (f *Folder) nameAt(p string) string {
	if f.Name == nameOf(f.Path) {
		return nameOf(p)
	}
	return f.Name
}

// nameOf is what a library folder is called in the lists. (A variable, so that
// a test can have whole drives.)
var nameOf = func(p string) string {
	if filepath.Dir(p) != p {
		return filepath.Base(p)
	}
	if v := filepath.VolumeName(p); v != "" {
		return "Drive " + v // a whole drive: "D:\"
	}
	return "This computer"
}

// apartPatience is how long another library folder's drive may take to say
// whether that folder is the chosen one, or in it, or around it. (A hard disk
// that was asleep needs about ten seconds.)
var apartPatience = 15 * time.Second

// apart makes sure that a folder is neither in another library folder nor
// around one (every film in both would be in the library twice), and not
// the program's own. It returns among which library folders it is so (see
// places).
func apart(ctx context.Context, q queryer, p, except string) (among string, err error) {
	// (What its own drive says is asked first, and on its own: should that
	// drive fall silent, it must not count as the others' silence.)
	mine, err := patiently(ctx, p, apartPatience, func(context.Context, func()) ([]os.FileInfo, error) {
		if err := touch(p); err != nil {
			return nil, err
		}
		return upwards(p), nil
	})
	if err == ErrSilent {
		return "", Refusal("the drive that folder is on does not answer")
	}
	if own := ownFolder(q); own != "" {
		if in, _ := lies(ctx, p, mine, own, apartPatience); in {
			return "", Refusal("that is the folder Local Media keeps its own things in")
		}
	}
	folders, err := Folders(q)
	if err != nil {
		return "", err
	}
	// All are asked at once: the owner is waiting, and more than one of the
	// drives may not answer.
	type way struct{ in, around bool }
	ways := make([]way, len(folders))
	var all sync.WaitGroup
	for i, f := range folders {
		if f.ID == except {
			continue
		}
		patience := apartPatience
		if f.AwaySince != 0 {
			patience /= 5 // it has had its time already
		}
		all.Add(1)
		go func() {
			defer all.Done()
			ways[i].in, ways[i].around = lies(ctx, p, mine, f.Path, patience)
		}()
	}
	all.Wait()
	for i, f := range folders {
		switch w := ways[i]; {
		case w.in && w.around:
			return "", Refusal("that folder is already in the library")
		case w.in:
			return "", Refusal(fmt.Sprintf("that folder is inside “%s”, which is in the library already, with everything in it", f.Name))
		case w.around:
			return "", Refusal(fmt.Sprintf("“%s”, which is in the library already, is inside that folder. Every film in it would be there twice. Take “%s” out of the library first, or choose another folder", f.Name, f.Name))
		}
	}
	return places(folders), ctx.Err()
}

// lies reports how the folder at p lies to the one at q: in it, around it,
// or both, and then they are the same. The drives are asked, as there can be
// more than one path to a folder. For one that is not there now, or does not
// answer in time, what the paths say has to do.
func lies(ctx context.Context, p string, mine []os.FileInfo, q string, patience time.Duration) (in, around bool) {
	type way struct{ in, around bool }
	w, _ := patiently(ctx, q, patience, func(context.Context, func()) (w way, _ error) {
		if len(mine) == 0 || touch(q) != nil {
			return w, nil
		}
		theirs := upwards(q)
		if len(theirs) == 0 {
			return w, nil
		}
		same := func(st os.FileInfo) func(os.FileInfo) bool {
			return func(o os.FileInfo) bool { return os.SameFile(st, o) }
		}
		return way{slices.ContainsFunc(mine, same(theirs[0])), slices.ContainsFunc(theirs, same(mine[0]))}, nil
	})
	return w.in || below(p, q), w.around || below(q, p)
}

// upwards describes the folder at p and all that it is in, or nothing if it is
// not there. It must be called through patiently. (On Windows os.SameFile asks
// the drive the first time, so that is done here as well.)
func upwards(p string) (out []os.FileInfo) {
	for dir := p; ; dir = filepath.Dir(dir) {
		if st, err := os.Stat(dir); err == nil {
			os.SameFile(st, st)
			out = append(out, st)
		} else if dir == p {
			return nil
		}
		if filepath.Dir(dir) == dir {
			return out
		}
	}
}

// below is the same going by the paths alone.
func below(p, q string) bool {
	p, q = filepath.Clean(p), filepath.Clean(q)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p, q = strings.ToLower(p), strings.ToLower(q)
	}
	rel, err := filepath.Rel(q, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Comparison is how much of a library folder was found in another place.
type Comparison struct {
	Known int `json:"known"` // the films and episodes in the library folder
	Found int `json:"found"` // how many of them are in the other place too
}

var (
	// ErrNotTheSame says that none of the films are in the new place.
	ErrNotTheSame = errors.New("none of the films of this folder are in the place you chose, so nothing was changed")
	// ErrFewFound says that most of them are not.
	ErrFewFound = errors.New("most of the films of this folder are not in the place you chose")
)

// MoveTo is the owner saying that a library folder is now in another place.
// Nothing is changed before the same films have been found there: most of
// them, or, if the owner insists (anyway), at least one.
func MoveTo(ctx context.Context, d *sql.DB, id, folder string, anyway bool) (Comparison, error) {
	return MoveToWith(ctx, d, id, folder, anyway, atOnce)
}

// MoveToWith is MoveTo for a program that does something else at the same
// time.
func MoveToWith(ctx context.Context, d *sql.DB, id, folder string, anyway bool, change Changing) (c Comparison, err error) {
	err = asking(func() error {
		folders, err := folderRows(d)
		if err != nil {
			return err
		}
		f := folders[id]
		if f == nil {
			return sql.ErrNoRows
		}
		p, err := openFolder(ctx, folder)
		if err != nil {
			return err
		}
		among, err := apart(ctx, d, p, id)
		if err != nil {
			return err
		}
		known, err := entriesWhere(d, `f.library_id=? AND f.missing=0`, id)
		if err != nil {
			return err
		}
		own := ownFolder(d)
		there, err := patiently(ctx, p, drivePatience, func(ctx context.Context, beat func()) (*found, error) { return walk(ctx, beat, p, own) })
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return Refusal("that folder cannot be read")
		}
		c = there.compare(known)
		switch {
		case c.Known > 0 && c.Found == 0:
			return ErrNotTheSame
		case c.Found*2 < c.Known && !anyway:
			return ErrFewFound
		}
		name := f.nameAt(p)
		return change(func() error {
			if err := unchanged(d, among); err != nil {
				return err
			}
			_, err := d.Exec(`UPDATE libraries SET path=?, name=?, drive_serial='' WHERE id=?`, p, name, id)
			return onlyOnce(err)
		})
	})
	return c, err
}

// compare counts how many of the files that are known are among those that
// were found, wherever in the folder: under the same path, or at least with
// the same name. (The folder above the old one may have been chosen, or the
// one below.)
func (there *found) compare(known []*entry) (c Comparison) {
	type face struct {
		name string
		size int64
	}
	faces := map[face]bool{}
	for rel, at := range there.files {
		faces[face{path.Base(rel), at.size}] = true
	}
	for _, e := range known {
		if e.missing {
			continue
		}
		c.Known++
		if faces[face{path.Base(e.rel), e.at.size}] {
			c.Found++
		}
	}
	return c
}

// Remove takes a folder out of the library. Nothing on the disk is touched.
// What everybody has watched of its films is kept, for the case that the
// folder, or one of its films, comes back.
func Remove(d *sql.DB, id string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	folders, err := folderRows(tx)
	if err != nil {
		return err
	}
	folder := folders[id]
	if folder == nil {
		return sql.ErrNoRows
	}
	if err := keepMarks(tx, folder.Path, nil, `f.library_id=?`, id); err != nil {
		return err
	}
	f := newForest(tx)

	// The same film may be in another folder as well, as an item of its
	// own: what was watched counts for that one now.
	pairs, err := idPairs(tx, `SELECT DISTINCT va.item_id, vb.item_id FROM files a JOIN versions va ON va.id=a.version_id
		JOIN files b ON b.fingerprint=a.fingerprint AND b.size=a.size AND b.library_id<>a.library_id AND b.missing=0 JOIN versions vb ON vb.id=b.version_id
		WHERE a.library_id=? AND a.fingerprint<>'' AND va.item_id<>vb.item_id AND EXISTS (SELECT 1 FROM progress p WHERE p.item_id=va.item_id)`, id)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if err := f.carry(p[0], p[1]); err != nil {
			return err
		}
	}
	// Or as another copy of the same item. That item stays, and moves to
	// the folder that still has it.
	staying, err := entriesWhere(tx, `f.library_id<>? AND v.item_id IN (SELECT id FROM items WHERE library_id=?) ORDER BY f.missing, f.rel_path`, id, id)
	if err != nil {
		return err
	}
	rehomed := map[string]bool{}
	for _, e := range staying {
		if rehomed[e.item] {
			continue
		}
		rehomed[e.item] = true
		t, err := f.in(e.lib)
		if err != nil {
			return err
		}
		if err := t.become(e.item, e.name()); err != nil {
			return err
		}
	}
	touched, err := idPairs(tx, `SELECT DISTINCT v.item_id, '' FROM files f JOIN versions v ON v.id=f.version_id WHERE f.library_id=?`, id)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM versions WHERE id IN (SELECT version_id FROM files WHERE library_id=?)`,
		`DELETE FROM item_fts WHERE item_id IN (SELECT id FROM items WHERE library_id=?)`,
		`DELETE FROM items WHERE library_id=?`,
		`DELETE FROM libraries WHERE id=?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	var left []string
	for _, p := range touched {
		// (A film may have been at home in another folder, and all that
		// was still known of it a missing file in this one.)
		if err := f.drop(p[0], known{}); err != nil {
			return err
		}
		left = append(left, p[0])
	}
	if err := settlePresence(tx, left); err != nil {
		return err
	}
	if err := f.prune(); err != nil {
		return err
	}
	if err := f.search.store(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func idPairs(q queryer, query string, args ...any) ([][2]string, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var p [2]string
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// kept is what a viewer had watched of a file that has left the library.
type kept struct {
	id          int64
	user        string
	folder, rel string
	size        int64
	print       string
	mark        Mark
}

func keptMarks(q queryer, where string, args ...any) ([]kept, error) {
	rows, err := q.Query(`SELECT id, user_id, folder, rel_path, size, fingerprint, position_ms, duration_ms, played, updated_at FROM kept_marks`+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []kept
	for rows.Next() {
		var k kept
		if err := rows.Scan(&k.id, &k.user, &k.folder, &k.rel, &k.size, &k.print, &k.mark.Place, &k.mark.Length, &k.mark.Watched, &k.mark.At); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// keepMarks puts aside what has been watched of the given files, which are
// about to leave the library. rel is where the file was, if that is not
// where the database has it at the moment.
func keepMarks(tx *sql.Tx, folder string, rel any, which string, args ...any) error {
	_, err := tx.Exec(`INSERT INTO kept_marks(user_id,folder,rel_path,size,fingerprint,position_ms,duration_ms,played,updated_at,kept_at)
		SELECT p.user_id, ?, COALESCE(?, f.rel_path), f.size, f.fingerprint, p.position_ms, p.duration_ms, p.played, p.updated_at, ?
		FROM files f JOIN versions v ON v.id=f.version_id JOIN progress p ON p.item_id=v.item_id WHERE `+which,
		append([]any{folder, rel, time.Now().Unix()}, args...)...)
	return err
}
