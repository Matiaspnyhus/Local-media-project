package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// The owner corrects the name of a file while titles are being looked up.
func TestChkRenamedWhileLookedUp(t *testing.T) {
	f := newFake(t)
	media := t.TempDir()
	put := func(name string, c byte) {
		b := []byte(strings.Repeat(string(rune('a'+c))+"xyz", 2000+int(c)))
		os.WriteFile(filepath.Join(media, name), b, 0o644)
	}
	put("Amelie (2001).mkv", 1)
	put("The Matrix (1999).mkv", 2) // which it is not
	data := t.TempDir()
	d, err := db.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	lib, _ := library.Add(d, media)
	library.Scan(d, lib)
	d.Exec(`UPDATE items SET created_at=created_at-10 WHERE title LIKE 'Amelie%'`) // looked up first
	var once sync.Once
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() {
			os.Rename(filepath.Join(media, "The Matrix (1999).mkv"), filepath.Join(media, "Quiet Harbour (2011).mkv"))
			library.Scan(d, lib)
			var title string
			d.QueryRow(`SELECT i.title FROM items i JOIN versions v ON v.item_id=i.id JOIN files f ON f.version_id=v.id WHERE f.rel_path LIKE 'Quiet%'`).Scan(&title)
			t.Logf("renamed while the first film is looked up; it is now %q", title)
		})
		f.Config.Handler.ServeHTTP(w, r)
	}))
	defer front.Close()
	c := New("shortkey").WithBases(front.URL+"/3", front.URL+"/img")
	for i := 0; i < 3; i++ {
		sum, err := Enrich(context.Background(), d, c, filepath.Join(data, "artwork"))
		t.Logf("%+v %v", sum, err)
		library.Scan(d, lib)
	}
	var title string
	var year, state int
	d.QueryRow(`SELECT i.title, i.year, i.lookup_state FROM items i JOIN versions v ON v.item_id=i.id JOIN files f ON f.version_id=v.id WHERE f.rel_path LIKE 'Quiet%'`).Scan(&title, &year, &state)
	if title != "Quiet Harbour" {
		t.Errorf("the file Quiet Harbour (2011).mkv is listed as %q (%d), looked up: %d", title, year, state)
	}
}
