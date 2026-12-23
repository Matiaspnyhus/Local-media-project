package library

import (
	"fmt"
	"strings"
	"testing"
)

// Stories of the second check of the store.
func TestVer(t *testing.T) {
	type story struct {
		name    string
		folders []string
		tell    func(h *house, between func())
	}
	films, both := []string{"Films"}, []string{"Films", "More"}
	ep := func(root, show string, n int, q string) string {
		return fmt.Sprintf("%s/%s/Season 1/%s S01E%02d%s.mkv", root, show, show, n, q)
	}
	for _, s := range []story{
		{"better copies of a show come under another title, the old ones are deleted, then the show is renamed", films, func(h *house, between func()) {
			for i := 1; i <= 4; i++ {
				h.film(ep("Films", "Good Show", i, " 720p"), fmt.Sprint("small ", i))
			}
			h.look()
			h.watch("ann", ep("Films", "Good Show", 1, " 720p"))
			h.watch("ann", ep("Films", "Good Show", 2, " 720p"))
			h.stop("ben", ep("Films", "Good Show", 3, " 720p"), 40)
			for i := 1; i <= 4; i++ {
				h.film(ep("Films", "Good Show US", i, " 1080p"), fmt.Sprint("large ", i))
			}
			between()
			for i := 1; i <= 4; i++ {
				h.remove(ep("Films", "Good Show", i, " 720p"))
			}
			h.look()
			for i := 1; i <= 4; i++ {
				h.move(ep("Films", "Good Show US", i, " 1080p"), ep("Films", "Good Show", i, " 1080p"))
			}
			h.look()
			h.look()
			h.shows("Good Show 1x1; Good Show 1x2; Good Show 1x3; Good Show 1x4")
			h.marked(map[string]string{"ann " + ep("Films", "Good Show", 1, " 1080p"): "watched", "ann " + ep("Films", "Good Show", 2, " 1080p"): "watched", "ben " + ep("Films", "Good Show", 3, " 1080p"): "at 40", "ann " + ep("Films", "Good Show", 4, " 1080p"): ""})
		}},
		{"the same, renamed and deleted before one look", films, func(h *house, between func()) {
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Good Show", i, " 720p"), fmt.Sprint("small ", i))
			}
			h.look()
			h.watch("ann", ep("Films", "Good Show", 1, " 720p"))
			h.stop("ben", ep("Films", "Good Show", 3, " 720p"), 40)
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Good Show US", i, " 1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			for i := 1; i <= 3; i++ {
				h.remove(ep("Films", "Good Show", i, " 720p"))
				h.move(ep("Films", "Good Show US", i, " 1080p"), ep("Films", "Good Show", i, " 1080p"))
			}
			h.look()
			h.look()
			h.marked(map[string]string{"ann " + ep("Films", "Good Show", 1, " 1080p"): "watched", "ben " + ep("Films", "Good Show", 3, " 1080p"): "at 40", "ann " + ep("Films", "Good Show", 2, " 1080p"): ""})
		}},
		{"the same for one episode with a wrong season", films, func(h *house, between func()) {
			h.film("Films/Show S01E05 720p.mkv", "small")
			h.look()
			h.watch("ann", "Films/Show S01E05 720p.mkv")
			h.film("Films/Show S10E05 1080p.mkv", "large")
			between()
			h.remove("Films/Show S01E05 720p.mkv")
			h.look()
			h.move("Films/Show S10E05 1080p.mkv", "Films/Show S01E05 1080p.mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Show S01E05 1080p.mkv": "watched"})
		}},
		{"a season in two qualities loses an episode and is renumbered", films, func(h *house, between func()) {
			for i := 1; i <= 6; i++ {
				h.film(ep("Films", "Show", i, " 720p"), fmt.Sprint("small ", i))
				h.film(ep("Films", "Show", i, " 1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			for i := 1; i <= 3; i++ {
				h.watch("ann", ep("Films", "Show", i, " 720p"))
			}
			h.stop("ben", ep("Films", "Show", 4, " 1080p"), 50)
			h.watch("ben", ep("Films", "Show", 2, " 1080p"))
			h.remove(ep("Films", "Show", 2, " 720p"))
			h.remove(ep("Films", "Show", 2, " 1080p"))
			between()
			for i := 3; i <= 6; i++ {
				h.move(ep("Films", "Show", i, " 720p"), ep("Films", "Show", i-1, " 720p"))
				h.move(ep("Films", "Show", i, " 1080p"), ep("Films", "Show", i-1, " 1080p"))
			}
			h.look()
			h.look()
			h.shows("Show 1x1 [2]; Show 1x2 [2]; Show 1x3 [2]; Show 1x4 [2]; Show 1x5 [2]")
			for i, want := range []string{"watched", "watched", "", "", ""} {
				h.marked(map[string]string{"ann " + ep("Films", "Show", i+1, " 720p"): want, "ann " + ep("Films", "Show", i+1, " 1080p"): want})
			}
			for i, want := range []string{"", "", "at 50", "", ""} {
				h.marked(map[string]string{"ben " + ep("Films", "Show", i+1, " 720p"): want, "ben " + ep("Films", "Show", i+1, " 1080p"): want})
			}
		}},
		{"a season with one quality on each drive is renumbered on both", both, func(h *house, between func()) {
			for i := 1; i <= 5; i++ {
				h.film(ep("Films", "Show", i, " 720p"), fmt.Sprint("small ", i))
			}
			h.look()
			h.watch("ann", ep("Films", "Show", 1, " 720p"))
			h.stop("ben", ep("Films", "Show", 3, " 720p"), 30)
			for i := 1; i <= 5; i++ {
				h.film(ep("More", "Show", i, " 1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			h.marked(map[string]string{"ann " + ep("More", "Show", 1, " 1080p"): "watched", "ben " + ep("More", "Show", 3, " 1080p"): "at 30", "ann " + ep("More", "Show", 2, " 1080p"): ""})
			for i := 5; i >= 1; i-- {
				h.move(ep("Films", "Show", i, " 720p"), ep("Films", "Show", i+1, " 720p"))
				if i == 3 {
					between()
				}
			}
			for i := 5; i >= 1; i-- {
				h.move(ep("More", "Show", i, " 1080p"), ep("More", "Show", i+1, " 1080p"))
				if i == 3 {
					between()
				}
			}
			h.look()
			h.look()
			for i := 2; i <= 6; i++ {
				ann, ben := map[int]string{2: "watched"}[i], map[int]string{4: "at 30"}[i]
				h.marked(map[string]string{"ann " + ep("Films", "Show", i, " 720p"): ann, "ann " + ep("More", "Show", i, " 1080p"): ann, "ben " + ep("Films", "Show", i, " 720p"): ben, "ben " + ep("More", "Show", i, " 1080p"): ben})
			}
		}},
		{"two drives are put together on the first, each with marks of its own", both, func(h *house, between func()) {
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Show", i, " 720p"), fmt.Sprint("small ", i))
				h.film(ep("More", "Show", i, " 1080p"), fmt.Sprint("large ", i))
			}
			h.film("Films/Film (2001) 720p.mkv", "film small")
			h.film("More/Film (2001) 1080p.mkv", "film large")
			h.film("More/Stays (1990).mkv", "stays")
			h.look()
			h.watch("ann", ep("Films", "Show", 1, " 720p"))
			h.watch("ben", ep("More", "Show", 2, " 1080p"))
			h.stop("ann", "More/Film (2001) 1080p.mkv", 33)
			h.watch("ben", "Films/Film (2001) 720p.mkv")
			for i := 1; i <= 3; i++ {
				h.move(ep("More", "Show", i, " 1080p"), ep("Films", "Show", i, " 1080p"))
				if i == 2 {
					between()
				}
			}
			h.move("More/Film (2001) 1080p.mkv", "Films/Film (2001) 1080p.mkv")
			h.look()
			h.look()
			h.shows("Film (2001) [2]; Stays (1990); Show 1x1 [2]; Show 1x2 [2]; Show 1x3 [2]")
			h.marked(map[string]string{"ann " + ep("Films", "Show", 1, " 1080p"): "watched", "ben " + ep("Films", "Show", 2, " 720p"): "watched", "ann " + ep("Films", "Show", 3, " 1080p"): "", "ben " + ep("Films", "Show", 1, " 1080p"): "",
				"ann Films/Film (2001) 720p.mkv": "at 33", "ben Films/Film (2001) 1080p.mkv": "watched"})
		}},
		{"a film is replaced on the other drive, the old one goes first", both, func(h *house, between func()) {
			h.film("Films/Film (2001) 720p.mkv", "small")
			h.film("Films/x (1999).mkv", "x")
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", "Films/Film (2001) 720p.mkv")
			h.stop("ben", "Films/Film (2001) 720p.mkv", 20)
			h.remove("Films/Film (2001) 720p.mkv")
			between()
			h.film("More/Film (2001) 1080p.mkv", "large")
			h.look()
			h.marked(map[string]string{"ann More/Film (2001) 1080p.mkv": "watched", "ben More/Film (2001) 1080p.mkv": "at 20"})
		}},
		{"a film is replaced on the first drive", both, func(h *house, between func()) {
			h.film("More/Film (2001) 720p.mkv", "small")
			h.film("Films/x (1999).mkv", "x")
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", "More/Film (2001) 720p.mkv")
			h.stop("ben", "More/Film (2001) 720p.mkv", 20)
			h.film("Films/Film (2001) 1080p.mkv", "large")
			between()
			h.remove("More/Film (2001) 720p.mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Film (2001) 1080p.mkv": "watched", "ben Films/Film (2001) 1080p.mkv": "at 20"})
		}},
		{"two shows of one title and different years on two drives", both, func(h *house, between func()) {
			for i := 1; i <= 2; i++ {
				h.film(fmt.Sprintf("Films/Star Watch (1978)/Season 1/Star Watch (1978) S01E%02d.mkv", i), fmt.Sprint("old ", i))
			}
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", "Films/Star Watch (1978)/Season 1/Star Watch (1978) S01E01.mkv")
			for i := 1; i <= 2; i++ {
				h.film(fmt.Sprintf("More/Star Watch (2003)/Season 1/Star Watch (2003) S01E%02d.mkv", i), fmt.Sprint("new ", i))
			}
			h.look()
			h.marked(map[string]string{"ann More/Star Watch (2003)/Season 1/Star Watch (2003) S01E01.mkv": ""})
		}},
		{"home videos with a year and the same name in two folders", both, func(h *house, between func()) {
			h.film("Films/Summer 2019/Summer 2019.mp4", "mother's")
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", "Films/Summer 2019/Summer 2019.mp4")
			h.film("More/Summer 2019/Summer 2019.mp4", "father's")
			h.film("Films/title_t00.mkv", "disc 1")
			h.look()
			h.watch("ann", "Films/title_t00.mkv")
			h.film("More/title_t00.mkv", "disc 2")
			h.look()
			h.marked(map[string]string{"ann More/title_t00.mkv": "", "ann More/Summer 2019/Summer 2019.mp4": ""})
		}},
		{"a deleted episode comes back after its number went to another", films, func(h *house, between func()) {
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Show", i, ""), fmt.Sprint("content ", i))
			}
			h.look()
			h.watch("ann", ep("Films", "Show", 1, ""))
			h.move(ep("Films", "Show", 1, ""), "bin.mkv")
			between()
			h.move(ep("Films", "Show", 2, ""), ep("Films", "Show", 1, ""))
			h.move(ep("Films", "Show", 3, ""), ep("Films", "Show", 2, ""))
			h.look()
			h.marked(map[string]string{"ann " + ep("Films", "Show", 1, ""): "", "ann " + ep("Films", "Show", 2, ""): ""})
			h.move(ep("Films", "Show", 2, ""), ep("Films", "Show", 3, ""))
			between()
			h.move(ep("Films", "Show", 1, ""), ep("Films", "Show", 2, ""))
			between()
			h.move("bin.mkv", ep("Films", "Show", 1, ""))
			h.look()
			h.look()
			h.marked(map[string]string{"ann " + ep("Films", "Show", 1, ""): "watched", "ann " + ep("Films", "Show", 2, ""): "", "ann " + ep("Films", "Show", 3, ""): ""})
		}},
		{"an episode known longer takes the number of one that is there on a drive that is away", both, func(h *house, between func()) {
			h.film("More/Show S01E01.mkv", "one")
			h.film("More/y (1998).mkv", "y")
			h.film("Films/Show S01E02.mkv", "two")
			h.film("Films/x (1999).mkv", "x")
			h.look()
			h.watch("ann", "More/Show S01E01.mkv")
			h.move("More", "drawer")
			h.look()
			h.move("Films/Show S01E02.mkv", "Films/Show S01E01.mkv")
			h.look()
			h.move("drawer", "More")
			h.look()
			h.marked(map[string]string{"ann More/Show S01E01.mkv": "watched", "ann Films/Show S01E01.mkv": ""})
		}},
	} {
		for _, mode := range []string{"", " (a look in between)", " (no fingerprints)"} {
			t.Run(strings.ReplaceAll(s.name+mode, " ", "_"), func(t *testing.T) {
				h := newHouse(t, s.folders...)
				h.prints = mode != " (no fingerprints)"
				s.tell(h, func() {
					if mode == " (a look in between)" {
						h.look()
					}
				})
			})
		}
	}
}
