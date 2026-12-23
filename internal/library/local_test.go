package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInfoFilesAndLocalPicturesWin(t *testing.T) {
	media := t.TempDir()
	film := filepath.Join(media, "Films", "odd.name.2019.mkv")
	write(t, film, "film")
	write(t, filepath.Join(media, "Films", "odd.name.2019.nfo"), `<?xml version="1.0"?><movie><title>The Proper Title</title><year>2018</year><plot>What it is about.</plot><uniqueid type="imdb">tt1</uniqueid><uniqueid type="tmdb" default="true">603</uniqueid></movie>`)
	write(t, filepath.Join(media, "Films", "Boxed (2001)", "Boxed (2001).mkv"), "boxed")
	write(t, filepath.Join(media, "Films", "Boxed (2001)", "movie.nfo"), `<movie><title>Boxed!</title><plot>In a folder of its own.</plot></movie>`)
	write(t, filepath.Join(media, "Films", "Boxed (2001)", "poster.jpg"), "jpeg bytes")
	write(t, filepath.Join(media, "Films", "Linked (2002)", "Linked (2002).mkv"), "linked")
	write(t, filepath.Join(media, "Films", "Linked (2002)", "Linked (2002).nfo"), `https://www.themoviedb.org/movie/603`)
	write(t, filepath.Join(media, "TV", "Some Show", "tvshow.nfo"), `<tvshow><title>Some Show: The Series</title><premiered>2015-03-01</premiered><plot>A show.</plot><tmdbid>1396</tmdbid></tvshow>`)
	write(t, filepath.Join(media, "TV", "Some Show", "folder.jpg"), "jpeg bytes")
	write(t, filepath.Join(media, "TV", "Some Show", "Season 01", "Some Show - S01E01.mkv"), "e1")
	write(t, filepath.Join(media, "TV", "Some Show", "Season 01", "Some Show - S01E01.nfo"), `<episodedetails><title>The Beginning</title><plot>It begins.</plot><season>1</season><episode>1</episode></episodedetails>`)
	write(t, filepath.Join(media, "TV", "Some Show", "Season 01", "Some Show - S01E02.mkv"), "e2")
	outside := filepath.Join(t.TempDir(), "secret.nfo")
	write(t, outside, `<movie><title>Stolen</title></movie>`)
	write(t, filepath.Join(media, "Films", "Trick (2003)", "Trick (2003).mkv"), "trick")
	os.Symlink(outside, filepath.Join(media, "Films", "Trick (2003)", "movie.nfo"))

	d := open(t)
	lib, _ := Add(d, media)
	if _, err := Scan(d, lib); err != nil {
		t.Fatal(err)
	}
	row := func(where string) (title, overview, source, poster string, year, tmdb int) {
		t.Helper()
		if err := d.QueryRow(`SELECT title, overview, name_source, poster, year, tmdb_id FROM items WHERE `+where).Scan(&title, &overview, &source, &poster, &year, &tmdb); err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		return
	}
	title, overview, source, _, year, tmdb := row(`kind='movie' AND match_key LIKE 'oddname/%'`)
	if title != "The Proper Title" || year != 2018 || overview != "What it is about." || source != "nfo" || tmdb != 603 {
		t.Errorf("film with its own info file: %q %d %q %s tmdb=%d", title, year, overview, source, tmdb)
	}
	title, _, _, poster, year, _ := row(`kind='movie' AND match_key LIKE 'boxed/%'`)
	if title != "Boxed!" || year != 2001 || poster != "local:Films/Boxed (2001)/poster.jpg" {
		t.Errorf("film in its own folder: %q %d poster %q", title, year, poster)
	}
	if title, _, source, _, _, _ := row(`kind='movie' AND match_key LIKE 'linked/%'`); title != "Linked" || source != "file" {
		t.Errorf("an info file holding only a web address changed the film: %q %s", title, source)
	}
	if title, _, source, _, _, _ := row(`kind='movie' AND match_key LIKE 'trick/%'`); title != "Trick" || source != "file" {
		t.Errorf("an info file linked from outside the library was read: %q %s", title, source)
	}
	title, overview, _, poster, year, tmdb = row(`kind='show'`)
	if title != "Some Show: The Series" || year != 2015 || overview != "A show." || tmdb != 1396 || poster != "local:TV/Some Show/folder.jpg" {
		t.Errorf("show: %q %d %q tmdb=%d poster=%q", title, year, overview, tmdb, poster)
	}
	var sortKey string
	var ep int
	d.QueryRow(`SELECT title, sort_title, episode_number FROM items WHERE kind='episode' AND name_source='nfo'`).Scan(&title, &sortKey, &ep)
	if title != "The Beginning" || sortKey != "0001" || ep != 1 {
		t.Errorf("episode: %q sort %q number %d", title, sortKey, ep)
	}
	// Search finds the proper title; a rescan changes nothing and does not
	// turn the renamed show into a second one.
	if n := count(t, d, `SELECT count(*) FROM item_fts WHERE item_fts MATCH '"proper"*'`); n != 1 {
		t.Errorf("search for the info file's title found %d", n)
	}
	write(t, filepath.Join(media, "TV", "Some Show", "Season 01", "Some Show - S01E03.mkv"), "e3")
	if res, err := Scan(d, lib); err != nil || res.Added != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := count(t, d, `SELECT count(*) FROM items WHERE kind='show'`); n != 1 {
		t.Fatalf("%d shows after a rescan", n)
	}
}

// Info files are read from the drive before the database is held: at that
// moment anybody can still save their place.
func TestNobodyWaitsWhileInfoFilesAreRead(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.look()
	one := h.item("Films/One (2001).mkv")
	for _, n := range []string{"Two (2002)", "Three (2003)", "Four (2004)"} {
		h.film("Films/"+n+"/"+n+".mkv", n)
		h.write("Films/"+n+"/movie.nfo", []byte(`<movie><title>`+n+`</title></movie>`))
	}
	var mu sync.Mutex
	asked := 0
	faulty(t, func(p string) error {
		mu.Lock()
		defer mu.Unlock()
		asked++
		began := time.Now()
		if err := saveReport(h.d, "ann", one, Report{Place: 600_000 + int64(asked), Length: 6_000_000, Played: NotSaid}); err != nil {
			t.Errorf("at %s: %v", p, err)
		}
		// (If the database were held, this would wait for as long as anybody
		// ever waits for it, half a minute. A busy machine needs less.)
		if took := time.Since(began); took > 20*time.Second {
			t.Errorf("saving a place took %v while %s was read", took, p)
		}
		return nil
	})
	h.look()
	if asked < 10 {
		t.Fatalf("the drive was asked only %d times", asked)
	}
	h.finds("two", 1)
}

func TestInfoFilesThatAreOfNoUse(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001)/One (2001).mkv", "one")
	h.write("Films/One (2001)/movie.nfo", []byte("Ripped with love by the people of the internet"))
	h.film("Films/Two (2002)/Two (2002).mkv", "two")
	h.write("Films/Two (2002)/movie.nfo", []byte(`<movie><title>Two of us</title></movie>`))
	var mu sync.Mutex
	read := []string{}
	faulty(t, func(p string) error {
		mu.Lock()
		defer mu.Unlock()
		// (The walk asks for its size and date first. Reading is the second
		// time.)
		if strings.HasSuffix(p, ".nfo") {
			read = append(read, filepath.Base(filepath.Dir(p)))
		}
		return nil
	})
	reads := func() string {
		mu.Lock()
		defer mu.Unlock()
		n := map[string]int{}
		for _, r := range read {
			n[r]++
		}
		read = read[:0]
		return fmt.Sprintf("%d %d", n["One (2001)"]-1, n["Two (2002)"]-1)
	}
	h.look()
	if got := reads(); got != "1 1" {
		t.Errorf("at the first look they were read %s times", got)
	}
	h.shows("One (2001); Two of us (2002)")
	for range 2 {
		h.look()
		if got := reads(); got != "0 0" {
			t.Errorf("at a look that found nothing new they were read %s times", got)
		}
	}
	// Until it is another file.
	h.write("Films/One (2001)/movie.nfo", []byte(`<movie><title>The One</title></movie>`))
	h.look()
	if got := reads(); got != "1 0" {
		t.Errorf("after it was changed they were read %s times", got)
	}
	h.shows("The One (2001); Two of us (2002)")

	// One that cannot be read now is tried again. It has not been found
	// useless.
	h.film("Films/Three (2003)/Three (2003).mkv", "three")
	h.write("Films/Three (2003)/movie.nfo", []byte(`<movie><title>Threesome</title></movie>`))
	times := 0
	touch = func(p string) error {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasSuffix(p, "movie.nfo") && strings.Contains(p, "Three") {
			if times++; times == 2 {
				return os.ErrPermission
			}
		}
		return nil
	}
	h.look()
	h.shows("The One (2001); Three (2003); Two of us (2002)")
	touch = func(string) error { return nil }
	h.look()
	h.shows("The One (2001); Threesome (2003); Two of us (2002)")
	if n := count(t, h.d, `SELECT count(*) FROM dull_infos`); n != 0 {
		t.Errorf("%d files are on the list of useless ones", n)
	}
}

// Only its folder gets another name. The film keeps the title and picture
// it had from the files beside it, and is found as before.
func TestAFolderWithAPictureAndAnInfoFileIsRenamed(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/one 2001/One (2001).mkv", "one")
	h.write("Films/one 2001/One (2001).nfo", []byte(`<movie><title>Number One</title><plot>The first.</plot></movie>`))
	h.write("Films/one 2001/poster.jpg", []byte("a picture"))
	h.film("Films/show/Good Show S01E01.mkv", "s1e1")
	h.film("Films/show/Good Show S01E02.mkv", "s1e2")
	h.write("Films/show/tvshow.nfo", []byte(`<tvshow><title>The Good Show</title></tvshow>`))
	h.write("Films/show/poster.jpg", []byte("another picture"))
	h.look()
	stands := func() string {
		rows, err := h.d.Query(`SELECT title || ' | ' || overview || ' | ' || poster || ' | ' || lookup_state FROM items WHERE kind IN ('movie','show') ORDER BY kind`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			rows.Scan(&s)
			out = append(out, s)
		}
		return strings.Join(out, "\n")
	}
	if got, want := stands(), "Number One | The first. | local:one 2001/poster.jpg | 0\nThe Good Show |  | local:show/poster.jpg | 0"; got != want {
		t.Fatalf("at first:\n%s\nwant\n%s", got, want)
	}
	h.d.Exec(`UPDATE items SET lookup_state=1`) // both were found online
	h.move("Films/one 2001", "Films/One (2001)")
	h.move("Films/show", "Films/TV/The Good Show")
	h.look()
	if got, want := stands(), "Number One | The first. | local:One (2001)/poster.jpg | 1\nThe Good Show |  | local:TV/The Good Show/poster.jpg | 1"; got != want {
		t.Errorf("after the folders were renamed:\n%s\nwant\n%s", got, want)
	}
	h.finds("number", 1)
	h.finds("good", 1)

	// The picture alone is deleted: then the one from online has its turn.
	h.remove("Films/One (2001)/poster.jpg")
	h.look()
	if got, want := stands(), "Number One | The first. |  | 0\nThe Good Show |  | local:TV/The Good Show/poster.jpg | 1"; got != want {
		t.Errorf("after the picture was deleted:\n%s\nwant\n%s", got, want)
	}
	// And put back.
	h.write("Films/One (2001)/folder.png", []byte("a new picture"))
	h.look()
	if got, want := stands(), "Number One | The first. | local:One (2001)/folder.png | 0\nThe Good Show |  | local:TV/The Good Show/poster.jpg | 1"; got != want {
		t.Errorf("with a new picture:\n%s\nwant\n%s", got, want)
	}
}
