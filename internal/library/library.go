// Package library finds video files in the owner's folders and records them
// as films, shows, seasons and episodes. It only ever reads media folders;
// nothing in them is created, renamed or deleted.
package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

var videoExt = map[string]bool{
	".mp4": true, ".m4v": true, ".mov": true, ".mkv": true, ".webm": true,
	".avi": true, ".ts": true, ".m2ts": true, ".wmv": true, ".mpg": true, ".mpeg": true,
}

// IsVideo reports whether name looks like a video file.
func IsVideo(name string) bool { return videoExt[strings.ToLower(filepath.Ext(name))] }

// info is what a file's name says it is.
type info = naming.Info

// parseName reads a file's name. (A variable, so that a test can put a
// name in the way that ends the recogniser.)
var parseName = naming.Parse

// recognise reads the name of the file at rel. A name that makes the
// recogniser crash must not end the program, now and at every later start:
// that file is left out.
func recognise(rel string) (i info, ok bool) {
	safely(func() struct{} {
		i, ok = parseName(rel), true
		return struct{}{}
	})
	return i, ok
}

// errCrashed is what is noted of a file on which the program's own work
// crashed.
var errCrashed = errors.New("the program made a mistake reading this file")

// safely runs work on one file and returns what it returns, or nothing if
// it crashes. A crash in a goroutine of its own ends the whole program, so
// whatever is done to files one by one is done through this.
func safely[T any](work func() T) (result T) {
	defer func() {
		if recover() != nil {
			var nothing T
			result = nothing
		}
	}()
	return work()
}

// crash is a mistake of the program's own on one file. It says what went wrong
// and where in the program, for the log: otherwise nobody would ever know.
type crash struct{ what string }

func (c crash) Error() string        { return errCrashed.Error() + " (" + c.what + ")" }
func (c crash) Is(target error) bool { return target == errCrashed }

// caught is safely for work that returns an error: that it crashed is one,
// too.
func caught(work func() error) (err error) {
	defer func() {
		if what := recover(); what != nil {
			err = crash{fmt.Sprintf("%v, %s", what, crashedAt())}
		}
	}()
	return work()
}

// crashedAt says where in the program a crash happened that is just being
// caught.
func crashedAt() string {
	var calls [64]uintptr
	frames := runtime.CallersFrames(calls[:runtime.Callers(2, calls[:])])
	panicked := false
	for {
		f, more := frames.Next()
		if strings.HasPrefix(f.Function, "runtime.") {
			panicked = panicked || strings.Contains(f.Function, "panic")
		} else if panicked {
			return fmt.Sprintf("in %s, %s line %d", path.Base(f.Function), filepath.Base(f.File), f.Line)
		}
		if !more {
			return "in an unknown place"
		}
	}
}

// isExtra skips trailers, samples and bonus material, which are not items
// of their own.
func isExtra(rel string) bool {
	lower := strings.ToLower(rel)
	for _, dir := range []string{"/extras/", "/featurettes/", "/trailers/", "/behind the scenes/", "/deleted scenes/", "/interviews/", "/samples/", "/sample/", "/shorts/", "/other/"} {
		if strings.Contains("/"+lower, dir) {
			return true
		}
	}
	base := strings.TrimSuffix(path.Base(lower), path.Ext(lower))
	for _, suffix := range []string{"-trailer", ".trailer", "-sample", ".sample", "-featurette", "-behindthescenes", "-deleted", "-interview", "-scene", "-short", "-other"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return base == "sample" || base == "trailer"
}

// sortTitle files "The Matrix" under M.
func sortTitle(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	for _, article := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(s, article) && len(s) > len(article) {
			return s[len(article):]
		}
	}
	return s
}

func b(v bool) int {
	if v {
		return 1
	}
	return 0
}

// Dir is one entry in the folder picker.
type Dir struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Listing is what the folder picker shows for one location.
type Listing struct {
	Path   string `json:"path"`
	Parent string `json:"parent"`
	Dirs   []Dir  `json:"dirs"`
}

// ListDirs lists the sub-folders of dir for the folder picker. An empty
// path lists the starting points: drives on Windows, home and / elsewhere.
// Nothing but a folder of this PC is ever opened (see folders.go).
func ListDirs(dir string) (Listing, error) {
	if dir == "" {
		return Listing{Dirs: roots()}, nil
	}
	abs, here := folderHere(dir)
	if !here || !staysHere(abs) {
		return Listing{}, errElsewhere
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return Listing{}, errors.New("that folder cannot be opened")
	}
	l := Listing{Path: abs, Dirs: []Dir{}}
	if parent := filepath.Dir(abs); parent != abs {
		l.Parent = parent
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
			continue
		}
		isDir := e.IsDir()
		if !isDir && e.Type()&fs.ModeSymlink != 0 && staysHere(filepath.Join(abs, name)) {
			if st, err := os.Stat(filepath.Join(abs, name)); err == nil && st.IsDir() {
				isDir = true
			}
		}
		if isDir {
			l.Dirs = append(l.Dirs, Dir{Name: name, Path: filepath.Join(abs, name)})
		}
	}
	sort.Slice(l.Dirs, func(i, j int) bool { return strings.ToLower(l.Dirs[i].Name) < strings.ToLower(l.Dirs[j].Name) })
	return l, nil
}

func roots() []Dir {
	var out []Dir
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, Dir{Name: "Home (" + filepath.Base(home) + ")", Path: home})
	}
	if runtime.GOOS == "windows" {
		for c := 'A'; c <= 'Z'; c++ {
			p := string(c) + `:\`
			if _, err := os.Stat(p); err == nil {
				out = append(out, Dir{Name: "Drive " + string(c) + ":", Path: p})
			}
		}
		return out
	}
	out = append(out, Dir{Name: "Computer (/)", Path: "/"})
	for _, p := range []string{"/Volumes", "/media", "/mnt"} {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			out = append(out, Dir{Name: p, Path: p})
		}
	}
	return out
}
