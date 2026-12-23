package library

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Seasons that are renumbered, thinned out, added to and moved about, again
// and again, with looks in between. Each episode has a content of its own.
func TestChkSeasons(t *testing.T) {
	runs := 60
	if n, err := strconv.Atoi(os.Getenv("LM_SEEDS")); err == nil {
		runs = n
	}
	first, _ := strconv.Atoi(os.Getenv("LM_FIRST_SEED"))
	bad := 0
	for seed := first; seed < first+runs; seed++ {
		if !t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) { chkSeason(t, uint64(seed)) }) {
			if bad++; bad > 2 {
				return
			}
		}
	}
}

func chkSeason(t *testing.T, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 11))
	h := newHouse(t, "Films", "More")
	h.prints = seed%2 == 0
	var story []string
	did := func(f string, a ...any) { story = append(story, fmt.Sprintf(f, a...)) }
	type ep struct {
		content string
		ann     string // "" or "watched" or "at N"
		sure    bool
		seen    bool
	}
	where := "Films/Show/Season 1"
	style := 0
	name := func(n int) string {
		return where + "/" + []string{"Show S01E%02d.mkv", "Show - 1x%02d.mkv", "Show S01E%02d Title.mkv"}[style]
	}
	pathOf := func(n int) string { return fmt.Sprintf(name(n), n) }
	season := map[int]*ep{}
	count := 0
	newOne := func() *ep { count++; return &ep{content: fmt.Sprint("content ", count), sure: true} }
	h.film("Films/x (1999).mkv", "x")
	h.film("More/y (1998).mkv", "y")
	n := 4 + r.IntN(4)
	for i := 1; i <= n; i++ {
		season[i] = newOne()
		h.film(pathOf(i), season[i].content)
	}
	check := func() {
		t.Helper()
		for i, e := range season {
			got := h.mark("ann", pathOf(i))
			if os.Getenv("LM_HEAL") != "" && e.sure && got != e.ann {
				for range 2 { // the background work, and the looks that follow
					PrintPending(t.Context(), h.d, never)
					h.look()
				}
				got = h.mark("ann", pathOf(i))
			}
			lost := strings.Contains(e.ann, "watched") && !strings.Contains(got, "watched") || strings.Contains(e.ann, "at ") && got == ""
			if e.sure && got != e.ann && (lost || os.Getenv("LM_EXTRA") != "") {
				t.Errorf("%s (%s) is %q, want %q", pathOf(i), e.content, got, e.ann)
			}
			e.ann, e.sure, e.seen = got, true, true
		}
		if got := h.shelf(); os.Getenv("LM_HEAL") == "" && strings.Count(got, "Show 1x") != len(season) {
			t.Errorf("the shelf is %s, and there are %d episodes", got, len(season))
		}
		if t.Failed() {
			t.Fatalf("seed %d (prints %v)\n%s", seed, h.prints, strings.Join(story, "\n"))
		}
	}
	look := func() {
		if os.Getenv("LM_DUMP") != "" {
			chkDump(t, h, "BEFORE")
			for i, e := range season {
				t.Logf("on the disc: %s = %s", pathOf(i), e.content)
			}
		}
		did("look %+v", h.look())
		if os.Getenv("LM_DUMP") != "" {
			chkDump(t, h, "AFTER")
		}
		if r.IntN(3) > 0 {
			did("look %+v", h.look())
		} else {
			h.look()
		}
		check()
	}
	look()
	free := func() []int {
		var k []int
		for i := range season {
			k = append(k, i)
		}
		slices.Sort(k)
		return k
	}
	removed := 0
	freed := map[string]bool{} // paths whose last content is gone, since the last look
	shift := func(from, by int) {
		k := free()
		if by > 0 {
			slices.Reverse(k)
		}
		for _, i := range k {
			if i >= from {
				if season[i+by] != nil {
					panic("taken")
				}
				a, b := pathOf(i), pathOf(i+by)
				h.move(a, b)
				season[i+by] = season[i]
				delete(season, i)
			}
		}
	}
	for step := 0; step < 25; step++ {
		k := free()
		switch c := r.IntN(100); {
		case c < 20 && len(k) > 0: // watch something
			i := k[r.IntN(len(k))]
			if !season[i].seen {
				continue
			}
			look()
			if r.IntN(2) == 0 {
				h.watch("ann", pathOf(i))
			} else {
				h.stop("ann", pathOf(i), int64(5+r.IntN(80)))
			}
			season[i].ann = h.mark("ann", pathOf(i))
			did("watch %d (%s): %s", i, season[i].content, season[i].ann)
		case c < 35: // insert one
			at := 1 + r.IntN(len(k)+1)
			if season[at] != nil {
				shift(at, 1)
			}
			e := newOne()
			if removed > 0 {
				e.sure = false // it may be a better copy of the one that had this number
			}
			season[at] = e
			h.film(pathOf(at), e.content)
			did("insert %d: %s", at, e.content)
		case c < 50 && len(k) > 3: // delete one, the others move up
			i := k[r.IntN(len(k))]
			h.remove(pathOf(i))
			removed++
			gone := season[i]
			freed[pathOf(i)] = true
			delete(season, i)
			if gone.seen {
			}
			did("delete %d (%s)", i, gone.content)
			if r.IntN(3) > 0 {
				shift(i+1, -1)
				did("and move the others up")
			}
		case c < 60 && len(k) > 1: // two exchanged
			i, j := k[r.IntN(len(k))], k[r.IntN(len(k))]
			if i == j {
				continue
			}
			h.move(pathOf(i), "tmp.mkv")
			h.move(pathOf(j), pathOf(i))
			h.move("tmp.mkv", pathOf(j))
			season[i], season[j] = season[j], season[i]
			did("exchange %d and %d", i, j)
		case c < 68 && len(k) > 0: // all by one or two
			by := 1 + r.IntN(2)
			shift(1, by)
			did("all up by %d", by)
		case c < 75: // back to 1..n
			for want, i := range k {
				if want+1 != i {
					h.move(pathOf(i), pathOf(want+1))
					season[want+1] = season[i]
					delete(season, i)
				}
			}
			did("numbered from 1")
		case c < 83: // the folder, or the way the names are written, changes
			old := map[int]string{}
			for i := range season {
				old[i] = pathOf(i)
			}
			where = []string{"Films/Show/Season 1", "Films/Show/S1", "More/Show/Season 1", "More/tv/Show/Season 01", "Films/Show (2004)/Season 1"}[r.IntN(5)]
			style = r.IntN(3)
			for i := range season {
				if old[i] != pathOf(i) {
					h.move(old[i], pathOf(i))
				}
			}
			did("now in %s, style %d", where, style)
		default:
			look()
			freed = map[string]bool{}
		}
	}
	look()
}
