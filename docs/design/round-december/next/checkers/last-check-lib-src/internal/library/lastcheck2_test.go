package library

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

// A new drive under the old letter, with 2 of the 5 films (fewer than half).
func TestLCNewDriveWithFewerThanHalf(t *testing.T) {
	h := newHouse(t, "E/Films")
	names := []string{"One (2001)", "Two (2002)", "Three (2003)", "Four (2004)", "Five (2005)"}
	for _, n := range names {
		h.film("E/Films/"+n+".mkv", n)
	}
	connected := pretendWindows(t, h)
	connected["E"] = "11111111"
	h.look()
	h.watch("ann", "E/Films/Two (2002).mkv")
	h.move("E", "broken")
	h.copy("broken/Films/One (2001).mkv", "E/Films/One (2001).mkv", true)
	h.copy("broken/Films/Two (2002).mkv", "E/Films/Two (2002).mkv", true)
	h.film("E/Films/Brand New (2020).mkv", "new")
	connected["E"] = "99999999"
	for range 3 {
		h.look()
		h.evening("E/Films")
	}
	f := h.folder("E/Films")
	t.Logf("shelf: %s", h.shelf())
	t.Logf("why: %q: %s", f.AwayWhy, f.Reason())
	c, err := MoveTo(context.Background(), h.d, h.libs["E/Films"], h.path("E/Films"), false)
	t.Logf("say where it is (same path): %+v %v", c, err)
	c, err = MoveTo(context.Background(), h.d, h.libs["E/Films"], h.path("E/Films"), true)
	t.Logf("insist: %+v %v", c, err)
	h.look()
	t.Logf("shelf: %s; where %s", h.shelf(), h.where("E/Films"))
	h.marked(map[string]string{"ann E/Films/Two (2002).mkv": "watched"})
}

// Three whole drives in a circle.
func TestLCCircleOfWholeDrives(t *testing.T) {
	was := nameOf
	t.Cleanup(func() { nameOf = was })
	nameOf = func(p string) string {
		if filepath.Base(p) == "whole" {
			return "Drive " + filepath.Base(filepath.Dir(p)) + ":"
		}
		return was(p)
	}
	h := newHouse(t, "E/whole", "F/whole", "G/whole")
	h.film("E/whole/One (2001).mkv", "one")
	h.film("F/whole/Two (2002).mkv", "two")
	h.film("G/whole/Three (2003).mkv", "three")
	connected := pretendWindows(t, h)
	connected["E"], connected["F"], connected["G"] = "11111111", "22222222", "33333333"
	h.look()
	h.watch("ann", "E/whole/One (2001).mkv")
	h.move("E", "x")
	h.move("G", "E")
	h.move("F", "G")
	h.move("x", "F")
	connected["E"], connected["F"], connected["G"] = "33333333", "11111111", "22222222"
	h.look()
	h.look()
	for was, is := range map[string]string{"E/whole": "Drive F:", "F/whole": "Drive G:", "G/whole": "Drive E:"} {
		if f := h.folder(was); f.Name != is {
			t.Errorf("the folder that was at %s is called %q now, want %q (%s)", was, f.Name, is, h.where(was))
		}
	}
	h.shows("One (2001); Three (2003); Two (2002)")
}

// Better copies: E02 is deleted in both qualities, but only the smaller ones
// are renumbered in the first look, the larger ones in the next; and so on.
func TestLCHalfOfThemAtATime(t *testing.T) {
	file := func(n int, copy string) string { return fmt.Sprintf("Films/Show/Show S01E%02d %s.mkv", n, copy) }
	for _, prints := range []bool{true, false} {
		for _, order := range [][]string{{"720p", "1080p"}, {"1080p", "720p"}} {
			h := newHouse(t, "Films")
			h.prints = prints
			for i := 1; i <= 5; i++ {
				h.film(file(i, "720p"), fmt.Sprint("small ", i))
				h.film(file(i, "1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			h.watch("ann", file(2, "720p"))
			h.watch("ben", file(4, "720p"))
			h.stop("ann", file(5, "720p"), 33)
			for _, copy := range order {
				h.remove(file(2, copy))
				for i := 3; i <= 5; i++ {
					h.move(file(i, copy), file(i-1, copy))
				}
				h.look()
			}
			h.look()
			t.Logf("prints %v order %v: %s", prints, order, h.shelf())
			for i := 1; i <= 4; i++ {
				t.Logf("  %d: ann %q/%q ben %q/%q", i, h.mark("ann", file(i, "720p")), h.mark("ann", file(i, "1080p")), h.mark("ben", file(i, "720p")), h.mark("ben", file(i, "1080p")))
			}
		}
	}
}
