package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

type pretend struct{ connected map[string]string }

func pretendWindows(t *testing.T, h *house) *pretend {
	root := h.root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	letter := func(l string) string { return filepath.Join(root, l) + string(filepath.Separator) }
	p := &pretend{connected: map[string]string{}}
	oldDrives, oldOf := drives, driveOf
	t.Cleanup(func() { drives, driveOf = oldDrives, oldOf })
	drives = func() (out []drive, _ error) {
		for l, serial := range p.connected {
			out = append(out, drive{letter(l), serial})
		}
		return
	}
	driveOf = func(p string) string {
		for _, l := range []string{"E", "F"} {
			if strings.HasPrefix(p+string(filepath.Separator), letter(l)) {
				return letter(l)
			}
		}
		return ""
	}
	return p
}

// A stick with films, seen and deleted on another PC, new ones put on it. It
// comes back with another letter; its serial number is the one that is known.
func TestZZAStickWithNewFilms(t *testing.T) {
	h := newHouse(t, "E/Films")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("E/Films/Two (2002).mkv", "two")
	p := pretendWindows(t, h)
	p.connected["E"] = "0A1B2C3D"
	h.look()
	h.move("E", "F")
	h.remove("F/Films/One (2001).mkv")
	h.remove("F/Films/Two (2002).mkv")
	h.film("F/Films/Three (2003).mkv", "three")
	h.film("F/Films/Four (2004).mkv", "four")
	p.connected = map[string]string{"F": "0A1B2C3D"}
	for range 2 {
		res := h.look()
		f := h.folder("E/Films")
		t.Logf("look: %+v; the folder is %s, away because %q", res, strings.TrimPrefix(f.Path, h.root), f.AwayWhy)
	}
	c, err := MoveTo(context.Background(), h.d, h.libs["E/Films"], h.path("F/Films"), true)
	t.Logf("\"this folder has moved\", insisting: %+v %v", c, err)
	// The same without another letter:
	h.move("F", "E")
	p.connected = map[string]string{"E": "0A1B2C3D"}
	t.Logf("back on E: %+v away %q", h.look(), h.folder("E/Films").AwayWhy)
}
