package library

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// What a viewer is waiting for is asked of a drive here: can this film be
// opened, and what does this picture hold.

// Why a file cannot be opened although its library folder can be read.
const (
	NotThere = "not there" // it is not where it was: moved, renamed or deleted
	Shut     = "shut"      // it is there and may not be opened, now or at all
)

// Reach finds out whether a file in a library folder can be opened. It
// returns "" if so, NotThere or Shut, or why the whole folder is out of
// reach (one of the reasons a Folder can be away for). patience is how long
// the drive may take: one that was asleep needs about ten seconds.
func Reach(ctx context.Context, root, rel string, patience time.Duration) string {
	why, err := patiently(ctx, root, patience, func(_ context.Context, beat func()) (string, error) {
		f, err := openIn(root, rel)
		beat()
		if err == nil {
			f.Close()
			return "", nil
		}
		// Is it this file, or all of them?
		entries, rootErr := readFolder(root)
		switch {
		case rootErr != nil:
			return "", rootErr
		case !holdsAnything(entries):
			return Emptied, nil
		case errors.Is(err, fs.ErrNotExist):
			return NotThere, nil
		}
		return Shut, nil
	})
	if err != nil {
		return whyAway(err)
	}
	return why
}

// openIn opens a file through its library folder's root, which refuses any
// path that would leave that folder.
func openIn(rootPath, rel string) (*os.File, error) {
	if err := touch(filepath.Join(rootPath, filepath.FromSlash(rel))); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("not a regular file")
	}
	return f, nil
}

// Picture reads a picture that is kept beside a film, with its date.
//
// A page shows many pictures, and a browser asks a server for only six
// things at a time. If the drive with the pictures did not answer, they
// would keep everything else on that page waiting for as long, saving the
// viewer's place included. So the wait is limited, and once one of them has
// waited in vain the others are not asked for, until the drive answers.
func Picture(ctx context.Context, root, rel string) ([]byte, time.Time, error) {
	type picture struct {
		bytes []byte
		at    time.Time
	}
	p, err := patiently(ctx, "the pictures in "+root, picturePatience, func(context.Context, func()) (p picture, err error) {
		f, err := openIn(root, rel)
		if err != nil {
			return p, err
		}
		defer f.Close()
		if st, err := f.Stat(); err == nil {
			p.at = st.ModTime()
		}
		p.bytes, err = io.ReadAll(io.LimitReader(f, 32<<20))
		return p, err
	})
	return p.bytes, p.at, err
}

const picturePatience = 12 * time.Second
