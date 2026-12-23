package library

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Random things are done with files, folders and drives, and looks come at
// random moments. A simple list says what must come of it: a file that was
// marked as watched is so wherever it is now, and so are its copies; and a
// film that nobody has watched is not. LM_SEEDS says how many different runs
// to make, LM_FIRST_SEED where to begin.
func TestRandomLives(t *testing.T) {
	runs := 40
	if n, err := strconv.Atoi(os.Getenv("LM_SEEDS")); err == nil {
		runs = n
	}
	first, _ := strconv.Atoi(os.Getenv("LM_FIRST_SEED"))
	for seed := first; seed < first+runs; seed++ {
		if !t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) { randomLife(t, uint64(seed)) }) {
			return
		}
	}
}

func randomLife(t *testing.T, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 7))
	h := newHouse(t, "Films", "More")
	defer func() { touch = func(string) error { return nil } }()
	type file struct {
		content string
		marked  bool // it must be shown as watched
		loose   bool // it is a copy that no look has seen yet
	}
	files := map[string]file{}
	watched := map[string]bool{} // contents that may be shown as watched
	var deleted []file           // these may come back
	var story []string
	did := func(format string, args ...any) { story = append(story, fmt.Sprintf(format, args...)) }
	number := 0
	letters := func() string {
		number++
		out := ""
		for n := number + 26; n > 0; n /= 26 {
			out = string(rune('a'+n%26)) + out
		}
		return out
	}
	name := func() string {
		folder := []string{"Films/", "Films/a/", "Films/a/b/", "More/", "More/c/"}[r.IntN(5)]
		n := letters()
		switch r.IntN(4) {
		case 0:
			return folder + "clip" + n + ".mkv"
		case 1:
			return fmt.Sprintf("%sShow %s/Show %s S01E%02d.mkv", folder, n[:1], n[:1], number)
		}
		return fmt.Sprintf("%sFilm%s (20%02d).mkv", folder, n, r.IntN(24))
	}
	isEpisode := func(p string) bool { return strings.Contains(p, "S01E") }
	pick := func() string {
		all := slices.Sorted(maps.Keys(files))
		return all[r.IntN(len(all))]
	}
	here := map[string]bool{"Films": true, "More": true} // in the library
	drives := map[string]bool{"Films": true, "More": true}
	look := func(folders ...string) {
		var on []string
		for _, f := range folders {
			if here[f] {
				on = append(on, f)
			}
		}
		if len(on) > 0 {
			did("look %v: %+v", on, h.look(on...))
		}
		for p, f := range files {
			folder, rel, _ := strings.Cut(p, "/")
			if st, err := os.Stat(h.path(p)); f.loose && err == nil && count(t, h.d, `SELECT count(*) FROM files WHERE library_id=? AND rel_path=? AND size=? AND mtime=? AND missing=0 AND away=0`,
				h.libs[folder], rel, st.Size(), st.ModTime().Unix()) > 0 {
				f.loose = false
				files[p] = f
			}
		}
	}
	// renamed is what a file is after it got this name. A copy is known for
	// what it is once a look has seen it. Before that its name decides, and
	// under the number of an episode it is that episode.
	renamed := func(f file, to string) file {
		if f.loose && isEpisode(to) {
			f.marked = false
		}
		return f
	}
	check := func() {
		t.Helper()
		touch = func(string) error { return nil }
		for _, f := range []string{"Films", "More"} {
			if !drives[f] {
				h.move("off/"+f, f)
				drives[f] = true
			}
			if !here[f] {
				h.add(f)
				here[f] = true
			}
		}
		did("all is connected again")
		look("Films", "More")
		look("Films", "More") // what was in the one may be found in the other
		if n := count(t, h.d, `SELECT count(*) FROM files WHERE missing=0 AND away=0`); n != len(files) {
			t.Errorf("%d files in the library, want %d", n, len(files))
		}
		for p, f := range files {
			if got := h.mark("ann", p) == "watched"; f.marked && !got || got && !watched[f.content] {
				t.Errorf("%s (%s): watched %v, want %v", p, f.content, got, f.marked)
			}
		}
		if t.Failed() {
			t.Fatalf("seed %d:\n%s", seed, strings.Join(story, "\n"))
		}
	}
	for range 4 {
		p, c := name(), "content "+letters()
		h.film(p, c)
		files[p] = file{content: c}
	}
	check()
	for range 60 {
		switch n := r.IntN(100); {
		case n < 12: // a new film
			p, c := name(), "content "+letters()
			if h.off(p, drives) {
				continue
			}
			h.film(p, c)
			files[p] = file{content: c}
			did("new %s: %s", p, c)
		case n < 34 && len(files) > 0: // renamed, moved
			p, q := pick(), name()
			if h.off(p, drives) || h.off(q, drives) {
				continue
			}
			h.move(p, q)
			files[q] = renamed(files[p], q)
			delete(files, p)
			did("move %s to %s", p, q)
		case n < 42 && len(files) > 0: // copied
			p, q := pick(), name()
			if h.off(p, drives) || h.off(q, drives) {
				continue
			}
			h.copy(p, q, r.IntN(2) == 0)
			files[q] = renamed(file{files[p].content, files[p].marked, true}, q)
			did("copy %s to %s", p, q)
		case n < 50 && len(files) > 3: // deleted
			p := pick()
			if h.off(p, drives) {
				continue
			}
			h.remove(p)
			deleted = append(deleted, files[p])
			delete(files, p)
			did("delete %s", p)
		case n < 56 && len(deleted) > 0: // put back
			p, i := name(), r.IntN(len(deleted))
			if h.off(p, drives) {
				continue
			}
			files[p] = renamed(deleted[i], p)
			h.film(p, files[p].content)
			deleted = slices.Delete(deleted, i, i+1)
			did("put back %s: %s", p, files[p].content)
		case n < 59 && len(files) > 0: // a better copy in its place
			p := pick()
			if h.off(p, drives) {
				continue
			}
			look("Films", "More")
			c := "content " + letters()
			h.film(p, c)
			files[p] = file{c, files[p].marked, false}
			watched[c] = true // whether it was marked by another copy of the old one is not known here
			did("better %s: %s", p, c)
			look("Films", "More")
		case n < 64 && len(files) > 1: // two names exchanged
			p, q := pick(), pick()
			if p == q || h.off(p, drives) || h.off(q, drives) {
				continue
			}
			h.move(p, "x")
			h.move(q, p)
			h.move("x", q)
			files[p], files[q] = renamed(files[q], p), renamed(files[p], q)
			for a, b := range map[string]string{p: q, q: p} {
				if f, _, _ := strings.Cut(a, "/"); !here[f] && files[b].marked {
					// While a folder is out of the library, what is put in the
					// place of a film is taken for a better copy of it.
					watched[files[a].content] = true
				}
			}
			did("exchange %s and %s", p, q)
		case n < 78 && len(files) > 0: // watched
			p := pick()
			if h.off(p, drives) {
				continue
			}
			look("Films", "More")
			if f, _, _ := strings.Cut(p, "/"); !here[f] || count(t, h.d, `SELECT count(*) FROM files WHERE library_id=? AND rel_path=? AND missing=0`, h.libs[f], strings.TrimPrefix(p, f+"/")) == 0 {
				continue
			}
			h.watch("ann", p)
			watched[files[p].content] = true
			for q, f := range files { // those that are one film with it
				folder, rel, _ := strings.Cut(q, "/")
				if count(t, h.d, `SELECT count(*) FROM files f JOIN versions v ON v.id=f.version_id WHERE f.library_id=? AND f.rel_path=? AND f.missing=0 AND v.item_id=?`, h.libs[folder], rel, h.item(p)) > 0 {
					files[q] = file{f.content, true, false}
					watched[f.content] = true
				}
			}
			did("watch %s: %s", p, files[p].content)
		case n < 84: // a look at some moment
			look([]string{"Films", "More"}[r.IntN(2)])
		case n < 90: // a drive is unplugged, or plugged in again
			f := []string{"Films", "More"}[r.IntN(2)]
			if drives[f] = !drives[f]; drives[f] {
				h.move("off/"+f, f)
			} else {
				h.move(f, "off/"+f)
			}
			did("drive %s: %v", f, drives[f])
			look(f)
		case n < 95: // some folder cannot be read for one look
			bad := []string{"Films/a", "Films/a/b", "More/c", "Films", "More"}[r.IntN(5)]
			touch = func(p string) error {
				if strings.HasPrefix(p, h.path(bad)) {
					return errors.New("input/output error")
				}
				return nil
			}
			did("%s cannot be read", bad)
			look("Films", "More")
			touch = func(string) error { return nil }
		case n < 98: // a folder is taken out of the library, and comes back
			f := []string{"Films", "More"}[r.IntN(2)]
			if !here[f] || !drives[f] {
				continue
			}
			look("Films", "More")
			if err := Remove(h.d, h.libs[f]); err != nil {
				t.Fatal(err)
			}
			h.sound()
			delete(h.libs, f)
			here[f] = false
			did("take %s out", f)
			if r.IntN(2) == 0 {
				h.add(f)
				here[f] = true
				did("put it back in")
			}
		default:
			check()
		}
		if t.Failed() {
			t.Fatalf("seed %d:\n%s", seed, strings.Join(story, "\n"))
		}
	}
	check()
}

func (h *house) off(p string, drives map[string]bool) bool {
	f, _, _ := strings.Cut(p, "/")
	return !drives[f]
}
