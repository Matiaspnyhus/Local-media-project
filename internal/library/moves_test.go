package library

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// What people do with their files between two looks, and what must be on
// the shelf afterwards. Each story is told twice: once with all
// fingerprints taken in between, as is usual, and once without, as when the
// files are moved right after they were found.
func TestWhatPeopleDoWithFiles(t *testing.T) {
	type story struct {
		name    string
		folders []string
		tell    func(h *house)
	}
	films, both := []string{"Films"}, []string{"Films", "More"}
	for _, s := range []story{
		{"a film gets a better name and a folder of its own", films, func(h *house) {
			h.film("Films/downloads/some.movie.2019.1080p.mkv", "some movie")
			h.look()
			h.watch("ann", "Films/downloads/some.movie.2019.1080p.mkv")
			h.stop("ben", "Films/downloads/some.movie.2019.1080p.mkv", 40)
			id := h.item("Films/downloads/some.movie.2019.1080p.mkv")
			h.move("Films/downloads/some.movie.2019.1080p.mkv", "Films/Some Movie (2019)/Some Movie (2019).mkv")
			if res := h.look(); res.Moved != 1 || res.Added+res.Missing != 0 {
				h.t.Errorf("%+v, want one move", res)
			}
			h.shows("Some Movie (2019)")
			h.marked(map[string]string{"ann Films/Some Movie (2019)/Some Movie (2019).mkv": "watched", "ben Films/Some Movie (2019)/Some Movie (2019).mkv": "at 40"})
			if h.item("Films/Some Movie (2019)/Some Movie (2019).mkv") != id {
				h.t.Error("it is another film now")
			}
			h.move("Films/Some Movie (2019)/Some Movie (2019).mkv", "Films/Some Movies (2018).mkv")
			h.look()
			h.shows("Some Movies (2018)")
			h.finds("movies", 1)
			h.marked(map[string]string{"ann Films/Some Movies (2018).mkv": "watched"})
		}},
		{"a season is renumbered", films, func(h *house) {
			for _, e := range []string{"1", "2", "3", "4"} {
				h.film("Films/Show/Season 1/Show S01E0"+e+".mkv", "episode "+e)
			}
			h.look()
			h.watch("ann", "Films/Show/Season 1/Show S01E01.mkv")
			h.watch("ann", "Films/Show/Season 1/Show S01E02.mkv")
			h.stop("ann", "Films/Show/Season 1/Show S01E03.mkv", 7)
			for _, e := range []string{"4", "3", "2", "1"} {
				h.move("Films/Show/Season 1/Show S01E0"+e+".mkv", "Films/Show/Season 1/Show S01E0"+string(e[0]+1)+".mkv")
			}
			if res := h.look(); res.Moved != 4 || res.Added+res.Missing != 0 {
				h.t.Errorf("%+v, want four moves", res)
			}
			h.shows("Show 1x2; Show 1x3; Show 1x4; Show 1x5")
			h.marked(map[string]string{
				"ann Films/Show/Season 1/Show S01E02.mkv": "watched", "ann Films/Show/Season 1/Show S01E03.mkv": "watched",
				"ann Films/Show/Season 1/Show S01E04.mkv": "at 7", "ann Films/Show/Season 1/Show S01E05.mkv": "",
			})
			// And back.
			for _, e := range []string{"2", "3", "4", "5"} {
				h.move("Films/Show/Season 1/Show S01E0"+e+".mkv", "Films/Show/Season 1/Show S01E0"+string(e[0]-1)+".mkv")
			}
			h.look()
			h.shows("Show 1x1; Show 1x2; Show 1x3; Show 1x4")
			h.marked(map[string]string{"ann Films/Show/Season 1/Show S01E02.mkv": "watched", "ann Films/Show/Season 1/Show S01E03.mkv": "at 7", "ann Films/Show/Season 1/Show S01E04.mkv": ""})
		}},
		{"an episode is deleted, and those after it move up", films, func(h *house) {
			for _, e := range []string{"1", "2", "3", "4"} {
				h.film("Films/Show S01E0"+e+".mkv", "episode "+e)
			}
			h.look()
			h.watch("ann", "Films/Show S01E02.mkv")
			h.stop("ann", "Films/Show S01E04.mkv", 9)
			h.copy("Films/Show S01E02.mkv", "the deleted one.mkv", true)
			h.remove("Films/Show S01E02.mkv")
			h.move("Films/Show S01E03.mkv", "Films/Show S01E02.mkv")
			h.move("Films/Show S01E04.mkv", "Films/Show S01E03.mkv")
			h.look()
			h.shows("Show 1x1; Show 1x2; Show 1x3")
			h.marked(map[string]string{"ann Films/Show S01E02.mkv": "", "ann Films/Show S01E03.mkv": "at 9"})
			if h.prints {
				// The deleted one comes back, as what it is.
				h.move("the deleted one.mkv", "Films/Show S01E07.mkv")
				h.look()
				h.marked(map[string]string{"ann Films/Show S01E07.mkv": "watched", "ann Films/Show S01E02.mkv": ""})
			}
		}},
		{"two episodes had each other's names", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.film("Films/Show S01E02.mkv", "episode 2")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.stop("ben", "Films/Show S01E02.mkv", 20)
			h.move("Films/Show S01E01.mkv", "Films/x.mkv")
			h.move("Films/Show S01E02.mkv", "Films/Show S01E01.mkv")
			h.move("Films/x.mkv", "Films/Show S01E02.mkv")
			h.look()
			h.shows("Show 1x1; Show 1x2")
			h.marked(map[string]string{"ann Films/Show S01E01.mkv": "", "ann Films/Show S01E02.mkv": "watched", "ben Films/Show S01E01.mkv": "at 20", "ben Films/Show S01E02.mkv": ""})
		}},
		{"a better copy is put in the place of the old one", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.film("Films/One (2001).mkv", "one, sharper")
			if res := h.look(); res.Added+res.Moved+res.Missing != 0 {
				h.t.Errorf("%+v", res)
			}
			h.shows("One (2001)")
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched"})
			// And then that is renamed.
			h.move("Films/One (2001).mkv", "Films/Number One (2001).mkv")
			h.look()
			h.shows("Number One (2001)")
			h.marked(map[string]string{"ann Films/Number One (2001).mkv": "watched"})
		}},
		{"a better copy was in the library already, under a name of its own", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/new/one-sharper.mkv", "one, sharper")
			h.look()
			id := h.item("Films/One (2001).mkv")
			h.d.Exec(`UPDATE items SET created_at=created_at-1000 WHERE id=?`, id)
			h.watch("ann", "Films/One (2001).mkv")
			h.stop("ben", "Films/new/one-sharper.mkv", 3)
			h.remove("Films/One (2001).mkv")
			h.move("Films/new/one-sharper.mkv", "Films/One (2001).mkv")
			h.look()
			h.shows("One (2001)")
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched", "ben Films/One (2001).mkv": "at 3"})
			if h.item("Films/One (2001).mkv") != id {
				h.t.Error("it is another film now")
			}
		}},
		{"a misspelt film is copied to its right name, and the misspelt one deleted", films, func(h *house) {
			h.film("Films/Flim (2001).mkv", "film")
			h.look()
			h.watch("ann", "Films/Flim (2001).mkv")
			h.copy("Films/Flim (2001).mkv", "Films/Film (2001).mkv", false)
			h.look()
			h.shows("Flim (2001) [2]")
			h.finds("film", 1)
			h.finds("flim", 1)
			h.marked(map[string]string{"ann Films/Film (2001).mkv": "watched"})
			h.remove("Films/Flim (2001).mkv")
			h.look()
			h.shows("Film (2001)")
			h.finds("flim", 0)
			h.marked(map[string]string{"ann Films/Film (2001).mkv": "watched"})
		}},
		{"a copy is kept somewhere", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.watch("ann", "Films/Show S01E01.mkv")
			h.copy("Films/One (2001).mkv", "Films/Backup/old copy.mkv", false)
			h.copy("Films/Show S01E01.mkv", "Films/Backup/another.mkv", false)
			if res := h.look(); res.Added != 2 || res.Moved+res.Missing != 0 {
				h.t.Errorf("%+v, want two more files", res)
			}
			h.shows("One (2001) [2]; Show 1x1 [2]")
			h.finds("old", 1)
			h.remove("Films/One (2001).mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Backup/old copy.mkv": "watched", "ann Films/Backup/another.mkv": "watched"})
		}},
		{"a download without a year is copied to a proper name", films, func(h *house) {
			h.film("Films/download 7.mkv", "one")
			h.look()
			h.watch("ann", "Films/download 7.mkv")
			h.copy("Films/download 7.mkv", "Films/One (2001).mkv", false)
			h.look()
			h.shows("One (2001) [2]")
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched"})
		}},
		{"two files that were never seen before have the same content", films, func(h *house) {
			h.film("Films/One (2001).mkv", "the same")
			h.film("Films/Two (2002).mkv", "the same")
			h.film("Films/a/holiday.mkv", "holiday")
			h.film("Films/b/holiday.mkv", "holiday")
			h.look()
			h.shows("One (2001); Two (2002); holiday [2]")
			h.look()
			h.shows("One (2001); Two (2002); holiday [2]")
			h.watch("ann", "Films/One (2001).mkv")
			h.remove("Films/One (2001).mkv")
			h.look()
			// It is the same film after all, as far as anybody can tell.
			h.marked(map[string]string{"ann Films/Two (2002).mkv": "watched"})
		}},
		{"the same episode is there twice under two numbers", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.copy("Films/Show S01E01.mkv", "Films/Show S01E02.mkv", false)
			h.look()
			h.shows("Show 1x1; Show 1x2")
			h.marked(map[string]string{"ann Films/Show S01E02.mkv": ""})
			h.film("Films/Show S01E02.mkv", "episode 2")
			h.look()
			h.shows("Show 1x1; Show 1x2")
			h.marked(map[string]string{"ann Films/Show S01E01.mkv": "watched", "ann Films/Show S01E02.mkv": ""})
		}},
		{"a look comes while a film is being copied from one folder to the other", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			id := h.item("Films/One (2001).mkv")
			h.d.Exec(`UPDATE items SET created_at=created_at-1000, overview='What it is about.'`)
			h.watch("ann", "Films/One (2001).mkv")
			whole, _ := os.ReadFile(h.path("Films/One (2001).mkv"))
			h.write("More/One (2001).mkv", whole[:70_000])
			h.look()
			h.shows("One (2001); One (2001); Two (2002)") // it cannot know yet
			h.write("More/One (2001).mkv", whole)
			h.look()
			h.shows("One (2001) [2]; Two (2002)")
			h.marked(map[string]string{"ann More/One (2001).mkv": "watched"})
			h.remove("Films/One (2001).mkv")
			h.look()
			h.shows("One (2001); Two (2002)")
			h.marked(map[string]string{"ann More/One (2001).mkv": "watched"})
			if h.item("More/One (2001).mkv") != id {
				h.t.Error("it is another film now")
			}
		}},
		{"the same, and the original is gone by the time the copy is complete", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			id := h.item("Films/One (2001).mkv")
			h.d.Exec(`UPDATE items SET created_at=created_at-1000`)
			h.watch("ann", "Films/One (2001).mkv")
			whole, _ := os.ReadFile(h.path("Films/One (2001).mkv"))
			h.write("More/One (2001).mkv", whole[:70_000])
			h.look()
			h.stop("ben", "More/One (2001).mkv", 15) // somebody has started it all the same
			h.write("More/One (2001).mkv", whole)
			if !h.prints {
				return // nothing is known then that would tell
			}
			h.remove("Films/One (2001).mkv")
			h.look()
			h.shows("One (2001); Two (2002)")
			h.marked(map[string]string{"ann More/One (2001).mkv": "watched", "ben More/One (2001).mkv": "at 15"})
			if h.item("More/One (2001).mkv") != id {
				h.t.Error("it is another film now")
			}
		}},
		{"a film is written under a name for the time being", films, func(h *house) {
			whole := func(n int) []byte {
				h.film("whole.mkv", "one")
				b, _ := os.ReadFile(h.path("whole.mkv"))
				return b[:min(n, len(b))]
			}
			h.write("Films/recording.tmp.mkv", whole(90_000))
			os.Chtimes(h.path("Films/recording.tmp.mkv"), time.Now(), time.Now().Add(-time.Minute))
			h.look()
			h.stop("ann", "Films/recording.tmp.mkv", 5)
			h.remove("Films/recording.tmp.mkv")
			h.write("Films/Good Evening (2020).mkv", whole(1<<20))
			res := h.look()
			if !h.prints {
				return
			}
			if res.Moved != 1 || res.Added+res.Missing != 0 {
				h.t.Errorf("%+v, want it to be the one from before", res)
			}
			h.shows("Good Evening (2020)")
			h.marked(map[string]string{"ann Films/Good Evening (2020).mkv": "at 5"})
		}},
		{"empty and tiny files", films, func(h *house) {
			h.write("Films/One (2001).mkv", nil)
			h.write("Films/Two (2002).mkv", []byte("tiny"))
			h.write("Films/Three (2003).mkv", make([]byte, 200_000)) // made at its full size, and not filled yet
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.watch("ann", "Films/Two (2002).mkv")
			h.watch("ann", "Films/Three (2003).mkv")
			h.remove("Films/One (2001).mkv")
			h.remove("Films/Two (2002).mkv")
			h.remove("Films/Three (2003).mkv")
			h.write("Films/Four (2004).mkv", nil)
			h.write("Films/Five (2005).mkv", []byte("tiny"))
			h.write("Films/Six (2006).mkv", make([]byte, 200_000))
			if res := h.look(); res.Added != 3 || res.Missing != 3 || res.Moved != 0 {
				h.t.Errorf("%+v, want three new and three gone", res)
			}
			h.marked(map[string]string{"ann Films/Four (2004).mkv": "", "ann Films/Five (2005).mkv": "", "ann Films/Six (2006).mkv": ""})
		}},
		{"a film is moved to the other folder", both, func(h *house) {
			h.film("Films/One (2001)/One (2001).mkv", "one")
			h.write("Films/One (2001)/One (2001).en.srt", []byte("words"))
			h.film("Films/Two (2002).mkv", "two")
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.film("Films/Show S01E02.mkv", "episode 2")
			h.film("More/Three (2003).mkv", "three")
			h.look()
			h.watch("ann", "Films/One (2001)/One (2001).mkv")
			h.stop("ann", "Films/Show S01E01.mkv", 11)
			h.d.Exec(`INSERT INTO track_memory(user_id,scope_id,audio_lang) SELECT 'ann', id, 'de' FROM items WHERE kind='show'`)
			h.move("Films/One (2001)/One (2001).mkv", "More/One (2001)/One (2001).mkv")
			h.move("Films/One (2001)/One (2001).en.srt", "More/One (2001)/One (2001).en.srt")
			h.move("Films/Show S01E01.mkv", "More/Show/Show S01E01.mkv")
			h.move("Films/Show S01E02.mkv", "More/Show/Show S01E02.mkv")
			if res := h.look(); res.Moved != 3 || res.Added+res.Missing != 0 {
				h.t.Errorf("%+v, want three moves", res)
			}
			h.shows("One (2001); Three (2003); Two (2002); Show 1x1; Show 1x2")
			h.marked(map[string]string{"ann More/One (2001)/One (2001).mkv": "watched", "ann More/Show/Show S01E01.mkv": "at 11"})
			if n := count(h.t, h.d, `SELECT count(*) FROM sidecars WHERE rel_path='One (2001)/One (2001).en.srt'`); n != 1 {
				h.t.Errorf("%d subtitle files, want 1", n)
			}
			if n := count(h.t, h.d, `SELECT count(*) FROM track_memory WHERE audio_lang='de' AND scope_id=(SELECT id FROM items WHERE kind='show')`); n != 1 {
				h.t.Error("the language picked for the show is forgotten")
			}
			// Back again, and this time the folder it comes to is looked
			// through first.
			h.move("More/One (2001)/One (2001).mkv", "Films/One (2001).mkv")
			res := h.look("Films", "More")
			if res.Moved != 1 || res.Added+res.Missing != 0 {
				h.t.Errorf("on the way back: %+v, want one move", res)
			}
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched"})
		}},
		{"everything is moved to the other folder", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.film("More/Three (2003).mkv", "three")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.move("Films/One (2001).mkv", "More/One (2001).mkv")
			h.move("Films/Show S01E01.mkv", "More/Show S01E01.mkv")
			h.look("Films")
			h.shows("~One (2001); Three (2003); ~Show 1x1") // it may be the drive
			h.look("More", "Films")
			h.shows("One (2001); Three (2003); Show 1x1")
			if f := h.folder("Films"); f.AwaySince != 0 {
				h.t.Errorf("the emptied folder is still called away: %+v", f)
			}
			h.marked(map[string]string{"ann More/One (2001).mkv": "watched"})
		}},
		{"a film is deleted and put back later under another name", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.move("Films/One (2001).mkv", "one.mkv")
			if res := h.look(); res.Missing != 1 {
				h.t.Errorf("%+v, want one gone", res)
			}
			h.shows("Two (2002)")
			h.look()
			h.move("one.mkv", "Films/Classics/First (2001).mkv")
			h.look()
			h.shows("First (2001); Two (2002)")
			h.marked(map[string]string{"ann Films/Classics/First (2001).mkv": "watched"})
		}},
		{"the folder of a film with two copies was misspelt", films, func(h *house) {
			h.film("Films/Flim (2001)/Flim (2001) - 1080p.mkv", "small")
			h.film("Films/Flim (2001)/Flim (2001) - 2160p.mkv", "big")
			h.look()
			h.shows("Flim (2001) [2]")
			h.watch("ann", "Films/Flim (2001)/Flim (2001) - 1080p.mkv")
			h.move("Films/Flim (2001)/Flim (2001) - 1080p.mkv", "Films/Film (2001)/Film (2001) - 1080p.mkv")
			h.move("Films/Flim (2001)/Flim (2001) - 2160p.mkv", "Films/Film (2001)/Film (2001) - 2160p.mkv")
			h.look()
			h.shows("Film (2001) [2]")
			h.marked(map[string]string{"ann Films/Film (2001)/Film (2001) - 2160p.mkv": "watched"})
		}},
		{"one of two copies turns out to be another film", films, func(h *house) {
			h.film("Films/One (2001) - a.mkv", "one")
			h.film("Films/One (2001) - b.mkv", "two")
			h.look()
			h.shows("One (2001) [2]")
			h.watch("ann", "Films/One (2001) - a.mkv")
			h.move("Films/One (2001) - b.mkv", "Films/Two (2002).mkv")
			h.look()
			h.shows("One (2001); Two (2002)")
			h.marked(map[string]string{"ann Films/One (2001) - a.mkv": "watched", "ann Films/Two (2002).mkv": "watched"})
		}},
		{"a show was misspelt", films, func(h *house) {
			for _, e := range []string{"1", "2", "3"} {
				h.film("Films/Shwo/Season 1/Shwo S01E0"+e+".mkv", "episode "+e)
			}
			h.look()
			h.watch("ann", "Films/Shwo/Season 1/Shwo S01E01.mkv")
			h.d.Exec(`INSERT INTO track_memory(user_id,scope_id,audio_lang) SELECT 'ann', id, 'de' FROM items WHERE kind='show'`)
			h.d.Exec(`UPDATE items SET created_at=5000`)
			for _, e := range []string{"1", "2", "3"} {
				h.move("Films/Shwo/Season 1/Shwo S01E0"+e+".mkv", "Films/Show/Season 1/Show S01E0"+e+".mkv")
			}
			if res := h.look(); res.Moved != 3 {
				h.t.Errorf("%+v, want three moves", res)
			}
			h.shows("Show 1x1; Show 1x2; Show 1x3")
			h.finds("shwo", 0)
			h.marked(map[string]string{"ann Films/Show/Season 1/Show S01E01.mkv": "watched"})
			if n := count(h.t, h.d, `SELECT count(*) FROM track_memory WHERE audio_lang='de' AND scope_id=(SELECT id FROM items WHERE kind='show')`); n != 1 {
				h.t.Error("the language picked for the show is forgotten")
			}
			if n := count(h.t, h.d, `SELECT created_at FROM items WHERE kind='show'`); n != 5000 {
				h.t.Error("the show counts as new")
			}
		}},
		{"only capital letters change", films, func(h *house) {
			h.film("Films/some movie (2001).mkv", "one")
			h.film("Films/good show S01E01.mkv", "episode 1")
			h.look()
			h.watch("ann", "Films/some movie (2001).mkv")
			h.move("Films/some movie (2001).mkv", "Films/Some Movie (2001).mkv")
			h.move("Films/good show S01E01.mkv", "Films/Good Show S01E01.mkv")
			h.look()
			h.shows("Some Movie (2001); Good Show 1x1")
			h.marked(map[string]string{"ann Films/Some Movie (2001).mkv": "watched"})
		}},
		{"a film is copied while the folder that it came from is not there", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			h.move("Films/One (2001).mkv", "More/Show S01E01.mkv")
			h.move("Films", "unplugged")
			h.look()
			h.watch("ann", "More/Show S01E01.mkv")
			h.copy("More/Show S01E01.mkv", "More/Zebra (2003).mkv", true)
			h.look()
			// It is a copy of the one that is there, and not of the one that
			// may be on the drive.
			h.marked(map[string]string{"ann More/Show S01E01.mkv": "watched", "ann More/Zebra (2003).mkv": "watched"})
			h.move("unplugged", "Films")
			h.look()
			h.look()
			h.marked(map[string]string{"ann More/Show S01E01.mkv": "watched", "ann More/Zebra (2003).mkv": "watched", "ann Films/Two (2002).mkv": ""})
		}},
		{"a film gets another date, and a copy", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			later := time.Now().Add(-time.Hour)
			if err := os.Chtimes(h.path("Films/One (2001).mkv"), later, later); err != nil {
				h.t.Fatal(err)
			}
			h.copy("Films/One (2001).mkv", "Films/Zebra (2003).mkv", false)
			h.look()
			if h.prints { // without one, nobody can know that it is the same film
				h.shows("One (2001) [2]")
				h.marked(map[string]string{"ann Films/One (2001).mkv": "watched", "ann Films/Zebra (2003).mkv": "watched"})
			}
		}},
		{"two films change names, and one is given another, while a folder cannot be read", films, func(h *house) {
			h.film("Films/a/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			h.watch("ann", "Films/Two (2002).mkv")
			h.move("Films/a/One (2001).mkv", "Films/Three (2003).mkv")
			h.move("Films/Two (2002).mkv", "Films/a/One (2001).mkv")
			h.unread("Films/a")
			h.look()
			h.unread("")
			h.look()
			h.shows("One (2001); Three (2003)")
			h.marked(map[string]string{"ann Films/a/One (2001).mkv": "watched"})
		}},
		{"the same, and there is a copy as well", films, func(h *house) {
			h.film("Films/a/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			h.watch("ann", "Films/Two (2002).mkv")
			h.move("Films/a/One (2001).mkv", "Films/Three (2003).mkv")
			h.move("Films/Two (2002).mkv", "Films/a/One (2001).mkv")
			h.copy("Films/a/One (2001).mkv", "Films/Four (2004).mkv", true)
			h.unread("Films/a")
			h.look()
			h.unread("")
			h.look()
			h.shows("Four (2004) [2]; Three (2003)")
			h.finds("one", 1)
			h.marked(map[string]string{"ann Films/a/One (2001).mkv": "watched", "ann Films/Four (2004).mkv": "watched"})
		}},
		{"another program has the file open", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Two (2002).mkv", "two")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.copy("Films/One (2001).mkv", "More/One, again.mkv", false)
			h.remove("Films/One (2001).mkv")
			asked := 0
			touch = func(p string) error {
				if strings.HasSuffix(p, "again.mkv") {
					if asked++; asked > 1 { // it can be seen, and not opened
						return errors.New("the file is in use")
					}
				}
				return nil
			}
			h.look()
			touch = func(string) error { return nil }
			if err := PrintPending(context.Background(), h.d, never); err != nil {
				h.t.Fatal(err)
			}
			h.sound()
			if h.prints {
				h.marked(map[string]string{"ann More/One, again.mkv": "watched"})
			}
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
				defer func() { touch = func(string) error { return nil } }()
				s.tell(h)
			})
		}
	}
}
