package library

import (
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

// What was watched belongs to a film, and has to stay with that film and
// with no other, however its files are moved about. (The stories in
// moves_test.go are the usual ones; these are the ones that went wrong when
// others tried them.) Each is told twice, as there.
func TestWhatWasWatchedStaysWithItsFilm(t *testing.T) {
	type story struct {
		name    string
		folders []string
		tell    func(h *house)
	}
	films, both := []string{"Films"}, []string{"Films", "More"}
	f := func(show string, season, n int, copy string) string {
		return fmt.Sprintf("Films/%s/Season %d/%s S%02dE%02d%s.mkv", show, season, show, season, n, copy)
	}
	flat := func(show string, season, n int) string {
		return fmt.Sprintf("Films/%s S%02dE%02d.mkv", show, season, n)
	}
	for _, s := range []story{
		{"only the better copies of a season get the next number", films, func(h *house) {
			file := func(n int, copy string) string { return fmt.Sprintf("Films/Show/Show S01E%02d %s.mkv", n, copy) }
			for i := 1; i <= 6; i++ {
				h.film(file(i, "720p"), fmt.Sprint("small ", i))
				h.film(file(i, "1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			h.watch("ann", file(1, "720p"))
			h.stop("ben", file(2, "720p"), 50)
			for i := 6; i >= 1; i-- {
				h.move(file(i, "1080p"), file(i+1, "1080p"))
			}
			h.look()
			h.shows("Show 1x1; Show 1x2 [2]; Show 1x3 [2]; Show 1x4 [2]; Show 1x5 [2]; Show 1x6 [2]; Show 1x7")
			// What was watched goes with each file, and no further.
			ann, ben := []string{"watched", "watched", "", "", "", "", ""}, []string{"", "at 50", "at 50", "", "", "", ""}
			for i := range 7 {
				for _, copy := range []string{"720p", "1080p"} {
					if p := file(i+1, copy); i+1 < 7 && copy == "720p" || i > 0 && copy == "1080p" {
						h.marked(map[string]string{"ann " + p: ann[i], "ben " + p: ben[i]})
					}
				}
			}
		}},
		{"a row of films gets names that other files keep", films, func(h *house) {
			names := []string{"Film A (2001)", "Film B (2002)", "Film C (2003)", "Film D (2004)"}
			for _, n := range names {
				h.film("Films/"+n+" 720p.mkv", n+" small")
				h.film("Films/"+n+" 1080p.mkv", n+" large")
			}
			h.look()
			h.watch("ann", "Films/Film A (2001) 720p.mkv")
			h.d.Exec(`INSERT INTO track_memory(user_id,scope_id,audio_lang) VALUES('ann',?,'de')`, h.item("Films/Film A (2001) 720p.mkv"))
			h.remove("Films/Film D (2004) 1080p.mkv")
			for i := len(names) - 1; i > 0; i-- {
				h.move("Films/"+names[i-1]+" 1080p.mkv", "Films/"+names[i]+" 1080p.mkv")
			}
			h.look()
			for i, want := range []string{"watched", "watched", "", ""} {
				p := "Films/" + names[i] + " 720p.mkv"
				h.marked(map[string]string{"ann " + p: want})
				if got := count(h.t, h.d, `SELECT count(*) FROM track_memory WHERE user_id='ann' AND audio_lang='de' AND scope_id=?`, h.item(p)) > 0; got != (want != "") {
					h.t.Errorf("%s: the language picked for the first film counts for it: %v", names[i], got)
				}
			}
		}},
		{"the films of two drives are put together", both, func(h *house) {
			h.film("Films/Film (2001) 720p.mkv", "film, small")
			h.film("More/Film (2001) 1080p.mkv", "film, large")
			for _, e := range []string{"1", "2"} {
				h.film("Films/Show/Show S01E0"+e+" 720p.mkv", "small "+e)
				h.film("More/Show/Show S01E0"+e+" 1080p.mkv", "large "+e)
			}
			h.film("Films/Something else (1999).mkv", "else")
			h.look()
			h.watch("ann", "Films/Film (2001) 720p.mkv")
			h.watch("ann", "Films/Show/Show S01E01 720p.mkv")
			h.stop("ben", "More/Show/Show S01E02 1080p.mkv", 12)
			h.move("Films/Film (2001) 720p.mkv", "More/Film (2001) 720p.mkv")
			for _, e := range []string{"1", "2"} {
				h.move("Films/Show/Show S01E0"+e+" 720p.mkv", "More/Show/Show S01E0"+e+" 720p.mkv")
			}
			h.look()
			h.shows("Film (2001) [2]; Something else (1999); Show 1x1 [2]; Show 1x2 [2]")
			h.marked(map[string]string{"ann More/Film (2001) 1080p.mkv": "watched", "ann More/Show/Show S01E01 1080p.mkv": "watched",
				"ann More/Show/Show S01E02 1080p.mkv": "", "ben More/Show/Show S01E02 720p.mkv": "at 12"})
		}},
		{"a film gets the name of one that was deleted, whose better copy was another film", films, func(h *house) {
			h.film("Films/Rest (1999).mkv", "rest")
			h.film("Films/Alpha (2001).mkv", "alpha")
			h.film("Films/Gamma (2003).mkv", "really alpha")
			h.look()
			h.remove("Films/Alpha (2001).mkv")
			h.film("Films/Alpha (2001) 1080p.mkv", "really beta")
			h.look()
			h.move("Films/Alpha (2001) 1080p.mkv", "Films/Beta (2005).mkv")
			h.look()
			h.watch("ann", "Films/Beta (2005).mkv")
			h.move("Films/Gamma (2003).mkv", "Films/Alpha (2001).mkv")
			h.look()
			h.look()
			h.shows("Alpha (2001); Beta (2005); Rest (1999)")
			h.marked(map[string]string{"ann Films/Alpha (2001).mkv": "", "ann Films/Beta (2005).mkv": "watched"})
		}},
		{"the same, and the film is fetched again", films, func(h *house) {
			h.film("Films/Alpha (2001).mkv", "alpha")
			h.look()
			h.remove("Films/Alpha (2001).mkv")
			h.film("Films/Alpha (2001) 1080p.mkv", "really beta")
			h.look()
			h.move("Films/Alpha (2001) 1080p.mkv", "Films/Beta (2005).mkv")
			h.look()
			h.watch("ann", "Films/Beta (2005).mkv")
			h.film("Films/Alpha (2001).mkv", "alpha, once more")
			h.look()
			h.shows("Alpha (2001); Beta (2005)")
			h.marked(map[string]string{"ann Films/Alpha (2001).mkv": "", "ann Films/Beta (2005).mkv": "watched"})
		}},
		{"the same, and it comes back out of the wastebasket", films, func(h *house) {
			h.film("Films/Alpha (2001).mkv", "alpha")
			h.look()
			h.watch("ann", "Films/Alpha (2001).mkv")
			h.move("Films/Alpha (2001).mkv", "wastebasket.mkv")
			h.film("Films/Alpha (2001) 1080p.mkv", "really beta")
			h.look()
			h.move("Films/Alpha (2001) 1080p.mkv", "Films/Beta (2005).mkv")
			h.look()
			h.move("wastebasket.mkv", "Films/Alpha (2001).mkv")
			h.look()
			h.shows("Alpha (2001); Beta (2005)")
			h.finds("alpha", 1)
			h.marked(map[string]string{"ann Films/Alpha (2001).mkv": "watched"})
		}},
		{"an episode known for longer gets the number of one that was deleted", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.film("Films/Show S01E02.mkv", "episode 2")
			h.look()
			h.d.Exec(`UPDATE items SET created_at=created_at-7*24*60*60`)
			h.film("Films/Show S01E03.mkv", "episode 3")
			h.look()
			h.watch("ann", "Films/Show S01E03.mkv")
			h.remove("Films/Show S01E03.mkv")
			h.move("Films/Show S01E02.mkv", "Films/Show S01E03.mkv")
			h.look()
			h.shows("Show 1x1; Show 1x3")
			h.marked(map[string]string{"ann Films/Show S01E03.mkv": ""})
		}},
		{"an episode is deleted, and those after it move up and are written another way", films, func(h *house) {
			for _, e := range []string{"1", "2", "3"} {
				h.film("Films/Show/Show S01E0"+e+".mkv", "episode "+e)
			}
			h.look()
			h.watch("ann", "Films/Show/Show S01E01.mkv")
			h.stop("ann", "Films/Show/Show S01E03.mkv", 8)
			h.move("Films/Show/Show S01E01.mkv", "wastebasket.mkv")
			h.look()
			h.move("Films/Show/Show S01E02.mkv", "Films/Show/Show 1x01.mkv")
			h.move("Films/Show/Show S01E03.mkv", "Films/Show/Show 1x02.mkv")
			h.look()
			h.shows("Show 1x1; Show 1x2")
			if !h.prints {
				return // should the first come back, nothing would tell that it is the first
			}
			h.marked(map[string]string{"ann Films/Show/Show 1x01.mkv": "", "ann Films/Show/Show 1x02.mkv": "at 8"})
			h.move("wastebasket.mkv", "Films/Show/Show 1x00.mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Show/Show 1x00.mkv": "watched", "ann Films/Show/Show 1x01.mkv": ""})
		}},
		{"a better copy is put on the other drive, and then the old one is deleted", both, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.film("Films/Show S01E01.mkv", "episode 1")
			h.film("Films/Show S01E02.mkv", "episode 2")
			h.film("Films/Rest (1999).mkv", "rest")
			h.film("More/Another (1999).mkv", "another")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.stop("ben", "Films/One (2001).mkv", 30)
			h.watch("ann", "Films/Show S01E01.mkv")
			h.film("More/One (2001)/One (2001) 2160p.mkv", "one, sharper")
			h.film("More/Show/Show S01E01.mkv", "episode 1, sharper")
			h.film("More/Show/Show S01E02.mkv", "episode 2, sharper")
			h.film("More/One (2009).mkv", "one, filmed again")
			h.look()
			h.remove("Films/One (2001).mkv")
			h.remove("Films/Show S01E01.mkv")
			h.remove("Films/Show S01E02.mkv")
			h.look()
			h.shows("Another (1999); One (2001); One (2009); Rest (1999); Show 1x1; Show 1x2")
			h.marked(map[string]string{"ann More/One (2001)/One (2001) 2160p.mkv": "watched", "ben More/One (2001)/One (2001) 2160p.mkv": "at 30",
				"ann More/Show/Show S01E01.mkv": "watched", "ann More/Show/Show S01E02.mkv": "", "ann More/One (2009).mkv": ""})
		}},
		{"a better copy, and the old one moves to the other folder", both, func(h *house) {
			if !h.prints {
				return // nothing is known then that would tell
			}
			h.film("Films/One (2001).mkv", "one")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.move("Films/One (2001).mkv", "More/The first one (1991).mkv")
			h.film("Films/One (2001).mkv", "one, sharper")
			h.look()
			h.shows("One (2001); The first one (1991)")
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched", "ann More/The first one (1991).mkv": "watched"})
		}},
		{"an episode is moved and gets another number while its old drive is unplugged", both, func(h *house) {
			h.film("Films/Show S01E01.mkv", "one")
			h.film("Films/Other (2002).mkv", "other")
			h.film("More/Rest (1999).mkv", "rest")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.move("Films/Show S01E01.mkv", "More/Show S01E02.mkv")
			h.move("Films", "unplugged")
			h.look()
			h.marked(map[string]string{"ann More/Show S01E02.mkv": "watched"})
			// It was not watched after all, and that holds when the drive
			// is back.
			if err := SetWatched(h.d, "ann", h.item("More/Show S01E02.mkv"), false); err != nil {
				h.t.Fatal(err)
			}
			h.move("unplugged", "Films")
			h.look()
			h.look()
			h.shows("Other (2002); Rest (1999); Show 1x2")
			h.marked(map[string]string{"ann More/Show S01E02.mkv": ""})
		}},
		{"two films in two folders had each other's names", both, func(h *house) {
			h.film("Films/One (2001).mkv", "really two")
			h.film("More/Two (2002).mkv", "really one")
			h.film("Films/Rest (1999).mkv", "rest")
			h.film("More/Another (1998).mkv", "another")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.stop("ben", "More/Two (2002).mkv", 10)
			h.move("Films/One (2001).mkv", "x.mkv")
			h.move("More/Two (2002).mkv", "Films/One (2001).mkv")
			h.move("x.mkv", "More/Two (2002).mkv")
			h.look()
			h.shows("Another (1998); One (2001); Rest (1999); Two (2002)")
			h.marked(map[string]string{"ann Films/One (2001).mkv": "", "ann More/Two (2002).mkv": "watched",
				"ben Films/One (2001).mkv": "at 10", "ben More/Two (2002).mkv": ""})
		}},
		{"a film gets another name, and is copied as well", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.look()
			h.watch("ann", "Films/One (2001).mkv")
			h.move("Films/One (2001).mkv", "Films/Number One (2001).mkv")
			h.copy("Films/Number One (2001).mkv", "Films/Copies/The First (2001).mkv", true)
			h.look()
			h.marked(map[string]string{"ann Films/Number One (2001).mkv": "watched", "ann Films/Copies/The First (2001).mkv": "watched"})
		}},
		{"a mark is taken back, and the film had another name before", films, func(h *house) {
			if !h.prints {
				return
			}
			h.film("Films/Show S01E01.mkv", "one")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.copy("Films/Show S01E01.mkv", "Films/Show S01E02.mkv", false)
			h.look()
			h.remove("Films/Show S01E01.mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Show S01E02.mkv": "watched"})
			if err := SetWatched(h.d, "ann", h.item("Films/Show S01E02.mkv"), false); err != nil {
				h.t.Fatal(err)
			}
			h.move("Films/Show S01E02.mkv", "Films/Show S01E03.mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Show S01E03.mkv": ""})
		}},
		{"a film comes back that is there a second time by now", films, func(h *house) {
			h.film("Films/One (2001).mkv", "the same")
			h.film("Films/Two (2002).mkv", "the same")
			h.film("Films/Rest (1999).mkv", "rest")
			h.look()
			h.shows("One (2001); Rest (1999); Two (2002)")
			h.move("Films/One (2001).mkv", "wastebasket.mkv")
			h.look()
			h.move("wastebasket.mkv", "Films/found again.mkv")
			h.look()
			h.shows("Rest (1999); Two (2002) [2]")
		}},
		{"a disc is copied under the name that one before it had", films, func(h *house) {
			h.film("Films/rips/title_t00.mkv", "the first disc")
			h.look()
			h.watch("ann", "Films/rips/title_t00.mkv")
			h.takeOut("Films")
			h.add("Films")
			h.look()
			h.marked(map[string]string{"ann Films/rips/title_t00.mkv": "watched"})
			h.move("Films/rips/title_t00.mkv", "Films/One (2001).mkv")
			h.look()
			h.film("Films/rips/title_t00.mkv", "the second disc")
			h.look()
			// What was put aside has been given back, and only once.
			h.marked(map[string]string{"ann Films/One (2001).mkv": "watched", "ann Films/rips/title_t00.mkv": ""})
		}},
		{"what was picked for a film that is one with another by now", films, func(h *house) {
			h.film("Films/Flim (2001).mkv", "small")
			h.film("Films/Film (2001) 1080p.mkv", "large")
			h.look()
			h.d.Exec(`INSERT INTO track_memory(user_id,scope_id,audio_lang) VALUES('ann',?,'de')`, h.item("Films/Flim (2001).mkv"))
			h.move("Films/Flim (2001).mkv", "Films/Film (2001) 720p.mkv")
			h.look()
			h.shows("Film (2001) [2]")
			if count(h.t, h.d, `SELECT count(*) FROM track_memory WHERE user_id='ann' AND audio_lang='de' AND scope_id=?`, h.item("Films/Film (2001) 1080p.mkv")) != 1 {
				h.t.Error("the language picked for it is forgotten")
			}
		}},
		{"subtitles are renamed, and deleted", films, func(h *house) {
			h.film("Films/One (2001).mkv", "one")
			h.write("Films/One (2001).en.srt", []byte("words"))
			h.write("Films/One (2001).fr.srt", []byte("mots"))
			h.look()
			h.move("Films/One (2001).en.srt", "Films/One (2001).de.srt")
			h.remove("Films/One (2001).fr.srt")
			h.look()
			var got []string
			pairs, err := idPairs(h.d, `SELECT rel_path, language FROM sidecars ORDER BY rel_path`)
			if err != nil {
				h.t.Fatal(err)
			}
			for _, p := range pairs {
				got = append(got, p[0])
			}
			if want := []string{"One (2001).de.srt"}; !slices.Equal(got, want) {
				h.t.Errorf("the subtitles are %q, want %q", got, want)
			}
		}},
		{"an episode is deleted in both qualities, and the rest gets the next numbers", films, func(h *house) {
			file := func(n int, copy string) string { return fmt.Sprintf("Films/Show/Show S01E%02d %s.mkv", n, copy) }
			for i := 1; i <= 5; i++ {
				h.film(file(i, "720p"), fmt.Sprint("small ", i))
				h.film(file(i, "1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			h.watch("ann", file(1, "720p"))
			h.watch("ann", file(2, "720p"))
			h.watch("ann", file(3, "1080p"))
			h.stop("ben", file(4, "1080p"), 50)
			for _, copy := range []string{"720p", "1080p"} {
				h.remove(file(2, copy))
				for i := 3; i <= 5; i++ {
					h.move(file(i, copy), file(i-1, copy))
				}
			}
			h.film("Films/Brand New (2020).mkv", "new")
			h.look() // (this look used to fail, and so did every later one)
			h.shows("Brand New (2020); Show 1x1 [2]; Show 1x2 [2]; Show 1x3 [2]; Show 1x4 [2]")
			h.marked(map[string]string{"ann " + file(1, "1080p"): "watched", "ann " + file(2, "720p"): "watched", "ann " + file(3, "720p"): "", "ben " + file(3, "720p"): "at 50"})
		}},
		{"better copies of a show come under a wrong title, which is put right when the old ones are gone", films, func(h *house) {
			file := func(show string, n int, copy string) string {
				return fmt.Sprintf("Films/%s/%s S01E%02d %s.mkv", show, show, n, copy)
			}
			for i := 1; i <= 4; i++ {
				h.film(file("Good Show", i, "720p"), fmt.Sprint("small ", i))
			}
			h.look()
			h.watch("ann", file("Good Show", 1, "720p"))
			h.stop("ben", file("Good Show", 3, "720p"), 40)
			for i := 1; i <= 4; i++ {
				h.film(file("Good Show US", i, "1080p"), fmt.Sprint("large ", i))
			}
			h.look()
			for i := 1; i <= 4; i++ {
				h.remove(file("Good Show", i, "720p"))
			}
			h.look()
			for i := 1; i <= 4; i++ {
				h.move(file("Good Show US", i, "1080p"), file("Good Show", i, "1080p"))
			}
			h.look()
			h.shows("Good Show 1x1; Good Show 1x2; Good Show 1x3; Good Show 1x4")
			h.marked(map[string]string{"ann " + file("Good Show", 1, "1080p"): "watched", "ann " + file("Good Show", 2, "1080p"): "", "ben " + file("Good Show", 3, "1080p"): "at 40"})
		}},
		{"a better copy comes with a wrong season", films, func(h *house) {
			h.film("Films/Show S01E05 720p.mkv", "small")
			h.look()
			h.watch("ann", "Films/Show S01E05 720p.mkv")
			h.film("Films/Show S10E05 1080p.mkv", "large")
			h.look()
			h.remove("Films/Show S01E05 720p.mkv")
			h.look()
			h.move("Films/Show S10E05 1080p.mkv", "Films/Show S01E05 1080p.mkv")
			h.look()
			h.marked(map[string]string{"ann Films/Show S01E05 1080p.mkv": "watched"})
		}},
		{"two shows of one name from different years, on two drives", both, func(h *house) {
			old := func(n int) string {
				return fmt.Sprintf("Films/Star Watch (1978)/Season 1/Star Watch (1978) S01E%02d.mkv", n)
			}
			again := func(n int) string {
				return fmt.Sprintf("More/Star Watch (2003)/Season 1/Star Watch (2003) S01E%02d.mkv", n)
			}
			h.film(old(1), "old 1")
			h.film(old(2), "old 2")
			h.film("More/Other (1998).mkv", "other")
			h.look()
			h.watch("ann", old(1))
			h.film(again(1), "new 1")
			h.film(again(2), "new 2")
			h.look()
			h.marked(map[string]string{"ann " + again(1): "", "ann " + again(2): "", "ann " + old(1): "watched"})
		}},
		{"a first season was really the second, and the real first one is put in its place", films, func(h *house) {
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
		{"it was another show of a like name, and the right one is put in its place", films, func(h *house) {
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
		{"the first season is deleted and the others move up, all at once", films, func(h *house) {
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
		{"the first season is deleted, and some days later the others move up", films, func(h *house) {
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
		{"all seasons get the next number, and a new first one comes", films, func(h *house) {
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
		{"an episode was really a film, and the right episode is put in its place", films, func(h *house) {
			h.film("Films/Show S01E01.mkv", "really a film")
			h.film("Films/Show S01E02.mkv", "two")
			h.look()
			h.watch("ann", "Films/Show S01E01.mkv")
			h.move("Films/Show S01E01.mkv", "Films/The Show Movie (2004).mkv")
			h.film("Films/Show S01E01.mkv", "really one")
			h.look()
			h.marked(map[string]string{"ann Films/The Show Movie (2004).mkv": "watched", "ann Films/Show S01E01.mkv": ""})
		}},
		{"the first season is deleted in both qualities, and the others move up", films, func(h *house) {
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
			h.marked(map[string]string{"ben " + f("Show", 2, 1, " 1080p"): "watched", "ben " + f("Show", 1, 1, " 1080p"): ""})
			if h.prints { // (without a fingerprint a deleted episode keeps its number, see retire)
				h.marked(map[string]string{"ann " + f("Show", 1, 1, " 720p"): ""})
			}
		}},
		{"seasons in two qualities get the next number, and an old copy of one episode had been deleted", films, func(h *house) {
			for _, c := range []string{" 720p", " 1080p"} {
				h.film(f("Show", 1, 1, c), "one"+c)
				h.film(f("Show", 2, 1, c), "two"+c)
			}
			h.film(f("Show", 3, 1, " 720p"), "three")
			h.look()
			h.watch("ann", f("Show", 2, 1, " 1080p"))
			h.remove(f("Show", 2, 1, " 720p"))
			h.look()
			h.move(f("Show", 3, 1, " 720p"), f("Show", 4, 1, " 720p"))
			h.move(f("Show", 2, 1, " 1080p"), f("Show", 3, 1, " 1080p"))
			for _, c := range []string{" 720p", " 1080p"} {
				h.move(f("Show", 1, 1, c), f("Show", 2, 1, c))
			}
			h.look()
			h.shows("Show 2x1 [2]; Show 3x1; Show 4x1")
			h.marked(map[string]string{"ann " + f("Show", 2, 1, " 1080p"): "", "ann " + f("Show", 3, 1, " 1080p"): "watched", "ann " + f("Show", 4, 1, " 720p"): ""})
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

// A film is watched on the first day, before the program has taken its
// fingerprint, and then moved to the library folder that is looked at
// first, so that it turns up there before it is missed where it was.
func TestAFilmIsMovedToTheFirstFolderBeforeItHasAFingerprint(t *testing.T) {
	for _, m := range [][2]string{
		{"More/Show S01E05.mkv", "Films/Show S01E05.mkv"}, {"More/Show S01E05.mkv", "Films/Show S01E04.mkv"}, {"More/Show S01E05.mkv", "Films/Show - 1x05.mkv"},
		{"More/title (2001).mkv", "Films/title (2001).mkv"}, {"More/title (2001).mkv", "Films/The Right Title (2001).mkv"}, {"More/title (2001).mkv", "Films/title (2001)/title.mkv"},
	} {
		t.Run(filepath.Base(m[0])+" to "+filepath.Base(m[1]), func(t *testing.T) {
			h := newHouse(t, "Films", "More")
			h.prints = false
			h.film("Films/Rest (1999).mkv", "rest")
			h.film("More/Another (1998).mkv", "another")
			h.film(m[0], "the film")
			h.look()
			h.watch("ann", m[0])
			h.move(m[0], m[1])
			if res := h.look(); res.Moved != 1 || res.Added+res.Missing != 0 {
				t.Errorf("%+v, want one move", res)
			}
			h.marked(map[string]string{"ann " + m[1]: "watched"})
		})
	}
}

// Two films have each other's names, and that is put right while both wait
// to be inspected. What is read must not be stored for the wrong one.
func TestFilesRenamedWhileTheyWaitToBeInspected(t *testing.T) {
	h, ff := clips(t, 1)
	h.film("Films/Film 2 (2002).mp4", "nothing that can be played")
	h.look()
	var once sync.Once
	faulty(t, func(string) error {
		once.Do(func() {
			h.move("Films/Film 1 (2001).mp4", "Films/x")
			h.move("Films/Film 2 (2002).mp4", "Films/Film 1 (2001).mp4")
			h.move("Films/x", "Films/Film 2 (2002).mp4")
		})
		return nil
	})
	if res := h.inspect(ff, "v1"); res.Inspected+res.Failed+res.PutOff != 0 {
		t.Errorf("%+v, want nothing to be stored", res)
	}
	h.look()
	if res := h.inspect(ff, "v1"); res.Inspected != 1 || res.Failed != 1 {
		t.Errorf("after the next look: %+v, want both inspected", res)
	}
	for p, want := range map[string]int{"Film 1 (2001).mp4": 2, "Film 2 (2002).mp4": 1} {
		if got := count(t, h.d, `SELECT probed FROM files WHERE rel_path=?`, p); got != want {
			t.Errorf("%s: %d, want %d", p, got, want)
		}
	}
}
