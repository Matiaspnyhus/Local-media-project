package library

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Whole seasons, titles and qualities are renumbered, deleted and put back at
// random. No look may fail, and a file that was marked stays marked.
func TestLCSeasonsAtRandom(t *testing.T) {
	runs, _ := strconv.Atoi(os.Getenv("LC_RUNS"))
	if runs == 0 {
		runs = 60
	}
	bad := 0
	for seed := range runs {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewPCG(uint64(seed), 99))
			h := newHouse(t, "Films", "More")
			h.prints = r.IntN(3) > 0
			type key struct {
				lib, show string
				s, e      int
				q         string
			}
			name := func(k key) string {
				return fmt.Sprintf("%s/%s/Season %d/%s S%02dE%02d %s.mkv", k.lib, k.show, k.s, k.show, k.s, k.e, k.q)
			}
			files := map[key]string{}
			marked := map[string]bool{}
			n := 0
			var story []string
			did := func(f string, a ...any) { story = append(story, fmt.Sprintf(f, a...)) }
			fresh := func(k key) {
				n++
				files[k] = fmt.Sprint("content ", n)
				h.film(name(k), files[k])
			}
			keys := func() []key {
				return slices.SortedFunc(maps.Keys(files), func(a, b key) int { return strings.Compare(name(a), name(b)) })
			}
			for s := 1; s <= 3; s++ {
				for e := 1; e <= 3; e++ {
					for _, q := range []string{"720p", "1080p"} {
						if r.IntN(5) > 0 {
							fresh(key{"Films", "Show", s, e, q})
						}
					}
				}
			}
			// change moves files by a rule, all at once.
			change := func(what string, rule func(k key) (key, bool)) {
				next := map[key]string{}
				from := map[key]key{}
				for _, k := range keys() {
					to, keep := rule(k)
					if !keep {
						h.remove(name(k))
						continue
					}
					if _, taken := next[to]; taken {
						h.remove(name(k))
						continue
					}
					next[to], from[to] = files[k], k
				}
				i := 0
				for to, k := range from {
					if to != k {
						i++
						h.move(name(k), fmt.Sprint("tmp/", i))
						from[to] = key{q: fmt.Sprint(i), s: -1}
					}
				}
				for to, k := range from {
					if k.s == -1 {
						h.move("tmp/"+k.q, name(to))
					}
				}
				files = next
				did("%s", what)
			}
			look := func() {
				switch r.IntN(4) {
				case 0:
					h.look("Films")
					did("look Films")
				case 1:
					h.look("More")
					did("look More")
				default:
					h.look()
					did("look")
				}
			}
			h.look()
			for range 14 {
				switch r.IntN(9) {
				case 0, 1:
					h.look()
					h.look()
					all := keys()
					if len(all) == 0 {
						continue
					}
					k := all[r.IntN(len(all))]
					h.watch("ann", name(k))
					marked[files[k]] = true
					did("watch %s (%s)", name(k), files[k])
				case 2:
					e, s := 1+r.IntN(3), 1+r.IntN(3)
					change(fmt.Sprintf("episode %dx%d deleted, the rest moves up", s, e), func(k key) (key, bool) {
						if k.s == s && k.e == e {
							return k, false
						}
						if k.s == s && k.e > e {
							k.e--
						}
						return k, true
					})
				case 3:
					s := 1 + r.IntN(3)
					change(fmt.Sprintf("season %d deleted, the rest moves up", s), func(k key) (key, bool) {
						if k.s == s {
							return k, false
						}
						if k.s > s {
							k.s--
						}
						return k, true
					})
				case 4:
					change("all seasons one down", func(k key) (key, bool) { k.s++; return k, true })
				case 5:
					a, b := []string{"Show", "Show US"}[r.IntN(2)], []string{"Show", "Show US", "Third"}[r.IntN(3)]
					q := []string{"720p", "1080p", ""}[r.IntN(3)]
					change(fmt.Sprintf("%s %s is called %s", a, q, b), func(k key) (key, bool) {
						if k.show == a && (q == "" || k.q == q) {
							k.show = b
						}
						return k, true
					})
				case 6:
					q := []string{"720p", "1080p"}[r.IntN(2)]
					l := []string{"Films", "More"}[r.IntN(2)]
					change("all "+q+" to "+l, func(k key) (key, bool) {
						if k.q == q {
							k.lib = l
						}
						return k, true
					})
				case 7:
					q := []string{"720p", "1080p"}[r.IntN(2)]
					change("all "+q+" one number on", func(k key) (key, bool) {
						if k.q == q {
							k.e++
						}
						return k, true
					})
				}
				if r.IntN(2) == 0 {
					for range 1 + r.IntN(4) {
						k := key{[]string{"Films", "More"}[r.IntN(2)], []string{"Show", "Show US"}[r.IntN(2)], 1 + r.IntN(3), 1 + r.IntN(4), []string{"720p", "1080p"}[r.IntN(2)]}
						if _, there := files[k]; !there {
							fresh(k)
							did("new %s (%s)", name(k), files[k])
						}
					}
				}
				look()
				if t.Failed() {
					t.Fatalf("%s", strings.Join(story, "\n"))
				}
			}
			h.look()
			h.look()
			for _, k := range keys() {
				if marked[files[k]] && h.mark("ann", name(k)) != "watched" {
					bad++
					t.Errorf("LOST: %s (%s)", name(k), files[k])
				}
			}
			if t.Failed() {
				t.Logf("prints %v\n%s", h.prints, strings.Join(story, "\n"))
			}
		})
	}
	t.Logf("%d lost", bad)
}

// The old copies have no year in their names, and the look-up took them for the
// older show of that name. The better ones, on the new drive, have the year.
func TestLCYearFromTheLookUp(t *testing.T) {
	h := newHouse(t, "Films", "More")
	h.film("Films/Star Watch/Season 1/Star Watch S01E01.mkv", "one")
	h.film("Films/Rest (1999).mkv", "rest")
	h.film("More/Other (1998).mkv", "other")
	h.look()
	h.watch("ann", "Films/Star Watch/Season 1/Star Watch S01E01.mkv")
	h.d.Exec(`UPDATE items SET year=1978, name_source='tmdb', tmdb_id=5, lookup_state=1 WHERE kind='show'`)
	h.film("More/Star Watch (2003)/Season 1/Star Watch (2003) S01E01 1080p.mkv", "one, better")
	h.look()
	h.remove("Films/Star Watch/Season 1/Star Watch S01E01.mkv")
	h.look()
	h.marked(map[string]string{"ann More/Star Watch (2003)/Season 1/Star Watch (2003) S01E01 1080p.mkv": "watched"})
}
