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
	"strings"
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

// Why a folder is away.
const (
	Gone       = "gone"       // there is no such folder: its drive is not connected, or it has another name now
	Unreadable = "unreadable" // it is there and cannot be read
	Emptied    = "empty"      // it is there, and nothing is in it any more
	Silent     = "silent"     // its drive does not answer
)

// Reason says in plain words why the folder cannot be reached.
func (f Folder) Reason() string {
	switch f.AwayWhy {
	case Gone:
		return "The folder is not there. If it is on a drive that can be unplugged, that drive is probably not connected. It may also have been given another name."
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
	var known []*entry
	if f.serial != "" {
		if known, err = entriesWhere(d, `f.library_id=? AND f.missing=0`, id); err != nil {
			return true, err
		}
	}
	why, err := f.locate(ctx, d, known)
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

// Add makes a folder part of the library and returns its ID.
func Add(d *sql.DB, folder string) (string, error) {
	p, err := openFolder(folder)
	if err != nil {
		return "", err
	}
	if err := apart(d, p, ""); err != nil {
		return "", err
	}
	id := ids.New()
	if _, err := d.Exec(`INSERT INTO libraries(id,name,path,created_at) VALUES(?,?,?,?)`, id, nameOf(p), p, time.Now().Unix()); err != nil {
		return "", errors.New("that folder is already in the library")
	}
	return id, nil
}

// openFolder returns the full path of a folder that somebody chose, once it
// is sure that it can be read. If it is a link, that of the folder it leads
// to: a link may later lead elsewhere without anybody noticing.
func openFolder(folder string) (string, error) {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	return patiently(context.Background(), abs, drivePatience, func(context.Context, func()) (string, error) {
		p := abs
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			p = real
		} // (On Windows this fails on a few kinds of drives that work.)
		st, err := os.Stat(p)
		if err != nil {
			return "", errors.New("that folder cannot be opened")
		}
		if !st.IsDir() {
			return "", errors.New("that is a file, not a folder")
		}
		if _, err := readFolder(p); err != nil {
			return "", errors.New("that folder cannot be opened")
		}
		return p, nil
	})
}

// nameOf is what a library folder is called in the lists.
func nameOf(p string) string {
	if filepath.Dir(p) != p {
		return filepath.Base(p)
	}
	if v := filepath.VolumeName(p); v != "" {
		return "Drive " + v // a whole drive: "D:\"
	}
	return "This computer"
}

// apart makes sure that a folder is neither in another library folder nor
// around one (every film in both would be in the library twice), and not
// the program's own.
func apart(q queryer, p, except string) error {
	if own := ownFolder(q); own != "" && within(p, own) {
		return errors.New("that is the folder Local Media keeps its own things in")
	}
	folders, err := Folders(q)
	if err != nil {
		return err
	}
	for _, f := range folders {
		if f.ID == except {
			continue
		}
		switch in, around := within(p, f.Path), within(f.Path, p); {
		case in && around:
			return errors.New("that folder is already in the library")
		case in:
			return fmt.Errorf("that folder is inside “%s”, which is in the library already, with everything in it", f.Name)
		case around:
			return fmt.Errorf("“%s”, which is in the library already, is inside that folder. Every film in it would be there twice. Take “%s” out of the library first, or choose another folder", f.Name, f.Name)
		}
	}
	return nil
}

// within reports whether the folder at p is the one at q, or somewhere in
// it. It asks the drives, as there can be more than one path to a folder;
// for one that is not there now, what the paths say has to do.
func within(p, q string) bool {
	if at, err := os.Stat(q); err == nil {
		for dir := p; ; dir = filepath.Dir(dir) {
			if st, err := os.Stat(dir); err == nil && os.SameFile(st, at) {
				return true
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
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
	var c Comparison
	folders, err := folderRows(d)
	if err != nil {
		return c, err
	}
	f := folders[id]
	if f == nil {
		return c, sql.ErrNoRows
	}
	p, err := openFolder(folder)
	if err != nil {
		return c, err
	}
	if err := apart(d, p, id); err != nil {
		return c, err
	}
	known, err := entriesWhere(d, `f.library_id=? AND f.missing=0`, id)
	if err != nil {
		return c, err
	}
	own := ownFolder(d)
	there, err := patiently(ctx, p, drivePatience, func(ctx context.Context, beat func()) (*found, error) { return walk(ctx, beat, p, own) })
	if err != nil {
		return c, errors.New("that folder cannot be read")
	}
	// The same file: under the same path, or at least with the same name.
	// (The folder above the old one may have been chosen, or the one below.)
	type face struct {
		name string
		size int64
	}
	faces := map[face]bool{}
	for rel, at := range there.files {
		faces[face{path.Base(rel), at.size}] = true
	}
	c.Known = len(known)
	for _, e := range known {
		if faces[face{path.Base(e.rel), e.at.size}] {
			c.Found++
		}
	}
	switch {
	case c.Known > 0 && c.Found == 0:
		return c, ErrNotTheSame
	case c.Found*2 < c.Known && !anyway:
		return c, ErrFewFound
	}
	name := f.Name
	if name == nameOf(f.Path) {
		name = nameOf(p)
	}
	if _, err := d.Exec(`UPDATE libraries SET path=?, name=?, drive_serial='' WHERE id=?`, p, name, id); err != nil {
		return c, err
	}
	return c, nil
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
