package library

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// What the folder picker may open: drives and folders of this PC, and
// nothing else.
//
// The path comes from a browser. On Windows a path can also be the address
// of a folder on another computer (\\computer\folder), and merely looking
// at one makes Windows introduce the signed-in person to that computer,
// with their name and something from which a weak password can be worked
// out. So a path is judged by how it is written before anything is opened,
// and a link is judged by where it leads before it is followed.
//
// A network folder that has been given a drive letter in Windows is a
// drive like any other here: which computer it is on was the owner's
// choice.

// errElsewhere is the answer to anything else.
var errElsewhere = errors.New("only the drives and folders of this PC can be opened here. A folder on the network has to be given a drive letter in Windows first")

// folderHere turns the path of a folder on this PC into its full and plain
// form. Of anything else it says that it is none, without looking there.
func folderHere(path string) (string, bool) {
	if runtime.GOOS == "windows" {
		path, ok := onADrive(path)
		if !ok {
			return "", false
		}
		path = filepath.Clean(path)
		// Some names are devices and not files, in every folder: CON, COM1,
		// NUL. IsLocal knows them.
		return path, len(path) == 3 || filepath.IsLocal(path[3:])
	}
	path = filepath.Clean(path)
	// On some Macs and Linux systems, looking into /net/<name> connects to
	// the computer of that name.
	return path, filepath.IsAbs(path) && !strings.HasPrefix(strings.ToLower(path), "/net/")
}

// onADrive reports whether a path, as Windows writes it, begins with a
// drive and then its topmost folder: "C:\Films", or "C:/Films", which means
// the same. "C:" alone is taken for "C:\". Not accepted, among others:
//
//	\\computer\folder, //computer/folder   a folder on the network
//	\\?\..., \\.\...                       devices, and other ways to write
//	                                       all of these
//	C:Films, \Films, Films                 where these lead depends on where
//	                                       the program was before
//	C:\Films:more                          a hidden part of a file
func onADrive(path string) (string, bool) {
	path = strings.ReplaceAll(path, "/", `\`)
	if len(path) == 2 {
		path += `\`
	}
	if len(path) < 3 || path[1] != ':' || path[2] != '\\' {
		return "", false
	}
	letter := path[0] | 0x20 // in lower case
	return path, letter >= 'a' && letter <= 'z' && !strings.Contains(path[3:], ":")
}

// staysHere reports whether a path still leads to a place on this PC when
// the links in it are followed. It goes from the drive down and looks at
// each link before anything is opened through it.
func staysHere(path string) bool {
	links := 0
	var look func(path string) bool
	look = func(path string) bool {
		if above := filepath.Dir(path); above != path && !look(above) {
			return false
		}
		st, err := os.Lstat(path)
		if err != nil || st.Mode()&fs.ModeSymlink == 0 {
			return true // whether it can be opened, the caller will see
		}
		to, err := os.Readlink(path)
		if links++; err != nil || links > 40 { // links that lead round in a circle
			return false
		}
		if !filepath.IsAbs(to) {
			if to != "" && os.IsPathSeparator(to[0]) { // on Windows: the same drive, from the top
				to = filepath.VolumeName(path) + to
			} else {
				to = filepath.Join(filepath.Dir(path), to)
			}
		}
		to, here := folderHere(to)
		return here && look(to)
	}
	return look(path)
}
