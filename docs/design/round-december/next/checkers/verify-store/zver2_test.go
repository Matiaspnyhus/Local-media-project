package library

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The look fails for good: does it go on, and is anything new found?
func TestVerLookFails(t *testing.T) {
	h := newHouse(t, "Films")
	f := func(n int, q string) string { return fmt.Sprintf("Films/Show/Season 1/Show S01E%02d%s.mkv", n, q) }
	for i := 1; i <= 4; i++ {
		h.film(f(i, " 720p"), fmt.Sprint("small ", i))
		h.film(f(i, " 1080p"), fmt.Sprint("large ", i))
	}
	h.look()
	h.watch("ann", f(1, " 720p"))
	h.remove(f(2, " 720p"))
	h.remove(f(2, " 1080p"))
	for i := 3; i <= 4; i++ {
		h.move(f(i, " 720p"), f(i-1, " 720p"))
		h.move(f(i, " 1080p"), f(i-1, " 1080p"))
	}
	h.film("Films/Brand New (2020).mkv", "new film")
	for i := range 4 {
		res, err := Look(context.Background(), h.d, h.libs["Films"])
		t.Logf("look %d: %+v, error: %v", i+1, res, err)
		if err != nil {
			t.Errorf("look %d failed: %v", i+1, err)
		}
	}
	t.Logf("the shelf: %s", h.shelf())
	if !strings.Contains(h.shelf(), "Brand New") {
		t.Error("the new film is not in the library")
	}
}

// Random seasons in two qualities, in one or two library folders.
func TestVerTwoQualities(t *testing.T) {
	runs, _ := strconv.Atoi(os.Getenv("LM_SEEDS"))
	first, _ := strconv.Atoi(os.Getenv("LM_FIRST_SEED"))
	errs, losts := 0, 0
	for seed := first; seed < first+max(runs, 1); seed++ {
		e, lost := verSeason(t, uint64(seed))
		if e != nil {
			errs++
			if errs < 4 {
				t.Errorf("seed %d: a look failed: %v", seed, e)
			}
		}
		if lost != "" {
			losts++
			if losts < 4 {
				t.Errorf("seed %d: lost:\n%s", seed, lost)
			}
		}
	}
	t.Logf("%d seeds from %d: a look failed in %d, a mark was lost in %d", runs, first, errs, losts)
}

func verSeason(t *testing.T, seed uint64) (error, string) {
	r := rand.New(rand.NewPCG(seed, 77))
	h := newHouse(t, "Films", "More")
	h.prints = seed%3 != 0
	type file struct{ q, content, folder string }
	two := r.IntN(2) == 0
	season := map[string]map[int]*file{"720p": {}, "1080p": {}} // by quality and number
	path := func(f *file, n int) string { return fmt.Sprintf("%s/Show/Season 1/Show S01E%02d %s.mkv", f.folder, n, f.q) }
	var story []string
	did := func(s string, a ...any) { story = append(story, fmt.Sprintf(s, a...)) }
	h.film("Films/x (1999).mkv", "x")
	h.film("More/y (1998).mkv", "y")
	n, made := 4+r.IntN(3), 0
	fresh := func(q string, i int) {
		made++
		f := &file{q: q, content: fmt.Sprint(q, " content ", made), folder: "Films"}
		if two && q == "1080p" {
			f.folder = "More"
		}
		season[q][i] = f
		h.film(path(f, i), f.content)
	}
	for i := 1; i <= n; i++ {
		fresh("720p", i)
		fresh("1080p", i)
	}
	look := func() error {
		for range 2 {
			for _, name := range []string{"Films", "More"} {
				if _, err := Look(context.Background(), h.d, h.libs[name]); err != nil {
					return err
				}
				if h.prints {
					PrintPending(context.Background(), h.d, never)
				}
			}
		}
		return nil
	}
	if err := look(); err != nil {
		return err, ""
	}
	marks := func() map[*file][2]string {
		out := map[*file][2]string{}
		for _, q := range []string{"720p", "1080p"} {
			for i, f := range season[q] {
				out[f] = [2]string{h.mark("ann", path(f, i)), h.mark("ben", path(f, i))}
			}
		}
		return out
	}
	for range 3 + r.IntN(4) {
		for range r.IntN(3) {
			q := []string{"720p", "1080p"}[r.IntN(2)]
			i := 1 + r.IntN(n)
			if f := season[q][i]; f != nil {
				if r.IntN(2) == 0 {
					h.watch("ann", path(f, i))
					did("ann watches %s", path(f, i))
				} else {
					h.stop("ben", path(f, i), int64(10+r.IntN(70)))
					did("ben stops in %s", path(f, i))
				}
			}
		}
		before := marks()
		for range 1 + r.IntN(3) {
			qs := [][]string{{"720p"}, {"1080p"}, {"720p", "1080p"}, {"720p", "1080p"}}[r.IntN(4)]
			i := 1 + r.IntN(n)
			switch r.IntN(4) {
			case 0: // one is deleted, the rest moves down
				for _, q := range qs {
					if f := season[q][i]; f != nil {
						h.remove(path(f, i))
						delete(season[q], i)
					}
					for j := i + 1; j <= n+4; j++ {
						if f := season[q][j]; f != nil && season[q][j-1] == nil {
							h.move(path(f, j), path(f, j-1))
							season[q][j-1] = f
							delete(season[q], j)
						}
					}
				}
				did("%v: %d is deleted, the rest moves down", qs, i)
			case 1: // all from one on move up
				for _, q := range qs {
					for j := n + 4; j >= i; j-- {
						if f := season[q][j]; f != nil && season[q][j+1] == nil {
							h.move(path(f, j), path(f, j+1))
							season[q][j+1] = f
							delete(season[q], j)
						}
					}
				}
				did("%v: from %d on all move up", qs, i)
			case 2:
				for _, q := range qs {
					if season[q][i] == nil {
						fresh(q, i)
						did("%s: a new %d", q, i)
					}
				}
			case 3:
				for _, q := range qs {
					if f := season[q][i]; f != nil {
						h.remove(path(f, i))
						delete(season[q], i)
					}
				}
				did("%v: %d is deleted", qs, i)
			}
		}
		did("look")
		if err := look(); err != nil {
			return fmt.Errorf("%w\n%s", err, strings.Join(story, "\n")), ""
		}
		var bad []string
		for f, now := range marks() {
			was, known := before[f]
			if !known {
				continue
			}
			for u := range 2 {
				if was[u] != "" && now[u] == "" || strings.Contains(was[u], "watched") && !strings.Contains(now[u], "watched") {
					bad = append(bad, fmt.Sprintf("%s %s: %q, was %q", f.q, f.content, now[u], was[u]))
				}
			}
		}
		if len(bad) > 0 {
			slices.Sort(bad)
			return nil, strings.Join(bad, "\n") + "\n(prints " + fmt.Sprint(h.prints) + ")\n" + strings.Join(story, "\n")
		}
	}
	return nil, ""
}
