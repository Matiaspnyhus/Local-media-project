package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// The films were copied to a new, larger drive, tidied into folders on the
// way. It gets the letter of the old one, which is put in the drawer.
func TestANewDriveWithTheFilmsTidied(t *testing.T) {
	h := newHouse(t, "E/Films")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("E/Films/Two (2002).mkv", "two")
	root := h.root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	e := filepath.Join(root, "E") + string(filepath.Separator)
	serial := "11111111"
	oldDrives, oldOf := drives, driveOf
	defer func() { drives, driveOf = oldDrives, oldOf }()
	drives = func() ([]drive, error) { return []drive{{e, serial}}, nil }
	driveOf = func(p string) string {
		if strings.HasPrefix(p, e) {
			return e
		}
		return ""
	}
	h.look()
	h.watch("ann", "E/Films/One (2001).mkv")
	h.move("E", "in the drawer")
	h.film("E/Films/One (2001)/One (2001).mkv", "one")
	h.film("E/Films/Two (2002)/Two (2002).mkv", "two")
	serial = "22222222"
	for range 3 {
		h.look()
		StillAway(context.Background(), h.d, h.libs["E/Films"])
	}
	f := h.folder("E/Films")
	t.Logf("E:\\Films is there with all films, on the new drive. The program: away %q  %s", f.AwayWhy, f.Reason())
	c, err := MoveTo(context.Background(), h.d, h.libs["E/Films"], h.path("E/Films"), false)
	h.look()
	f = h.folder("E/Films")
	n := count(t, h.d, `SELECT count(*) FROM progress p JOIN items i ON i.id=p.item_id WHERE p.played=1 AND i.title='One' AND i.presence=1`)
	t.Logf("the owner says that it has moved, and chooses the same folder: %+v %v; away now %q; One is watched and can be played: %v", c, err, f.AwayWhy, n == 1)
}
