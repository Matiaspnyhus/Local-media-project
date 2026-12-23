package library

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Nearly every look finds nothing new. It must not write anything then: the
// disk would never come to rest, and somebody might have to wait.
func TestALookThatFindsNothingNewWritesNothing(t *testing.T) {
	h := newHouse(t, "Films", "TV")
	h.film("Films/One (2001)/One (2001).mkv", "one")
	h.write("Films/One (2001)/movie.nfo", []byte("nothing useful"))
	h.write("Films/One (2001)/One (2001).en.srt", []byte("1\n"))
	h.write("Films/One (2001)/poster.jpg", []byte("a picture"))
	h.film("Films/Two (2002).mkv", "two")
	h.write("Films/empty.mkv", nil)
	h.film("TV/Good Show/Season 1/Good Show S01E01.mkv", "s1e1")
	h.write("TV/Good Show/tvshow.nfo", []byte(`<tvshow><title>Good Show</title></tvshow>`))
	h.look()
	h.remove("Films/Two (2002).mkv")
	h.look()

	// SQLite tells each connection whether another one has written.
	var file string
	h.d.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&file)
	other, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	other.SetMaxOpenConns(1)
	version := func() (n int) {
		if err := other.QueryRow(`PRAGMA data_version`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	h.prints = false
	before := version()
	for range 3 {
		if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Total != 3 {
			t.Errorf("%+v", res)
		}
	}
	for _, id := range h.libs {
		if away, err := StillAway(context.Background(), h.d, id); away || err != nil {
			t.Error(away, err)
		}
	}
	if now := version(); now != before {
		t.Error("the look wrote to the database")
	}
	// Nor does a drive that stays away.
	h.move("Films", "unplugged")
	h.look()
	before = version()
	for range 3 {
		h.look()
		StillAway(context.Background(), h.d, h.libs["Films"])
	}
	if now := version(); now != before {
		t.Error("a drive that stays away was written down again and again")
	}
	h.film("TV/Good Show/Season 1/Good Show S01E02.mkv", "s1e2")
	if h.look(); version() == before {
		t.Error("this test does not notice when something is written")
	}
}

// Another program writes a film into the folder while this one looks at it,
// and asks for a look when it is done. Whatever moments the looks come at,
// the film is there once, with what has been watched of it.
func TestAFilmThatIsWrittenWhileTheProgramLooks(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	content := make([]byte, 700<<10)
	for i := range content {
		content[i] = byte(r.UintN(256))
	}
	for _, how := range []string{"in place", "from a name for the time being", "over the old copy"} {
		t.Run(how, func(t *testing.T) {
			h := newHouse(t, "Films")
			h.film("Films/Old (1999).mkv", "old")
			final, temporary := "Films/New (2020)/New (2020).mkv", "Films/New (2020)/New (2020).mkv"
			switch how {
			case "from a name for the time being":
				temporary = "Films/New (2020)/~download 4711.mkv"
			case "over the old copy":
				h.film(final, "new, a worse copy")
			}
			h.look()
			if how == "over the old copy" {
				h.watch("ann", final)
				h.remove(final)
			}
			os.MkdirAll(filepath.Dir(h.path(final)), 0o755)
			f, err := os.Create(h.path(temporary))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			// Each time the drive is asked anything, a little more of the
			// film arrives.
			var mu sync.Mutex
			written := 0
			faulty(t, func(string) error {
				mu.Lock()
				defer mu.Unlock()
				n := min(60<<10, len(content)-written)
				f.Write(content[written : written+n])
				written += n
				return nil
			})
			for i := 0; written < len(content); i++ {
				res := h.look()
				if !res.Unsettled {
					t.Error("the look does not say that something is still being written")
				}
				if i == 0 && how == "in place" {
					// Somebody has begun to watch it already.
					h.stop("ann", final, 7)
				}
			}
			f.Close()
			if temporary != final {
				h.move(temporary, final)
			}
			touch = func(string) error { return nil }
			h.look()
			h.shows("New (2020); Old (1999)")
			want := map[string]string{"in place": "at 7", "over the old copy": "watched"}[how]
			h.marked(map[string]string{"ann " + final: want})
			if n := count(t, h.d, `SELECT count(*) FROM files WHERE missing=0`); n != 2 {
				t.Errorf("%d files are in the library, want 2", n)
			}
			if n := count(t, h.d, `SELECT count(*) FROM items`); n != 2 {
				t.Errorf("%d films are in the library, want 2", n)
			}
			// It is known by its content from now on.
			h.move(final, "Films/Another name altogether.mkv")
			if res := h.look(); res.Moved != 1 || res.Added != 0 {
				t.Errorf("after it was renamed: %+v", res)
			}
			h.marked(map[string]string{"ann Films/Another name altogether.mkv": want})
		})
	}
}

// What earlier versions have stored: the first builds took no fingerprints,
// and v0.3 kept the old one when a file was replaced.
func TestFilesThatEarlierVersionsHaveStored(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/Two (2002).mkv", "two")
	h.film("Films/Three (2003).mkv", "three")
	h.film("Films/Four (2004).mkv", "four")
	h.film("Films/Four, the old copy.mkv", "four, as it was")
	h.look()
	for _, p := range []string{"One (2001)", "Two (2002)", "Three (2003)", "Four (2004)"} {
		h.watch("ann", "Films/"+p+".mkv")
	}
	var old string
	h.d.QueryRow(`SELECT fingerprint FROM files WHERE rel_path='Four, the old copy.mkv'`).Scan(&old)
	h.move("Films/Four, the old copy.mkv", "four.mkv")
	h.look()
	h.d.Exec(`DELETE FROM items WHERE title LIKE 'Four, the%'`)
	h.d.Exec(`DELETE FROM item_fts WHERE title LIKE 'Four, the%'`)
	h.d.Exec(`UPDATE files SET print_size=-1, print_mtime=-1, fingerprint=''`)
	h.d.Exec(`UPDATE files SET fingerprint=? WHERE rel_path='Four (2004).mkv'`, old)

	// Before this version has had the time to take fingerprints, one is
	// renamed, one is moved into a folder, one is deleted, and the old copy
	// of one is put back, whose fingerprint is still on the new one.
	h.move("Films/One (2001).mkv", "Films/Uno (2001).mkv")
	h.move("Films/Two (2002).mkv", "Films/Two (2002)/Two (2002).mkv")
	h.remove("Films/Three (2003).mkv")
	h.move("four.mkv", "Films/Something else.mkv")
	res := h.look()
	if res.Moved != 2 || res.Missing != 1 || res.Added != 1 {
		t.Errorf("%+v", res)
	}
	h.shows("Four (2004); Something else; Two (2002); Uno (2001)")
	h.marked(map[string]string{"ann Films/Uno (2001).mkv": "watched", "ann Films/Two (2002)/Two (2002).mkv": "watched", "ann Films/Four (2004).mkv": "watched", "ann Films/Something else.mkv": ""})
	// By now all have one that is right.
	if n := count(t, h.d, `SELECT count(*) FROM files WHERE missing=0 AND (fingerprint='' OR print_size<>size OR print_mtime<>mtime)`); n != 0 {
		t.Errorf("%d files have no fingerprint, or an old one", n)
	}
	h.move("Films/Four (2004).mkv", "Films/Vier (2004).mkv")
	h.look()
	h.marked(map[string]string{"ann Films/Vier (2004).mkv": "watched"})
}

// No name in a folder can bring the program down. The file is left out,
// and named for the log.
func TestAFileWhoseNameTheProgramCannotRead(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/bad.mkv", "bad")
	h.film("Films/Sub/Two (2002).mkv", "two")
	old := parseName
	defer func() { parseName = old }()
	parseName = func(rel string) info {
		if rel == "bad.mkv" {
			var none []int
			_ = none[len(rel)]
		}
		return old(rel)
	}
	res := h.look()
	if res.Added != 2 || res.Total != 2 || strings.Join(res.LeftOut, " ") != "bad.mkv" {
		t.Errorf("%+v", res)
	}
	h.shows("One (2001); Two (2002)")
	if res := h.look(); res.Added+res.Missing != 0 || len(res.LeftOut) != 1 {
		t.Errorf("the second time: %+v", res)
	}
	parseName = old
	if res := h.look(); res.Added != 1 || len(res.LeftOut) != 0 {
		t.Errorf("when it can be read: %+v", res)
	}
}

// The lookups that everything rests on use their indexes, also when a
// great deal has been put aside.
func TestTakingBackAMarkIsQuick(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.look()
	tx, _ := h.d.Begin()
	for i := range 20000 {
		tx.Exec(`INSERT INTO kept_marks(user_id,folder,rel_path,size,fingerprint,position_ms,duration_ms,played,updated_at,kept_at) VALUES('ann','/x',?,1,?,0,0,1,0,0)`, fmt.Sprint(i), fmt.Sprint("p", i))
	}
	tx.Commit()
	h.watch("ann", "Films/One (2001).mkv")
	began := time.Now()
	for range 5 {
		if err := SetWatched(h.d, "ann", h.item("Films/One (2001).mkv"), false); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("it took %v five times", took)
	}
}
