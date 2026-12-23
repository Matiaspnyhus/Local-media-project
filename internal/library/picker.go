package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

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
func ListDirs(dir string) (Listing, error) {
	return patiently(context.Background(), "the folder picker at "+dir, drivePatience, func(context.Context, func()) (Listing, error) { return listDirs(dir) })
}

func listDirs(dir string) (Listing, error) {
	if dir == "" {
		return Listing{Dirs: roots()}, nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Listing{}, err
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
		if !isDir && e.Type()&fs.ModeSymlink != 0 {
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
