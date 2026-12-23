package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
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

// locate makes sure that the drive under the folder's letter is the one the
// folder was on, and otherwise looks for that drive under other letters.
// known are the files of the folder. If the folder is found elsewhere, that
// is its path from now on. It returns why the folder is away, if it is
// already known here.
func (f *Folder) locate(ctx context.Context, d *sql.DB, known []*entry) (why string, err error) {
	root := driveOf(f.Path)
	if root == "" {
		return "", nil
	}
	list, err := patiently(ctx, "the list of drives", 10*time.Second, func(context.Context, func()) ([]drive, error) { return drives() })
	if err != nil {
		return "", ctx.Err() // it goes by its letter then, as before
	}
	now := ""
	for _, v := range list {
		if strings.EqualFold(v.root, root) {
			now = v.serial
		}
	}
	if now != "" && (f.serial == "" || now == f.serial) {
		f.serialNow = now
		return "", nil
	}
	if f.serial == "" {
		return "", nil
	}
	// Another drive has the letter now, or none. A new drive may have been
	// given the films and the letter of the old one, though.
	if now != "" && holdsSome(ctx, f.Path, known) {
		f.serialNow = now
		return "", nil
	}
	rest := f.Path[len(root):]
	for _, v := range list {
		if v.serial != f.serial || strings.EqualFold(v.root, root) {
			continue
		}
		p := filepath.Join(v.root, rest)
		if len(known) > 0 && !holdsSome(ctx, p, known) {
			continue
		}
		if _, err := d.Exec(`UPDATE libraries SET path=? WHERE id=?`, p, f.ID); err != nil {
			// The folder has been added again under its new letter.
			continue
		}
		f.Path, f.serialNow = p, v.serial
		return "", nil
	}
	return Gone, ctx.Err()
}

// holdsSome reports whether some of the known files are in a folder: it
// looks for a few of them.
func holdsSome(ctx context.Context, root string, known []*entry) bool {
	var some []*entry
	for i := 0; i < len(known); i += max(1, len(known)/20) {
		if !known[i].missing {
			some = append(some, known[i])
		}
	}
	yes, err := patiently(ctx, root, drivePatience, func(ctx context.Context, beat func()) (bool, error) {
		for _, e := range some {
			p := filepath.Join(root, filepath.FromSlash(e.rel))
			if err := touch(p); err != nil {
				continue
			}
			st, err := os.Stat(p)
			if beat(); err == nil && st.Size() == e.at.size {
				return true, nil
			}
		}
		return false, ctx.Err()
	})
	return err == nil && yes
}
