package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Windows gives every drive a letter when it is plugged in, and a USB drive
// does not always get the one it had: a library on E: is on F: the next
// evening, because something else was plugged in first. What stays the same
// is the drive's serial number, which it was given when it was formatted.

// drive is a drive that is connected, as Windows knows it.
type drive struct {
	root   string // `E:\`
	serial string
}

// Tests put pretend drives in the place of these two.
var (
	// drives lists the drives that are connected (drives_windows.go).
	// Elsewhere drives have no letters, and there are none on the list.
	drives = connectedDrives
	// driveOf returns the drive that a path begins with, "" if it does not
	// begin with one: a folder on another computer, or not Windows.
	driveOf = func(p string) string {
		if v := filepath.VolumeName(p); len(v) == 2 && v[1] == ':' {
			return v + `\`
		}
		return ""
	}
)

// compared remembers, by library folder, the serial number of the drive that
// has its drive's letter now and was gone through in vain for its films. To
// go through a whole folder takes a while, and whether a drive is back is
// asked every few seconds.
var (
	comparedMu sync.Mutex
	compared   = map[string]string{}
)

// locate makes sure that the drive under the folder's letter is the one the
// folder was on, and otherwise looks for that drive under other letters.
// folders are all library folders, and known returns the files of this one.
// If the folder is found elsewhere, that is its path from now on. It returns
// why the folder is away, if it is already known here. Unless it is to be
// thorough, it does not do again what takes long and was in vain.
func (f *Folder) locate(ctx context.Context, d *sql.DB, folders map[string]*Folder, thorough bool, known func() ([]*entry, error)) (why string, err error) {
	root := driveOf(f.Path)
	if root == "" {
		return "", nil
	}
	list, err := patiently(ctx, "the list of drives", 10*time.Second, func(context.Context, func()) ([]drive, error) { return drives() })
	if err != nil {
		return "", ctx.Err() // it goes by its letter then, as before
	}
	now := ""        // which drive has the letter
	var own []string // where the folder would be on its own drive, if that has another
	for _, v := range list {
		if strings.EqualFold(v.root, root) {
			now = v.serial
		} else if f.serial != "" && v.serial == f.serial {
			own = append(own, filepath.Join(v.root, f.Path[len(root):]))
		}
	}
	switch {
	case now != "" && (f.serial == "" || now == f.serial):
		f.serialNow = now
		return "", nil
	case f.serial == "":
		return "", nil
	case now == "" && len(own) == 0:
		return Gone, nil
	}
	files, err := known()
	if err != nil {
		return "", err
	}
	// Another drive has the letter now, or none. A new drive may have been
	// given the films and the letter of the old one, though. (A film or two
	// that are on both prove nothing: it may be a stick, or the two may have
	// exchanged their letters.)
	some, of := 0, 0
	if now != "" {
		some, of = holds(ctx, f.Path, files)
	}
	if some > 0 && some*2 >= of {
		f.serialNow = now
		return "", nil
	}
	// Its own drive, wherever it is, holds the folder: with the films that
	// are known, or, if they have all been replaced by others somewhere
	// else, at least under the same name. (Under its old letter that is
	// enough as well.)
	for _, is := range []func(p string) bool{
		func(p string) bool { n, _ := holds(ctx, p, files); return n > 0 },
		func(p string) bool { return canBeRead(ctx, p) },
	} {
		for _, p := range own {
			if !is(p) || ctx.Err() != nil {
				continue
			}
			if err := f.takePath(d, folders, p); err != nil {
				// The folder has been added again under its new letter.
				continue
			}
			f.serialNow = f.serial
			return "", nil
		}
	}
	if now == "" {
		return Gone, ctx.Err()
	}
	// The new drive may hold the same films, but put in order on the way:
	// each in a folder of its own, say. Then they are not where they were.
	comparedMu.Lock()
	again := compared[f.ID] == now
	comparedMu.Unlock()
	if thorough || !again {
		there, err := patiently(ctx, f.Path, drivePatience, func(ctx context.Context, beat func()) (*found, error) { return walk(ctx, beat, f.Path, ownFolder(d)) })
		if err == nil {
			if c := there.compare(files); c.Found*2 >= c.Known { // (or there is nothing that could be lost)
				f.serialNow = now
				return "", nil
			}
		}
		if ctx.Err() == nil {
			comparedMu.Lock()
			compared[f.ID] = now
			comparedMu.Unlock()
		}
	}
	return Another, ctx.Err()
}

// takePath writes down where the folder is now. Another library folder may
// still be written down for that place, although its own drive is not the one
// that is there: the two drives have exchanged their letters, or that one is
// in the drawer. It is looked for by its drive's serial number, wherever it is
// said to be, so it gets the path that this one had. (No two may have the
// same.)
func (f *Folder) takePath(d *sql.DB, folders map[string]*Folder, p string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var other *Folder
	for _, o := range folders {
		if o.ID != f.ID && o.Path == p && o.serial != "" && o.serial != f.serial {
			other = o
		}
	}
	if other != nil {
		if _, err := tx.Exec(`UPDATE libraries SET path='exchanged/'||id WHERE id=?`, other.ID); err != nil {
			return err
		}
	}
	name, others := f.nameAt(p), ""
	if _, err := tx.Exec(`UPDATE libraries SET path=?, name=? WHERE id=?`, p, name, f.ID); err != nil {
		return err
	}
	if other != nil {
		others = other.nameAt(f.Path)
		if _, err := tx.Exec(`UPDATE libraries SET path=?, name=? WHERE id=?`, f.Path, others, other.ID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if other != nil {
		other.Path, other.Name = f.Path, others
	}
	f.Path, f.Name = p, name
	return nil
}

// canBeRead reports whether there is a folder at p that can be read.
func canBeRead(ctx context.Context, p string) bool {
	_, err := patiently(ctx, p, drivePatience, func(context.Context, func()) (bool, error) {
		_, err := readFolder(p)
		return true, err
	})
	return err == nil
}

// holds looks for a few of the known files in a folder, and returns how many
// of them are there, and how many it has looked for.
func holds(ctx context.Context, root string, known []*entry) (found, of int) {
	var there, some []*entry
	for _, e := range known {
		if !e.missing {
			there = append(there, e)
		}
	}
	for i := 0; i < len(there); i += max(1, len(there)/20) {
		some = append(some, there[i])
	}
	found, err := patiently(ctx, root, drivePatience, func(ctx context.Context, beat func()) (n int, _ error) {
		for _, e := range some {
			p := filepath.Join(root, filepath.FromSlash(e.rel))
			if err := touch(p); err != nil {
				continue
			}
			st, err := os.Stat(p)
			if beat(); err == nil && st.Size() == e.at.size {
				n++
			}
		}
		return n, ctx.Err()
	})
	if err != nil {
		return 0, len(some)
	}
	return found, len(some)
}
