package db

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Several pages at once, and in every third round the file has lost its end
// as well. Nothing may be worse than the copy, and nothing may be invented.
func TestVerManyPages(t *testing.T) {
	home := t.TempDir()
	copied, now := weeks(t, home)
	pages := owners(t, filepath.Join(home, FileName))
	seed := time.Now().UnixNano()
	rnd := rand.New(rand.NewSource(seed))
	t.Logf("seed %d, %d pages", seed, len(pages))
	unnoticed := 0
	for round := range 45 {
		dir := put(t, home)
		path := filepath.Join(dir, FileName)
		n, leaves, whole := 2+rnd.Intn(18), 0, false
		var hit []string
		for range n {
			p := 2 + rnd.Int63n(int64(len(pages)-1))
			b := make([]byte, 4096)
			from := int64(0)
			switch rnd.Intn(4) {
			case 0: // zeros
			case 1:
				b = b[:1+rnd.Intn(900)]
				from = rnd.Int63n(3000)
				rnd.Read(b)
			default:
				rnd.Read(b)
			}
			overwrite(t, path, (p-1)*4096+from, b)
			hit = append(hit, pages[p])
			switch pages[p] {
			case "progress leaf":
				leaves++
			case "progress internal", "sqlite_schema leaf", "sqlite_schema internal":
				whole = true
			}
		}
		if round%3 == 2 {
			st, _ := os.Stat(path)
			os.Truncate(path, st.Size()-4096*int64(1+rnd.Intn(4)))
			whole = true
		}
		left, _ := os.ReadFile(path)
		d, err := Open(dir)
		if err != nil {
			t.Errorf("round %d: did not start: %v (%v)", round, err, hit)
			continue
		}
		note := noteIn(d)
		if note == nil {
			unnoticed++
			d.Close()
			continue
		}
		if kept, err := os.ReadFile(filepath.Join(dir, note.Aside)); err != nil || !bytes.Equal(kept, left) {
			t.Errorf("round %d: the file put aside is not as it was", round)
		}
		got, lost := marksIn(t, d), 0
		for key, want := range now {
			if got[key] == want {
				continue
			}
			lost++
			if got[key] != copied[key] {
				t.Errorf("round %d %s: %+v, the copy has %+v, the damaged file had %+v", round, key, got[key], copied[key], want)
			}
		}
		for key, m := range got {
			if _, known := now[key]; !known {
				t.Errorf("round %d %s: %+v is invented", round, key, m)
			}
		}
		if !whole && lost > 45*leaves {
			t.Errorf("round %d: %d marks lost, %d of their pages were spoilt", round, lost, leaves)
		}
		if note.Since == ReadAll && lost > 0 {
			t.Errorf("round %d: %d marks lost, and the owner is told all are there (%v)", round, lost, hit)
		}
		var said string
		if d.QueryRow(`PRAGMA integrity_check`).Scan(&said); said != "ok" {
			t.Errorf("round %d: the database in use: %s", round, said)
		}
		d.Close()
	}
	t.Logf("%d rounds were not noticed as damage", unnoticed)
}

// Somebody has said "not watched" since the copy was made.
func TestVerTakenBackSinceTheCopy(t *testing.T) {
	dir := t.TempDir()
	weeks(t, dir)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	film := id('i', 0)
	var was int
	d.QueryRow(`SELECT played FROM progress WHERE user_id=? AND item_id=?`, id('u', 0), film).Scan(&was)
	run(t, d, `UPDATE progress SET played=0, position_ms=0, updated_at=? WHERE user_id=? AND item_id=?`, time.Now().Unix(), id('u', 0), film)
	var page int64
	d.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name='items_library'`).Scan(&page)
	d.Close()
	overwrite(t, filepath.Join(dir, FileName), (page-1)*4096, bytes.Repeat([]byte("spoilt! "), 512))
	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var played int
	d.QueryRow(`SELECT played FROM progress WHERE user_id=? AND item_id=?`, id('u', 0), film).Scan(&played)
	t.Logf("in the copy: %d; taken back since; now: %d; the owner is told %q", was, played, noteIn(d).Since)
	if played != 0 {
		t.Error("what was taken back is watched again")
	}
}
