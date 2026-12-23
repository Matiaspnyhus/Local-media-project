package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

const media = "/tmp/claude-0/s/468649698126/scratchpad/chk-store/media/"

func (h *house) clip(p, name string) {
	b, err := os.ReadFile(media + name)
	if err != nil {
		h.t.Fatal(err)
	}
	h.write(p, b)
}

func (h *house) dur(p string) string {
	lib, rel := h.file(p)
	var d, probed int
	h.d.QueryRow(`SELECT duration_ms, probed FROM files WHERE library_id=? AND rel_path=?`, lib, rel).Scan(&d, &probed)
	return fmt.Sprintf("probed=%d %dms", probed, d)
}

// Two episodes had each other's names, and that is put right while the
// program is still inspecting them.
func TestChkRenumberedWhileInspected(t *testing.T) {
	ff := probe.Find()
	h := newHouse(t, "Films")
	h.clip("Films/Show S01E01.mp4", "clip2.mp4")
	h.clip("Films/Show S01E02.mp4", "clip5.mp4")
	h.clip("Films/Show S01E03.mp4", "clip8.mp4")
	h.look()
	once := false
	faulty(t, func(p string) error {
		if !once && strings.Contains(p, "S01E0") {
			once = true
			// everything moves up by one: 3->4, 2->3, 1->2, before any of them is read
			for i := 3; i > 0; i-- {
				h.move(fmt.Sprintf("Films/Show S01E0%d.mp4", i), fmt.Sprintf("Films/Show S01E0%d.mp4", i+1))
			}
		}
		return nil
	})
	res, err := Inspect(context.Background(), h.d, ff, "v1")
	t.Logf("%+v %v", res, err)
	h.look()
	for i := 0; i < 3; i++ {
		h.d.Exec(`UPDATE files SET retry_at=0`)
		Inspect(context.Background(), h.d, ff, "v1")
		h.look()
	}
	t.Log(h.shelf())
	for i, want := range []string{"", "", "2000", "5000", "8000"} {
		if want == "" {
			continue
		}
		p := fmt.Sprintf("Films/Show S01E0%d.mp4", i)
		if got := h.dur(p); !strings.Contains(got, " "+want[:1]) {
			t.Errorf("%s is said to be %s, and is %s ms long", p, got, want)
		}
	}
	_ = filepath.Join
}

// More stories, each one a suspicion.

func TestChkStories(t *testing.T) {
	type story struct {
		name    string
		folders []string
		tell    func(h *house)
	}
	films, both := []string{"Films"}, []string{"Films", "More"}
	_ = films
	for _, s := range []story{
		{"a mark is taken back while the old drive is away", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Other (2002).mkv", "other")
			h.film("More/x (2003).mkv", "x")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.move("Films/One (2001).mkv", "More/Eins (2001).mkv")
			h.move("Films", "gone")
			h.look()
			h.marked(map[string]string{"ann More/Eins (2001).mkv": "watched"})
			if err := SetWatched(h.d, "ann", h.item("More/Eins (2001).mkv"), false); err != nil {
				h.t.Fatal(err)
			}
			h.look()
			h.marked(map[string]string{"ann More/Eins (2001).mkv": ""})
			h.move("gone", "Films")
			h.look()
			h.look()
			h.marked(map[string]string{"ann More/Eins (2001).mkv": ""})
		}},
		{"the same with an episode", both, func(h *house) {
			h.film("Films/Show S01E01.mkv", "one")
			h.film("Films/Other (2002).mkv", "other")
			h.film("More/x (2003).mkv", "x")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.move("Films/Show S01E01.mkv", "More/Show S01E02.mkv")
			h.move("Films", "gone")
			h.look()
			h.marked(map[string]string{"ann More/Show S01E02.mkv": "watched"})
			if err := SetWatched(h.d, "ann", h.item("More/Show S01E02.mkv"), false); err != nil {
				h.t.Fatal(err)
			}
			h.move("gone", "Films")
			h.look()
			h.look()
			h.marked(map[string]string{"ann More/Show S01E02.mkv": ""})
		}},
		{"a disc is ripped again under the same name", films, func(h *house) {
			h.film("Films/rips/title_t00.mkv", "alpha")
			h.look()
			h.watch("ann", "Films/rips/title_t00.mkv")
			h.move("Films/rips/title_t00.mkv", "Films/Alpha (2001).mkv")
			h.film("Films/rips/title_t00.mkv", "beta")
			h.look()
			h.t.Log(h.shelf())
			h.marked(map[string]string{"ann Films/Alpha (2001).mkv": "watched", "ann Films/rips/title_t00.mkv": ""})
		}},
		{"two films of one title and year, one watched, folder renamed", films, func(h *house) {
			h.film("Films/Film (2001)/Film (2001) - 1080p.mkv", "one")
			h.film("Films/Film (2001)/Film (2001) - 2160p.mkv", "two")
			h.look()
			h.stop("ann", "Films/Film (2001)/Film (2001) - 1080p.mkv", 30)
			h.watch("ben", "Films/Film (2001)/Film (2001) - 1080p.mkv")
			h.move("Films/Film (2001)/Film (2001) - 1080p.mkv", "Films/Movie (2002)/Movie (2002) - 1080p.mkv")
			h.move("Films/Film (2001)/Film (2001) - 2160p.mkv", "Films/Movie (2002)/Movie (2002) - 2160p.mkv")
			h.look()
			h.shows("Movie (2002) [2]")
			h.marked(map[string]string{"ann Films/Movie (2002)/Movie (2002) - 1080p.mkv": "at 30", "ben Films/Movie (2002)/Movie (2002) - 2160p.mkv": "watched"})
		}},
		{"a season in two qualities is renumbered", films, func(h *house) {
			for i := 1; i <= 4; i++ {
				h.film(fmt.Sprintf("Films/Show/Show S01E0%d 720p.mkv", i), fmt.Sprint("a", i))
				h.film(fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprint("b", i))
			}
			h.look()
			h.watch("ann", "Films/Show/Show S01E01 720p.mkv")
			h.stop("ann", "Films/Show/Show S01E03 720p.mkv", 33)
			for i := 4; i >= 1; i-- {
				h.move(fmt.Sprintf("Films/Show/Show S01E0%d 720p.mkv", i), fmt.Sprintf("Films/Show/Show S01E0%d 720p.mkv", i+1))
				h.move(fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i+1))
			}
			h.look()
			h.shows("Show 1x2 [2]; Show 1x3 [2]; Show 1x4 [2]; Show 1x5 [2]")
			h.marked(map[string]string{"ann Films/Show/Show S01E02 720p.mkv": "watched", "ann Films/Show/Show S01E02 1080p.mkv": "watched", "ann Films/Show/Show S01E03 720p.mkv": "",
				"ann Films/Show/Show S01E04 1080p.mkv": "at 33", "ann Films/Show/Show S01E05 1080p.mkv": ""})
		}},
		{"only the better copies are renumbered", films, func(h *house) {
			for i := 1; i <= 3; i++ {
				h.film(fmt.Sprintf("Films/Show/Show S01E0%d 720p.mkv", i), fmt.Sprint("a", i))
				h.film(fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprint("b", i))
			}
			h.look()
			h.watch("ann", "Films/Show/Show S01E01 720p.mkv")
			for i := 3; i >= 1; i-- {
				h.move(fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i+1))
			}
			h.look()
			h.t.Log(h.shelf())
			for i := 1; i <= 4; i++ {
				for _, q := range []string{"720p", "1080p"} {
					p := fmt.Sprintf("Films/Show/Show S01E0%d %s.mkv", i, q)
					if _, err := os.Stat(h.path(p)); err == nil {
						h.t.Log(p, h.mark("ann", p))
					}
				}
			}
			h.marked(map[string]string{"ann Films/Show/Show S01E01 720p.mkv": "watched", "ann Films/Show/Show S01E03 1080p.mkv": "", "ann Films/Show/Show S01E03 720p.mkv": ""})
		}},
		{"a watched film moves to a folder that is looked through first, twice", both, func(h *house) {
			h.film("More/One (2001).mkv", "one")
			h.film("More/Two (2002).mkv", "two")
			h.film("Films/Three (2003).mkv", "three")
			h.look()
			h.stop("ann", "More/One (2001).mkv", 12)
			h.move("More/One (2001).mkv", "Films/One (2001).mkv")
			h.look("Films")
			h.move("Films/One (2001).mkv", "More/One (2001).mkv")
			h.look("More")
			h.look("Films")
			h.look()
			h.shows("One (2001); Three (2003); Two (2002)")
			h.marked(map[string]string{"ann More/One (2001).mkv": "at 12"})
		}},
		{"a drive is taken out of the library while it is away, and comes back under another path", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Show S01E01.mkv", "e1")
			h.film("More/x (2003).mkv", "x")
			h.look()
			h.stop("ann", "Films/One (2001).mkv", 12)
			h.watch("ann", "Films/Show S01E01.mkv")
			h.move("Films", "gone")
			h.look()
			h.takeOut("Films")
			h.look()
			h.move("gone", "Elsewhere")
			h.add("Elsewhere")
			h.look()
			h.marked(map[string]string{"ann Elsewhere/One (2001).mkv": "at 12", "ann Elsewhere/Show S01E01.mkv": "watched"})
		}},
		{"a film is watched, its folder taken out before the fingerprint is there, and it gets another date", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.takeOut("Films")
			h.copy("Films/One (2001).mkv", "Films/y.mkv", false)
			h.remove("Films/One (2001).mkv")
			h.move("Films/y.mkv", "Films/One (2001).mkv")
			h.add("Films")
			h.look()
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched"})
		}},
		{"an episode gets the number of one that is missing", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "e1")
			h.film("Films/Show S01E02.mkv", "e2")
			h.look()
			h.watch("ann", "Films/Show S01E02.mkv")
			h.remove("Films/Show S01E01.mkv")
			h.look()
			h.move("Films/Show S01E02.mkv", "Films/Show S01E01.mkv")
			h.look()
			h.shows("Show 1x1")
			h.marked(map[string]string{"ann Films/Show S01E01.mkv": "watched"})
			h.film("Films/Show S01E02.mkv", "e3")
			h.look()
			h.shows("Show 1x1; Show 1x2")
			h.marked(map[string]string{"ann Films/Show S01E01.mkv": "watched", "ann Films/Show S01E02.mkv": ""})
		}},
		{"an episode that was watched has the number of a missing one that was not", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "e1")
			h.film("Films/Show S01E02.mkv", "e2")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.remove("Films/Show S01E01.mkv")
			h.look()
			h.move("Films/Show S01E02.mkv", "Films/Show S01E01.mkv")
			h.look()
			h.shows("Show 1x1")
			h.marked(map[string]string{"ann Films/Show S01E01.mkv": ""})
		}},
		{"two shows of one name in two folders", both, func(h *house) {
			for i := 1; i <= 3; i++ {
				h.film(fmt.Sprintf("Films/Show/Show S01E0%d.mkv", i), fmt.Sprint("a", i))
				h.film(fmt.Sprintf("More/Show/Show S01E0%d.mkv", i), fmt.Sprint("b", i))
			}
			h.look()
			h.watch("ann", "Films/Show/Show S01E01.mkv")
			h.watch("ann", "More/Show/Show S01E03.mkv")
			for i := 1; i <= 3; i++ {
				h.move(fmt.Sprintf("Films/Show/Show S01E0%d.mkv", i), fmt.Sprintf("More/Show/b/Show S01E0%d.mkv", i))
			}
			h.look()
			h.look()
			h.t.Log(h.shelf())
			h.marked(map[string]string{"ann More/Show/b/Show S01E01.mkv": "watched", "ann More/Show/Show S01E03.mkv": "watched"})
		}},
		{"a film is called like a show was", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "e1")
			h.film("Films/Show S01E02.mkv", "e2")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.watch("ann", "Films/Show S01E02.mkv")
			h.move("Films/Show S01E01.mkv", "Films/Show (2001).mkv")
			h.look()
			h.shows("Show (2001); Show 1x2")
			h.marked(map[string]string{"ann Films/Show (2001).mkv": "watched", "ann Films/Show S01E02.mkv": "watched"})
			h.move("Films/Show (2001).mkv", "Films/Show S01E02.mkv")
			h.look()
			h.shows("Show 1x2")
			h.marked(map[string]string{"ann Films/Show S01E02.mkv": "watched"})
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

func (h *house) subs(p string) string {
	lib, rel := h.file(p)
	rows, err := h.d.Query(`SELECT s.rel_path, s.language, s.is_forced FROM sidecars s JOIN files f ON f.id=s.file_id WHERE f.library_id=? AND f.rel_path=? ORDER BY 1`, lib, rel)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var r, l string
		var f int
		rows.Scan(&r, &l, &f)
		out = append(out, fmt.Sprintf("%s(%s,%d)", r, l, f))
	}
	return strings.Join(out, " ")
}

func (h *house) title(p string) string {
	var title, over, poster, src string
	var y int
	h.d.QueryRow(`SELECT title, year, overview, poster, name_source FROM items WHERE id=?`, h.item(p)).Scan(&title, &y, &over, &poster, &src)
	return fmt.Sprintf("%s|%d|%s|%s|%s", title, y, over, poster, src)
}

func TestChkBeside(t *testing.T) {
	h := newHouse(t, "Films", "More")
	h.film("Films/One (2001)/One (2001).mkv", "one")
	h.film("Films/Two (2002)/Two (2002).mkv", "two")
	h.film("More/x (2003).mkv", "x")
	h.write("Films/One (2001)/One (2001).en.srt", []byte("1"))
	h.write("Films/One (2001)/One (2001).nfo", []byte("<movie><title>Uno</title><year>2001</year><plot>first</plot></movie>"))
	h.write("Films/One (2001)/poster.jpg", []byte("jpg"))
	h.look()
	one := "Films/One (2001)/One (2001).mkv"
	t.Log("start:", h.subs(one), h.title(one))
	// the subtitle gets another name, another is added
	h.move("Films/One (2001)/One (2001).en.srt", "Films/One (2001)/One (2001).de.forced.srt")
	h.write("Films/One (2001)/One (2001).fr.srt", []byte("2"))
	h.look()
	t.Log("renamed:", h.subs(one))
	h.remove("Films/One (2001)/One (2001).fr.srt")
	h.look()
	t.Log("one removed:", h.subs(one))
	h.remove("Films/One (2001)/One (2001).de.forced.srt")
	h.look()
	t.Log("all removed:", h.subs(one))
	h.write("Films/One (2001)/One (2001).en.srt", []byte("1"))
	h.look()
	t.Log("back:", h.subs(one))
	// the info file is corrected
	h.write("Films/One (2001)/One (2001).nfo", []byte("<movie><title>Uno, corrected</title><year>2001</year><plot>second text</plot></movie>"))
	h.look()
	t.Log("info corrected:", h.title(one))
	// everything moves to the other drive
	h.move("Films/One (2001)", "More/One (2001)")
	h.look()
	h.look()
	one = "More/One (2001)/One (2001).mkv"
	t.Log("moved over:", h.subs(one), h.title(one))
	// the folder is renamed
	h.move("More/One (2001)", "More/Uno")
	h.look()
	one = "More/Uno/One (2001).mkv"
	t.Log("folder renamed:", h.subs(one), h.title(one))
	// the film's name is corrected; its subtitle and info file keep the old name
	h.move("More/Uno/One (2001).mkv", "More/Uno/Number One (2001).mkv")
	h.look()
	one = "More/Uno/Number One (2001).mkv"
	t.Log("film renamed:", h.subs(one), h.title(one))
	h.move("More/Uno/One (2001).nfo", "More/Uno/Number One (2001).nfo")
	h.move("More/Uno/One (2001).en.srt", "More/Uno/Number One (2001).en.srt")
	h.look()
	t.Log("the rest too:", h.subs(one), h.title(one))
	h.remove("More/Uno/poster.jpg")
	h.look()
	t.Log("picture gone:", h.title(one))
}

// The same films are on two drives, in two qualities. All of them are put on
// one of the two.
func TestChkTwoDrivesPutTogether(t *testing.T) {
	for _, prints := range []bool{true, false} {
		h := newHouse(t, "Old drive", "New drive")
		h.prints = prints
		h.film("Old drive/Film (2001) 720p.mkv", "film, small")
		h.film("New drive/Film (2001) 1080p.mkv", "film, large")
		for i := 1; i <= 2; i++ {
			h.film(fmt.Sprintf("Old drive/Show/Show S01E0%d 720p.mkv", i), fmt.Sprint("small ", i))
			h.film(fmt.Sprintf("New drive/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprint("large ", i))
		}
		h.film("Old drive/Something else (1999).mkv", "else")
		h.look()
		h.watch("ann", "Old drive/Film (2001) 720p.mkv")
		h.watch("ann", "Old drive/Show/Show S01E01 720p.mkv")
		t.Log("before:", h.shelf())
		h.move("Old drive/Film (2001) 720p.mkv", "New drive/Film (2001) 720p.mkv")
		for i := 1; i <= 2; i++ {
			h.move(fmt.Sprintf("Old drive/Show/Show S01E0%d 720p.mkv", i), fmt.Sprintf("New drive/Show/Show S01E0%d 720p.mkv", i))
		}
		h.look()
		h.look()
		t.Log("after:", h.shelf())
		for _, p := range []string{"Film (2001) 720p.mkv", "Film (2001) 1080p.mkv", "Show/Show S01E01 720p.mkv", "Show/Show S01E01 1080p.mkv"} {
			t.Logf("%s: item %s, ann: %q", p, h.item("New drive/" + p)[:6], h.mark("ann", "New drive/"+p))
		}
	}
}

// Copied instead of moved, for comparison.
func TestChkTwoDrivesCopied(t *testing.T) {
	h := newHouse(t, "Old drive", "New drive")
	h.film("Old drive/Film (2001) 720p.mkv", "film, small")
	h.film("New drive/Film (2001) 1080p.mkv", "film, large")
	h.look()
	h.watch("ann", "Old drive/Film (2001) 720p.mkv")
	h.film("New drive/Film (2001) 480p.mkv", "film, tiny")
	h.look()
	t.Log("a third copy:", h.shelf())
}

// How often does a renumbered season with two copies of each episode make
// something watched that was not.
func TestChkCascade(t *testing.T) {
	h := newHouse(t, "Films")
	for i := 1; i <= 8; i++ {
		h.film(fmt.Sprintf("Films/Show/Show S01E0%d 720p.mkv", i), fmt.Sprint("a", i))
		h.film(fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprint("b", i))
	}
	h.look()
	h.watch("ann", "Films/Show/Show S01E01 720p.mkv")
	h.stop("ben", "Films/Show/Show S01E02 720p.mkv", 50)
	say := func(when string) {
		var s []string
		for i := 1; i <= 9; i++ {
			for _, q := range []string{"720p", "1080p"} {
				p := fmt.Sprintf("Films/Show/Show S01E0%d %s.mkv", i, q)
				if _, err := os.Stat(h.path(p)); err == nil {
					s = append(s, fmt.Sprintf("E%d %s ann:%q ben:%q", i, q, h.mark("ann", p), h.mark("ben", p)))
				}
			}
		}
		t.Log(when + "\n   " + strings.Join(s, "\n   "))
	}
	say("before")
	for i := 8; i >= 1; i-- {
		h.move(fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i), fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i+1))
	}
	h.look()
	say("after the 1080p files were given the next number")
	for i := 4; i <= 9; i++ {
		if got := h.mark("ann", fmt.Sprintf("Films/Show/Show S01E0%d 1080p.mkv", i)); got != "" {
			t.Errorf("episode %d is %q for ann, who has only seen the first", i, got)
			break
		}
	}
}

// A folder is taken out of the library while its files are being inspected.
func TestChkTakenOutWhileInspected(t *testing.T) {
	ff := probe.Find()
	h := newHouse(t, "Films", "More")
	for i := 0; i < 3; i++ {
		h.clip(fmt.Sprintf("Films/F%d (2001).mp4", i), "clip2.mp4")
	}
	for i := 0; i < 20; i++ {
		h.clip(fmt.Sprintf("More/M%d (2001).mp4", i), "clip2.mp4")
	}
	h.look()
	once := false
	faulty(t, func(p string) error {
		if !once && strings.Contains(p, "Films") {
			once = true
			if err := Remove(h.d, h.libs["Films"]); err != nil {
				t.Error(err)
			}
		}
		return nil
	})
	res, err := Inspect(context.Background(), h.d, ff, "v1")
	t.Logf("%+v, error: %v", res, err)
	p, f, _ := Pending(h.d)
	t.Logf("still to do %d, failed %d", p, f)
}

// The viewer goes on watching while the file moves and the look joins two
// entries.
func TestChkWatchedWhileItMoves(t *testing.T) {
	h := newHouse(t, "Films", "More")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/x (2004).mkv", "x")
	h.film("More/Uno (2001).mkv", "uno, sharper")
	h.film("More/y (2005).mkv", "y")
	h.look()
	page := h.item("Films/One (2001).mkv") // open in the browser
	h.stop("ann", "Films/One (2001).mkv", 20)
	h.move("Films/One (2001).mkv", "Films/Two (2002).mkv")
	h.look()
	t.Log("renamed:", saveReport(h.d, "ann", page, Report{30 * 60000, 100 * 60000, 1000}), h.mark("ann", "Films/Two (2002).mkv"))
	h.move("Films/Two (2002).mkv", "More/Uno (2001).mkv") // over the other one
	h.look()
	t.Log("moved over another film:", saveReport(h.d, "ann", page, Report{40 * 60000, 100 * 60000, 1000}), h.mark("ann", "More/Uno (2001).mkv"), h.shelf())
	id := h.libs["More"]
	Remove(h.d, id)
	h.add("More")
	h.look()
	t.Log("folder out and in:", saveReport(h.d, "ann", page, Report{50 * 60000, 100 * 60000, 1000}), h.mark("ann", "More/Uno (2001).mkv"))
}
