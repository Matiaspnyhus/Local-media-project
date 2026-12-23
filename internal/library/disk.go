package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// This file is how the owner's folders are read. Nothing in it, or anywhere
// else in the program, writes to them.
//
// A drive can fail in more ways than being there or not. It may be asleep
// and take ten seconds to answer, drop out in the middle of being read, or
// (a network drive whose other end has gone) never answer at all. The rule
// that follows from this: only what a drive has really said counts. A
// folder that could not be read is not an empty folder.

// touch is called with the path of everything on a drive just before it is
// read. Tests put something in its place to pretend that a drive fails, is
// slow, hangs, or changes at that moment.
var touch = func(path string) error { return nil }

// ErrSilent says that a drive did not answer.
var ErrSilent = errors.New("the drive does not answer")

// drivePatience is how long a drive may take to answer one question (what
// is in this folder, what does this file begin with) before it is given
// up. A hard disk that was asleep needs about ten seconds.
var drivePatience = 30 * time.Second

// stuck counts, by library folder, the work that was given up and has not
// ended yet.
var (
	stuckMu sync.Mutex
	stuck   = map[string]int{}
)

// patiently runs work that reads the drive that holds a library folder.
// Whoever reads a drive that hangs waits until it answers, and nothing in
// the program can call them back. So the work is done beside: it says
// "beat" each time the drive has answered, and is given up when that has
// not happened for too long. Its result, should it ever come, is thrown
// away. Until it has ended, that folder is not asked anything again:
// otherwise there would be more and more waiting for one dead drive.
// (Not so when it is given up only because ctx ends: that says nothing
// about the drive.)
func patiently[T any](ctx context.Context, root string, patience time.Duration, work func(ctx context.Context, beat func()) (T, error)) (T, error) {
	var nothing T
	stuckMu.Lock()
	hangs := stuck[root] > 0
	stuckMu.Unlock()
	if hangs {
		return nothing, ErrSilent
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type answer struct {
		result T
		err    error
	}
	done := make(chan answer, 1)
	var beats atomic.Int64
	var ended, givenUp bool // with stuckMu
	go func() {
		a := answer{err: errCrashed}
		safely(func() struct{} {
			a.result, a.err = work(ctx, func() { beats.Add(1) })
			return struct{}{}
		})
		done <- a
		stuckMu.Lock()
		defer stuckMu.Unlock()
		ended = true
		if givenUp {
			if stuck[root]--; stuck[root] == 0 {
				delete(stuck, root)
			}
		}
	}()
	check := time.NewTicker(patience/10 + time.Millisecond)
	defer check.Stop()
	heard, last := int64(0), time.Now()
	for {
		var err error
		select {
		case a := <-done:
			return a.result, a.err
		case <-ctx.Done():
			err = ctx.Err()
		case <-check.C:
			if n := beats.Load(); n != heard {
				heard, last = n, time.Now()
			}
			if time.Since(last) < patience {
				continue
			}
			err = ErrSilent
		}
		stuckMu.Lock()
		if !ended && err == ErrSilent {
			givenUp = true
			stuck[root]++
		}
		stuckMu.Unlock()
		return nothing, err
	}
}

// stamp is a file's size and date. As long as neither changes, its content
// is taken to be the same.
type stamp struct {
	size, mtime int64 // the date in Unix seconds, which is as fine as every drive can tell
}

func stampOf(st os.FileInfo) stamp { return stamp{st.Size(), st.ModTime().Unix()} }

// within reports whether the file was written to in the last so many
// seconds. (Or in the next: the clock of a network drive may be ahead.)
func (s stamp) within(seconds int64) bool {
	ago := time.Now().Unix() - s.mtime
	return ago < seconds && ago > -seconds
}

// names are the names of files in one folder, by the same name in small
// letters: "Poster.JPG" is as good as "poster.jpg".
type names map[string]string

func (n names) find(name string) (string, bool) {
	real, ok := n[strings.ToLower(name)]
	return real, ok
}

// found is what one walk through a library folder saw. Paths are relative
// to it, with forward slashes; the folder itself is ".".
type found struct {
	files map[string]stamp    // the videos
	subs  map[string][]string // folder -> subtitle files in it
	aux   map[string]names    // folder -> info files and pictures in it
	infos map[string]stamp    // the info files among them
	// unread holds the folders and files that are there and could not be
	// read. Nothing is known about them now, or about what is in them.
	unread map[string]bool
	// anything is set when the library folder holds something, whatever it
	// is, apart from what a computer leaves in every folder by itself.
	anything bool

	own string // the program's own folder, which is left out
}

// walk reads a library folder and everything in it, except for own, the
// folder this program keeps its own things in. The error is that of the
// folder itself; what fails below it ends up in unread.
func walk(ctx context.Context, beat func(), root, own string) (*found, error) {
	f := &found{files: map[string]stamp{}, subs: map[string][]string{}, aux: map[string]names{}, infos: map[string]stamp{}, unread: map[string]bool{}, own: own}
	if err := f.folder(ctx, beat, root, "."); err != nil {
		return nil, err
	}
	if len(f.unread) > 0 {
		// Was it one folder, or has the whole drive gone in the meantime?
		again, err := readFolder(root)
		beat()
		if err != nil {
			return nil, err
		}
		f.anything = holdsAnything(again)
	}
	return f, ctx.Err()
}

func readFolder(p string) ([]os.DirEntry, error) {
	if err := touch(p); err != nil {
		return nil, err
	}
	// (With an error comes what had been read before it. A part of a
	// folder is of no use here: what is not in it is not gone.)
	return os.ReadDir(p)
}

func (f *found) folder(ctx context.Context, beat func(), root, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := readFolder(filepath.Join(root, filepath.FromSlash(dir)))
	beat()
	if err != nil {
		return err
	}
	if dir == "." {
		f.anything = holdsAnything(entries)
	}
	for _, e := range entries {
		name := e.Name()
		rel := join(dir, name)
		if e.IsDir() {
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") || leftByTheSystem[strings.ToLower(name)] || f.isOwn(root, rel) {
				continue
			}
			if f.folder(ctx, beat, root, rel) != nil {
				f.unread[rel] = true
			}
			continue
		}
		// Regular files only: links are not followed, so a link cannot
		// lead the server outside the folder the owner chose.
		if !e.Type().IsRegular() || strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch {
		case subtitleExt[ext] != "":
			f.subs[dir] = append(f.subs[dir], name)
			continue
		case ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".nfo":
			if f.aux[dir] == nil {
				f.aux[dir] = names{}
			}
			f.aux[dir][strings.ToLower(name)] = name
			if ext != ".nfo" {
				continue
			}
		case !videoExt[ext] || isExtra(rel):
			continue
		}
		// (On Windows size and date come with the folder. Elsewhere this
		// asks the drive once more, for every file.)
		var st os.FileInfo
		err := touch(filepath.Join(root, filepath.FromSlash(rel)))
		if err == nil {
			st, err = e.Info()
		}
		beat()
		switch {
		case err != nil:
			// Also when the answer is that there is no such file. The
			// folder has just said there is; a drive that is pulled out at
			// this moment says the same of every file on it. Should it
			// have been deleted this instant, the next look will tell.
			f.unread[rel] = true
		case ext == ".nfo":
			f.infos[rel] = stampOf(st)
		default:
			f.files[rel] = stampOf(st)
		}
	}
	return nil
}

// ownFolder is the folder this program keeps its own things in, which is
// where the database is. If the owner chose all of a drive, or their whole
// user folder, it is in the library: and what the converter puts into it
// while somebody watches would turn up among the films.
func ownFolder(q queryer) string {
	var file string
	if q.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&file); file == "" {
		return ""
	}
	return filepath.Dir(filepath.FromSlash(file))
}

func (f *found) isOwn(root, rel string) bool {
	if f.own == "" || !strings.EqualFold(path.Base(rel), filepath.Base(f.own)) {
		return false
	}
	here, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return false
	}
	own, err := os.Stat(f.own)
	return err == nil && os.SameFile(here, own)
}

// unknown reports whether the file at rel could not be asked after: it, or
// a folder above it, could not be read.
func (f *found) unknown(rel string) bool {
	if len(f.unread) == 0 {
		return false
	}
	for ; rel != "." && rel != "/"; rel = path.Dir(rel) {
		if f.unread[rel] {
			return true
		}
	}
	return false
}

// leftByTheSystem are the folders and files that computers and network
// drives put into any folder on their own account.
var leftByTheSystem = map[string]bool{
	"system volume information": true, "lost+found": true, "@eadir": true, "#recycle": true,
	"desktop.ini": true, "thumbs.db": true, "ehthumbs.db": true, "icon\r": true,
}

// holdsAnything reports whether a folder has anything in it that somebody
// put there.
func holdsAnything(entries []os.DirEntry) bool {
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "$") && !leftByTheSystem[name] {
			return true
		}
	}
	return false
}

// A fingerprint identifies a file by its size and a hash of its first and
// last 64 KB. It reads at most 128 KB, so it is cheap even over a network,
// and it is how a file that was moved or renamed is recognised.
const printPart = 64 << 10

// smallest is the size from which a file has a fingerprint. A film that is
// just being copied may have no bytes yet, or a few; so may any other, and
// they must not be taken for each other. Nothing a camera makes is as small
// as this.
const smallest = 1 << 10

// Fingerprint works out the fingerprint of a file, with the size and date
// the file had. It is "" for a file that is too small to have one, or that
// holds nothing yet: some programs make a file at its full size first and
// fill it afterwards.
func Fingerprint(p string) (print string, at stamp, err error) {
	return printAs(p, -1)
}

// printAs is Fingerprint, for the first size bytes of the file: what its
// fingerprint was when it was no longer than that. (-1 for all of it.)
func printAs(p string, size int64) (print string, at stamp, err error) {
	if err := touch(p); err != nil {
		return "", at, err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", at, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", at, err
	}
	at = stampOf(st)
	if size < 0 {
		size = at.size
	}
	if size < smallest || size > at.size {
		return "", at, nil
	}
	h := sha256.New()
	fmt.Fprintf(h, "%d\n", size)
	b := make([]byte, printPart)
	filled := false // it holds something other than one byte over and over
	part := func(from, length int64) error {
		n, err := f.ReadAt(b[:length], from)
		if int64(n) < length {
			if err == nil || err == io.EOF {
				err = errors.New("the file became shorter while it was read")
			}
			return err
		}
		h.Write(b[:n])
		for _, c := range b[1:n] {
			filled = filled || c != b[0]
		}
		return nil
	}
	if err := part(0, min(size, printPart)); err != nil {
		return "", at, err
	}
	if size > 2*printPart {
		if err := part(size-printPart, printPart); err != nil {
			return "", at, err
		}
	}
	if !filled {
		return "", at, nil
	}
	return hex.EncodeToString(h.Sum(nil))[:32], at, nil
}

// printed is a fingerprint that was taken in this look.
type printed struct {
	print string
	at    stamp
	// settled is false when the file was written to a moment ago. It may
	// be again before the second is over, and its date would not show it.
	// So this fingerprint is taken once more later.
	settled bool
	err     error
}

func printOne(path string) printed {
	p := printed{err: errCrashed}
	safely(func() struct{} {
		p.print, p.at, p.err = Fingerprint(path)
		return struct{}{}
	})
	p.settled = p.err == nil && !p.at.within(4)
	return p
}

// printAll takes fingerprints with a few readers at once.
func printAll(ctx context.Context, beat func(), readers int, root string, rels []string) map[string]printed {
	out := make(map[string]printed, len(rels))
	var mu sync.Mutex
	each(readers, rels, func(rel string) {
		if ctx.Err() != nil {
			return
		}
		p := printOne(filepath.Join(root, filepath.FromSlash(rel)))
		beat()
		mu.Lock()
		out[rel] = p
		mu.Unlock()
	})
	return out
}

// each does something for every one of a list, a few at a time.
func each[T any](workers int, list []T, do func(T)) {
	var wg sync.WaitGroup
	work := make(chan T)
	for range min(workers, len(list)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for one := range work {
				do(one)
			}
		}()
	}
	for _, one := range list {
		work <- one
	}
	close(work)
	wg.Wait()
}
