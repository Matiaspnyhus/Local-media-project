// Package library finds video files in the owner's folders and records them
// as films, shows, seasons and episodes. It only ever reads media folders;
// nothing in them is created, renamed or deleted.
package library

import (
	"errors"
	"path"
	"path/filepath"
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
