package library

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestVerMore(t *testing.T) {
	type story struct {
		name    string
		folders []string
		tell    func(h *house, between func())
	}
	films, both := []string{"Films"}, []string{"Films", "More"}
	ep := func(root, show string, n int) string { return fmt.Sprintf("%s/%s/Season 1/%s S01E%02d.mkv", root, show, show, n) }
	for _, s := range []story{
		{"the renamed show lands on the very paths of the old one", films, func(h *house, between func()) {
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Good Show", i), fmt.Sprint("small ", i))
			}
			h.look()
			h.watch("ann", ep("Films", "Good Show", 1))
			h.stop("ben", ep("Films", "Good Show", 3), 40)
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Good Show US", i), fmt.Sprint("large ", i))
			}
			h.look()
			for i := 1; i <= 3; i++ {
				h.remove(ep("Films", "Good Show", i))
			}
			between()
			for i := 1; i <= 3; i++ {
				h.move(ep("Films", "Good Show US", i), ep("Films", "Good Show", i))
			}
			h.look()
			h.look()
			h.marked(map[string]string{"ann " + ep("Films", "Good Show", 1): "watched", "ben " + ep("Films", "Good Show", 3): "at 40", "ann " + ep("Films", "Good Show", 2): ""})
		}},
		{"an old drive is replaced: the season is on the new one in better copies, then the old folder is taken out", both, func(h *house, between func()) {
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Show", i), fmt.Sprint("small ", i))
			}
			h.film("Films/Film (2001).mkv", "small film")
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", ep("Films", "Show", 1))
			h.watch("ann", "Films/Film (2001).mkv")
			h.stop("ben", ep("Films", "Show", 2), 40)
			for i := 1; i <= 3; i++ {
				h.film(ep("More", "Show", i), fmt.Sprint("large ", i))
			}
			h.film("More/Film (2001).mkv", "large film")
			h.look()
			between()
			h.takeOut("Films")
			h.look()
			h.marked(map[string]string{"ann " + ep("More", "Show", 1): "watched", "ben " + ep("More", "Show", 2): "at 40", "ann More/Film (2001).mkv": "watched", "ann " + ep("More", "Show", 3): ""})
		}},
		{"the old folder is taken out first, then the better copies come", both, func(h *house, between func()) {
			h.film("Films/Film (2001).mkv", "small film")
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", "Films/Film (2001).mkv")
			h.takeOut("Films")
			between()
			h.film("More/Film (2001).mkv", "large film")
			h.look()
			h.marked(map[string]string{"ann More/Film (2001).mkv": "watched"})
		}},
		{"watched further on the old copy after the new one came, then the old one is deleted", both, func(h *house, between func()) {
			for i := 1; i <= 3; i++ {
				h.film(ep("Films", "Show", i), fmt.Sprint("small ", i))
			}
			h.film("Films/x (1999).mkv", "x")
			h.film("More/y (1998).mkv", "y")
			h.look()
			h.watch("ann", ep("Films", "Show", 1))
			for i := 1; i <= 3; i++ {
				h.film(ep("More", "Show", i), fmt.Sprint("large ", i))
			}
			h.look()
			h.watch("ann", ep("Films", "Show", 2))
			for i := 1; i <= 3; i++ {
				h.remove(ep("Films", "Show", i))
			}
			h.look()
			h.marked(map[string]string{"ann " + ep("More", "Show", 1): "watched", "ann " + ep("More", "Show", 2): "watched"})
		}},
		{"a double: the same episode twice, both deleted, the next one takes the number", films, func(h *house, between func()) {
			h.film("Films/Show S01E01.mkv", "one")
			h.film("Films/Show S01E02.mkv", "two")
			h.film("Films/Show S01E02.mp4", "two again")
			h.film("Films/Show S01E03.mkv", "three")
			h.film("Films/Show S01E04.mp4", "four")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.remove("Films/Show S01E02.mkv")
			h.remove("Films/Show S01E02.mp4")
			between()
			h.move("Films/Show S01E03.mkv", "Films/Show S01E02.mkv")
			h.move("Films/Show S01E04.mp4", "Films/Show S01E03.mp4")
			h.look()
			h.look()
			h.shows("Show 1x1; Show 1x2; Show 1x3")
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

// A film that is only a link in the library folder is inspected too.
func TestVerALinkIsInspected(t *testing.T) {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip()
	}
	h := newHouse(t, "Films")
	h.film("Films/x (1999).mkv", "x")
	os.MkdirAll(h.path("store"), 0o755)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=s=64x64:r=5:d=3", h.path("store/film.mp4")).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	if err := os.Symlink(h.path("store/film.mp4"), h.path("Films/Linked (2001).mp4")); err != nil {
		t.Fatal(err)
	}
	h.look()
	res, err := Inspect(context.Background(), h.d, ffprobe, "1")
	t.Logf("%+v %v; shelf %s", res, err, h.shelf())
	var probed int
	h.d.QueryRow(`SELECT probed FROM files WHERE rel_path='Linked (2001).mp4'`).Scan(&probed)
	if probed != 1 {
		t.Errorf("the linked film is not inspected: probed=%d", probed)
	}
}
