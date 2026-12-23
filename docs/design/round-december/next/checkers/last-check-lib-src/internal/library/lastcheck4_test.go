package library

import (
	"fmt"
	"testing"
)

// Seasons of which each episode is there in two qualities, or one in each; the
// first is deleted, a look, and then the others move up: is any listed twice?
func TestLCTwice(t *testing.T) {
	f := func(s, n int, q string) string { return fmt.Sprintf("Films/Show S%02dE%02d %s.mkv", s, n, q) }
	try := func(name string, tell func(h *house)) {
		for _, prints := range []bool{true, false} {
			t.Run(fmt.Sprint(name, " prints ", prints), func(t *testing.T) {
				h := newHouse(t, "Films")
				h.prints = prints
				tell(h)
				t.Log(h.shelf())
				h.look()
				h.look()
				t.Log("two looks later:", h.shelf())
			})
		}
	}
	try("1 seasons one down, a gone one in season 2", func(h *house) {
		h.film(f(1, 1, "720p"), "a")
		h.film(f(2, 1, "720p"), "b")
		h.look()
		h.remove(f(2, 1, "720p"))
		h.look()
		h.move(f(1, 1, "720p"), f(2, 1, "720p"))
		h.look()
	})
	try("2 one quality in each season, one down, all at once", func(h *house) {
		h.film(f(1, 1, "720p"), "a")
		h.film(f(2, 1, "1080p"), "b")
		h.film(f(3, 1, "720p"), "c")
		h.look()
		h.move(f(3, 1, "720p"), f(4, 1, "720p"))
		h.move(f(2, 1, "1080p"), f(3, 1, "1080p"))
		h.move(f(1, 1, "720p"), f(2, 1, "720p"))
		h.look()
	})
	try("3 the same, one of them gone for long", func(h *house) {
		h.film(f(1, 1, "720p"), "a")
		h.film(f(1, 1, "1080p"), "a large")
		h.film(f(2, 1, "720p"), "b")
		h.film(f(2, 1, "1080p"), "b large")
		h.film(f(3, 1, "720p"), "c")
		h.look()
		h.remove(f(2, 1, "720p"))
		h.look()
		h.move(f(3, 1, "720p"), f(4, 1, "720p"))
		h.move(f(2, 1, "1080p"), f(3, 1, "1080p"))
		h.move(f(1, 1, "720p"), f(2, 1, "720p"))
		h.move(f(1, 1, "1080p"), f(2, 1, "1080p"))
		h.look()
	})
	try("4 a season deleted and the next moved up, then all one down", func(h *house) {
		for s := 1; s <= 3; s++ {
			for _, q := range []string{"720p", "1080p"} {
				h.film(f(s, 1, q), fmt.Sprint("ep ", s, q))
			}
		}
		h.look()
		for _, q := range []string{"720p", "1080p"} {
			h.remove(f(2, 1, q))
			h.move(f(3, 1, q), f(2, 1, q))
		}
		h.look()
		for _, q := range []string{"720p", "1080p"} {
			h.move(f(2, 1, q), f(3, 1, q))
			h.move(f(1, 1, q), f(2, 1, q))
		}
		h.look()
	})
	try("5 season 2 deleted, a look, then season 1 becomes 2, in two qualities", func(h *house) {
		for s := 1; s <= 2; s++ {
			for _, q := range []string{"720p", "1080p"} {
				h.film(f(s, 1, q), fmt.Sprint("ep ", s, q))
			}
		}
		h.look()
		for _, q := range []string{"720p", "1080p"} {
			h.remove(f(2, 1, q))
		}
		h.look()
		for _, q := range []string{"720p", "1080p"} {
			h.move(f(1, 1, q), f(2, 1, q))
		}
		h.look()
	})
}
