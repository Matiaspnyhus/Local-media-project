package library

import (
	"fmt"
	"testing"
)

func TestLC(t *testing.T) {
	type story struct {
		name    string
		folders []string
		tell    func(h *house)
	}
	films, both := []string{"Films"}, []string{"Films", "More"}
	_ = both
	f := func(show string, s, n int, copy string) string {
		return fmt.Sprintf("Films/%s/Season %d/%s S%02dE%02d%s.mkv", show, s, show, s, n, copy)
	}
	flat := func(show string, s, n int) string { return fmt.Sprintf("Films/%s S%02dE%02d.mkv", show, s, n) }
	for _, s := range []story{
		{"A season 1 was really season 2, the real season 1 is put in its place", films, func(h *house) {
			for i := 1; i <= 3; i++ {
				h.film(f("Show", 1, i, ""), fmt.Sprint("really 2x", i))
			}
			h.look()
			h.watch("ann", f("Show", 1, 1, ""))
			h.watch("ann", f("Show", 1, 2, ""))
			h.stop("ben", f("Show", 1, 3, ""), 40)
			for i := 1; i <= 3; i++ {
				h.move(f("Show", 1, i, ""), f("Show", 2, i, ""))
				h.film(f("Show", 1, i, ""), fmt.Sprint("really 1x", i))
			}
			h.look()
			h.shows("Show 1x1; Show 1x2; Show 1x3; Show 2x1; Show 2x2; Show 2x3")
			h.marked(map[string]string{"ann " + f("Show", 2, 1, ""): "watched", "ann " + f("Show", 2, 2, ""): "watched", "ben " + f("Show", 2, 3, ""): "at 40",
				"ann " + f("Show", 1, 1, ""): "", "ann " + f("Show", 1, 2, ""): "", "ben " + f("Show", 1, 3, ""): ""})
		}},
		{"B it was another show of a like name, the right one is put in its place", films, func(h *house) {
			for i := 1; i <= 3; i++ {
				h.film(f("Office", 1, i, ""), fmt.Sprint("really US 1x", i))
			}
			h.look()
			h.watch("ann", f("Office", 1, 1, ""))
			h.stop("ben", f("Office", 1, 3, ""), 40)
			for i := 1; i <= 3; i++ {
				h.move(f("Office", 1, i, ""), f("Office US", 1, i, ""))
				h.film(f("Office", 1, i, ""), fmt.Sprint("really UK 1x", i))
			}
			h.look()
			h.shows("Office 1x1; Office 1x2; Office 1x3; Office US 1x1; Office US 1x2; Office US 1x3")
			h.marked(map[string]string{"ann " + f("Office US", 1, 1, ""): "watched", "ben " + f("Office US", 1, 3, ""): "at 40",
				"ann " + f("Office", 1, 1, ""): "", "ben " + f("Office", 1, 3, ""): ""})
		}},
		{"C season 1 is deleted and the others move up, all at once", films, func(h *house) {
			for s := 1; s <= 3; s++ {
				for i := 1; i <= 3; i++ {
					h.film(flat("Show", s, i), fmt.Sprintf("ep %dx%d", s, i))
				}
			}
			h.look()
			h.watch("ann", flat("Show", 1, 1))
			h.watch("ann", flat("Show", 1, 2))
			h.watch("ben", flat("Show", 3, 1))
			for i := 1; i <= 3; i++ {
				h.remove(flat("Show", 1, i))
				h.move(flat("Show", 2, i), flat("Show", 1, i))
				h.move(flat("Show", 3, i), flat("Show", 2, i))
			}
			h.look()
			h.shows("Show 1x1; Show 1x2; Show 1x3; Show 2x1; Show 2x2; Show 2x3")
			h.marked(map[string]string{"ann " + flat("Show", 1, 1): "", "ann " + flat("Show", 1, 2): "", "ben " + flat("Show", 2, 1): "watched", "ben " + flat("Show", 1, 1): ""})
		}},
		{"D season 1 is deleted, a look, then the others move up", films, func(h *house) {
			for s := 1; s <= 3; s++ {
				for i := 1; i <= 3; i++ {
					h.film(flat("Show", s, i), fmt.Sprintf("ep %dx%d", s, i))
				}
			}
			h.look()
			h.watch("ann", flat("Show", 1, 1))
			h.watch("ann", flat("Show", 1, 2))
			h.watch("ben", flat("Show", 3, 1))
			for i := 1; i <= 3; i++ {
				h.remove(flat("Show", 1, i))
			}
			h.look()
			for i := 1; i <= 3; i++ {
				h.move(flat("Show", 2, i), flat("Show", 1, i))
				h.move(flat("Show", 3, i), flat("Show", 2, i))
			}
			h.look()
			h.marked(map[string]string{"ann " + flat("Show", 1, 1): "", "ann " + flat("Show", 1, 2): "", "ben " + flat("Show", 2, 1): "watched", "ben " + flat("Show", 1, 1): ""})
		}},
		{"E all seasons one up, a new first season comes, all at once", films, func(h *house) {
			for s := 1; s <= 2; s++ {
				for i := 1; i <= 3; i++ {
					h.film(flat("Show", s, i), fmt.Sprintf("ep %dx%d", s+1, i))
				}
			}
			h.look()
			h.watch("ann", flat("Show", 1, 1))
			h.watch("ben", flat("Show", 2, 2))
			for i := 1; i <= 3; i++ {
				h.move(flat("Show", 2, i), flat("Show", 3, i))
				h.move(flat("Show", 1, i), flat("Show", 2, i))
				h.film(flat("Show", 1, i), fmt.Sprintf("ep 1x%d", i))
			}
			h.look()
			h.shows("Show 1x1; Show 1x2; Show 1x3; Show 2x1; Show 2x2; Show 2x3; Show 3x1; Show 3x2; Show 3x3")
			h.marked(map[string]string{"ann " + flat("Show", 1, 1): "", "ann " + flat("Show", 2, 1): "watched", "ben " + flat("Show", 3, 2): "watched", "ben " + flat("Show", 2, 2): "", "ben " + flat("Show", 1, 2): ""})
		}},
		{"F an episode was really a film, the right episode is put in its place", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "really a film")
			h.film("Films/Show S01E02.mkv", "two")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.move("Films/Show S01E01.mkv", "Films/The Show Movie (2004).mkv")
			h.film("Films/Show S01E01.mkv", "really one")
			h.look()
			h.marked(map[string]string{"ann Films/The Show Movie (2004).mkv": "watched", "ann Films/Show S01E01.mkv": ""})
		}},
		{"G both qualities of 2 deleted, only 2 was watched, the rest moves up", films, func(h *house) {
			file := func(n int, copy string) string { return fmt.Sprintf("Films/Show/Show S01E%02d %s.mkv", n, copy) }
			for i := 1; i <= 5; i++ {
				h.film(file(i, "720p"), fmt.Sprint("small ", i))
				h.film(file(i, "1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			h.watch("ann", file(2, "720p"))
			h.watch("ben", file(5, "720p"))
			for _, copy := range []string{"720p", "1080p"} {
				h.remove(file(2, copy))
				for i := 3; i <= 5; i++ {
					h.move(file(i, copy), file(i-1, copy))
				}
			}
			h.look()
			h.shows("Show 1x1 [2]; Show 1x2 [2]; Show 1x3 [2]; Show 1x4 [2]")
			h.marked(map[string]string{"ann " + file(2, "720p"): "", "ann " + file(2, "1080p"): "", "ann " + file(1, "1080p"): "", "ben " + file(4, "1080p"): "watched", "ben " + file(3, "1080p"): ""})
		}},
		{"H seasons in two qualities, first deleted, the others move up", films, func(h *house) {
			for s := 1; s <= 3; s++ {
				for i := 1; i <= 2; i++ {
					h.film(f("Show", s, i, " 720p"), fmt.Sprintf("small %dx%d", s, i))
					h.film(f("Show", s, i, " 1080p"), fmt.Sprintf("large %dx%d", s, i))
				}
			}
			h.look()
			h.watch("ann", f("Show", 1, 1, " 720p"))
			h.watch("ben", f("Show", 3, 1, " 720p"))
			for i := 1; i <= 2; i++ {
				for _, c := range []string{" 720p", " 1080p"} {
					h.remove(f("Show", 1, i, c))
					h.move(f("Show", 2, i, c), f("Show", 1, i, c))
					h.move(f("Show", 3, i, c), f("Show", 2, i, c))
				}
			}
			h.look()
			h.shows("Show 1x1 [2]; Show 1x2 [2]; Show 2x1 [2]; Show 2x2 [2]")
			h.marked(map[string]string{"ann " + f("Show", 1, 1, " 720p"): "", "ben " + f("Show", 2, 1, " 1080p"): "watched", "ben " + f("Show", 1, 1, " 1080p"): ""})
		}},
	} {
		for _, prints := range []bool{true, false} {
			name := s.name
			if !prints {
				name += " (right away)"
			}
			t.Run(name, func(t *testing.T) {
				h := newHouse(t, s.folders...)
				h.prints = prints
				s.tell(h)
			})
		}
	}
}
