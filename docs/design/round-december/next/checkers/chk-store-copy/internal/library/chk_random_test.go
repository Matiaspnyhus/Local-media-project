package library

import (
	"context"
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
func TestChkLives(t *testing.T) {
	runs := 40
	if n, err := strconv.Atoi(os.Getenv("LM_SEEDS")); err == nil {
		runs = n
	}
	first, _ := strconv.Atoi(os.Getenv("LM_FIRST_SEED"))
	for seed := first; seed < first+runs; seed++ {
		if !t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) { chkLife(t, uint64(seed)) }) {
			return
		}
	}
}

func chkLife(t *testing.T, seed uint64) {
	collide := os.Getenv("LM_COLLIDE") != ""
	unwatch := os.Getenv("LM_UNWATCH") != ""
	noprints := os.Getenv("LM_NOPRINTS") != ""

	r := rand.New(rand.NewPCG(seed, 7))
	h := newHouse(t, "Films", "More")
	h.prints = !noprints
	defer func() { touch = func(string) error { return nil } }()
	type file struct {
		content string
		marked  bool   // it must be shown as watched
		seen    string // where a look saw it last, "" for never
		was     string // the content it replaced, for a better copy that no look has seen
	}
	files := map[string]file{}
	filesNow := files
	watched := map[string]bool{} // contents that may be shown as watched
	known := map[string]bool{}   // contents that a look has seen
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
		if collide {
			for {
				folder := []string{"Films/", "Films/a/", "Films/a/b/", "More/", "More/c/"}[r.IntN(5)]
				var p string
				switch r.IntN(5) {
				case 0, 1:
					p = fmt.Sprintf("%sAlpha/Alpha S01E%02d%s.mkv", folder, 1+r.IntN(6), []string{"", " 720p"}[r.IntN(2)])
				case 2:
					p = fmt.Sprintf("%sclip%d.mkv", folder, r.IntN(4))
				default:
					n := r.IntN(4)
					p = fmt.Sprintf("%sFilm%c (200%d)%s.mkv", folder, 'A'+rune(n), n, []string{"", " 720p", " 1080p"}[r.IntN(3)])
				}
				if _, err := os.Stat(h.path(p)); err != nil {
					if _, taken := filesNow[p]; !taken {
						return p
					}
				}
			}
		}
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
		for _, f := range []string{"Films", "More"} {
			// (The program asks a folder that is away every few seconds
			// whether it is back.)
			back := false
			if here[f] && count(t, h.d, `SELECT count(*) FROM libraries WHERE id=? AND away_since>0`, h.libs[f]) > 0 {
				away, err := StillAway(context.Background(), h.d, h.libs[f])
				if err != nil {
					t.Fatal(err)
				}
				back = !away
			}
			if here[f] && (back || slices.Contains(folders, f)) {
				on = append(on, f)
			}
		}
		if len(on) > 0 {
			did("look %v: %+v", on, h.look(on...))
			if os.Getenv("LM_DUMP") != "" {
				did("%s", h.rows())
			}
		}
		for p, f := range files {
			folder, rel, _ := strings.Cut(p, "/")
			if st, err := os.Stat(h.path(p)); err == nil && count(t, h.d, `SELECT count(*) FROM files WHERE library_id=? AND rel_path=? AND size=? AND mtime=? AND missing=0 AND away=0`,
				h.libs[folder], rel, st.Size(), st.ModTime().Unix()) > 0 {
				f.seen, known[f.content] = p, true
				files[p] = f
				continue
			}
			// What was known of the place where it was seen last may have
			// gone to another copy of it that turned up first.
			if folder, rel, _ = strings.Cut(f.seen, "/"); here[folder] && count(t, h.d, `SELECT count(*) FROM files WHERE library_id=? AND rel_path=?`, h.libs[folder], rel) == 0 {
				f.seen = ""
				files[p] = f
			}
		}
	}
	// renamed is what a file is after it got this name. A file is known for
	// what it is once a look has seen it. Before that, a copy of a known
	// film is known by its content, but under the number of an episode it
	// is that episode; and anything else goes by its name alone.
	renamed := func(f file, to string) file {
		if f.seen == "" && (isEpisode(to) || !known[f.content]) {
			f.marked = false
		}
		return f
	}
	// Of two files with the same content, nobody can say which is which when
	// one of them is moved. So as long as one is not marked, none must be.
	// Nor if both have new names, and one is that of an episode.
	loosen := func() {
		open, moved := map[string]bool{}, map[string]int{}
		for p, f := range files {
			open[f.content] = open[f.content] || !f.marked
			if f.seen != p {
				moved[f.content]++
			}
		}
		for p, f := range files {
			open[f.content] = open[f.content] || f.seen != p && moved[f.content] > 1 && isEpisode(p)
			// A better copy of an episode, and the old one turns up
			// somewhere else: it may as well be that the episodes have been
			// given other numbers.
			for q, g := range files {
				if f.seen == "" && f.was != "" && isEpisode(p) && g.content == f.was && g.seen != q {
					open[f.content] = true
				}
			}
		}
		for p, f := range files {
			f.marked = !open[f.content]
			files[p] = f
		}
	}
	// together lists the files that are one film with the one at p, as far
	// as the library has seen them where they are.
	together := func(p string) (all []string) {
		if folder, rel, _ := strings.Cut(p, "/"); !here[folder] || count(t, h.d, `SELECT count(*) FROM files WHERE library_id=? AND rel_path=? AND missing=0`, h.libs[folder], rel) == 0 {
			return nil
		}
		for q, f := range files {
			folder, rel, _ := strings.Cut(q, "/")
			if f.seen == q && here[folder] && count(t, h.d, `SELECT count(*) FROM files f JOIN versions v ON v.id=f.version_id WHERE f.library_id=? AND f.rel_path=? AND f.missing=0 AND v.item_id=?`, h.libs[folder], rel, h.item(p)) > 0 {
				all = append(all, q)
			}
		}
		return all
	}
	// family lists the contents of all files that are one film with a file
	// of this content, by where a look saw each of them last.
	family := func(content string) (all []string) {
		item := func(f file) (id string) {
			if folder, rel, _ := strings.Cut(f.seen, "/"); f.seen != "" && here[folder] {
				h.d.QueryRow(`SELECT v.item_id FROM files f JOIN versions v ON v.id=f.version_id WHERE f.library_id=? AND f.rel_path=?`, h.libs[folder], rel).Scan(&id)
			}
			return id
		}
		items := map[string]bool{}
		for _, f := range files {
			if f.content == content {
				items[item(f)] = true
			}
		}
		for _, f := range files {
			if id := item(f); id != "" && items[id] {
				all = append(all, f.content)
			}
		}
		return all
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
			if got := strings.HasPrefix(h.mark("ann", p), "watched"); f.marked && !got || got && !watched[f.content] && !collide {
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
			files[q] = renamed(file{files[p].content, files[p].marked && !collide, "", ""}, q)
			did("copy %s to %s", p, q)
		case n < 50 && len(files) > 3: // deleted
			p := pick()
			if h.off(p, drives) {
				continue
			}
			h.remove(p)
			if q, ok := files[files[p].seen]; ok {
				watched[q.content] = true // for all anybody can tell, that is a better copy
			}
			deleted = append(deleted, files[p])
			delete(files, p)
			did("delete %s", p)
		case n < 56 && len(deleted) > 0: // put back
			p, i := name(), r.IntN(len(deleted))
			if h.off(p, drives) {
				continue
			}
			for _, f := range files {
				if f.content == deleted[i].content {
					deleted[i].seen = "" // there are others: it is one more copy
				}
			}
			files[p] = renamed(deleted[i], p)
			if noprints {
				f := files[p]
				f.marked = false
				files[p] = f
			}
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
			// (If it has been renamed since the folder was taken out of the
			// library, nobody can know what it is.)
			files[p] = file{c, files[p].marked && files[p].seen == p, "", files[p].content}
			watched[c] = true // whether it was marked by another copy of the old one is not known here
			did("better %s: %s", p, c)
			look("Films", "More")
		case n < 64 && len(files) > 1: // two names exchanged
			p, q := pick(), pick()
			if p == q || h.off(p, drives) || h.off(q, drives) {
				continue
			}
			// (If one of them has a copy, that one is counted as watched
			// with whatever is now in the place of the other.)
			for _, c := range append(family(files[p].content), family(files[q].content)...) {
				watched[c] = true
			}
			h.move(p, "x")
			h.move(q, p)
			h.move("x", q)
			files[p], files[q] = renamed(files[q], p), renamed(files[p], q)
			for _, x := range []string{p, q} {
				// If not all of this is seen in one look (one of them may be
				// moved on, or be in another library folder, or not have
				// been known before), what is in the place of a film is
				// taken for a better copy of it.
				watched[files[x].content] = true
				if files[x].seen == "" {
					files[x] = file{files[x].content, false, files[x].seen, ""}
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
			for _, c := range family(files[p].content) {
				watched[c] = true // also of a copy that has been moved since
			}
			for _, q := range together(p) {
				files[q] = file{files[q].content, true, q, ""}
				watched[files[q].content] = true
			}
			did("watch %s: %s", p, files[p].content)
		case n < 81 && unwatch && len(files) > 0: // not watched after all
			p := pick()
			if h.off(p, drives) {
				continue
			}
			look("Films", "More")
			if f, _, _ := strings.Cut(p, "/"); !here[f] || count(t, h.d, `SELECT count(*) FROM files WHERE library_id=? AND rel_path=? AND missing=0`, h.libs[f], strings.TrimPrefix(p, f+"/")) == 0 {
				continue
			}
			if err := SetWatched(h.d, "ann", h.item(p), false); err != nil {
				t.Fatal(err)
			}
			tog := together(p)
			for _, c := range family(files[p].content) {
				for q, f := range files {
					if f.content == c {
						f.marked = false
						files[q] = f
					}
				}
			}
			for _, q := range tog {
				c, alone := files[q].content, true
				for o, f := range files {
					if f.content == c && !slices.Contains(tog, o) {
						alone = false
					}
				}
				if count(t, h.d, `SELECT count(*) FROM files f JOIN versions v ON v.id=f.version_id JOIN progress p ON p.item_id=v.item_id AND p.user_id='ann' AND p.played=1
					WHERE f.fingerprint=(SELECT fingerprint FROM files g JOIN versions w ON w.id=g.version_id WHERE w.item_id=? AND g.fingerprint<>'' LIMIT 1)`, h.item(q)) > 0 {
					alone = false // an item elsewhere, on a drive that is away, still has it
				}
				if alone {
					watched[c] = false
				}
				files[q] = file{c, false, q, ""}
			}
			for i := range deleted {
				if !watched[deleted[i].content] {
					deleted[i].marked = false
				}
			}
			did("NOT watched %s: %s", p, files[p].content)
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
			for p, f := range files {
				if f.seen != p && (strings.HasPrefix(p, bad) || strings.HasPrefix(f.seen, bad)) {
					// Only one end of a move will be seen. In the place of the
					// other one there may be what looks like a better copy.
					watched[f.content] = true
				}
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
			if r.IntN(2) == 0 || noprints {
				h.add(f)
				here[f] = true
				did("put it back in")
			}
		default:
			check()
		}
		loosen()
		if t.Failed() {
			t.Fatalf("seed %d:\n%s", seed, strings.Join(story, "\n"))
		}
	}
	check()
}
