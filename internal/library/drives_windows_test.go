package library

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The other tests pretend what Windows says about drives. This one asks it.
// (Where this was written there is no Windows. The checks at GitHub run it.)
func TestTheDrivesOfThisPC(t *testing.T) {
	list, err := connectedDrives()
	if err != nil {
		t.Fatal(err)
	}
	system := os.Getenv("SystemDrive") + `\`
	serial := ""
	for _, d := range list {
		if strings.EqualFold(d.root, system) {
			serial = d.serial
		}
	}
	if !regexp.MustCompile(`^[0-9A-F]{8}$`).MatchString(serial) {
		t.Errorf("the serial number of %s is %q; the drives are %v", system, serial, list)
	}

	// And a look remembers the one its folder is on.
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.look()
	f := h.folder("Films")
	want := ""
	for _, d := range list {
		if strings.EqualFold(d.root, filepath.VolumeName(f.Path)+`\`) {
			want = d.serial
		}
	}
	if want == "" || f.serial != want {
		t.Errorf("the folder is %s, on the drive %q, want %q; the drives are %v", f.Path, f.serial, want, list)
	}
	h.shows("One (2001)")
}
