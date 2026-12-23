package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
)

func TestChkWatchedThenMovedToTheFirstFolder(t *testing.T) {
	for _, m := range [][2]string{{"More/Show S01E05.mkv", "Films/Show S01E05.mkv"}, {"More/Show S01E05.mkv", "Films/Show S01E04.mkv"},
		{"More/title (2001).mkv", "Films/title (2001).mkv"}, {"More/title (2001).mkv", "Films/The Right Title (2001).mkv"}} {
		d, err := db.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		age := 100 * time.Hour
		film := func(n, c string) {
			p := filepath.Join(dir, n)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(strings.Repeat(c+"|", 9000+100*len(c))), 0o644)
			age -= time.Minute
			at := time.Now().Add(-age)
			os.Chtimes(p, at, at)
		}
		film("Films/x (1999).mkv", "x")
		film("More/y (1998).mkv", "y")
		film(m[0], "the film")
		a, _ := Add(d, filepath.Join(dir, "Films"))
		b, _ := Add(d, filepath.Join(dir, "More"))
		look := func() string {
			ra, _ := Scan(d, a)
			rb, err := Scan(d, b)
			if err != nil {
				t.Fatal(err)
			}
			_ = ra
			_ = rb
			return ""
		}
		look()
		item := func(p string) string {
			var id string
			d.QueryRow(`SELECT v.item_id FROM versions v JOIN files f ON f.version_id=v.id WHERE f.rel_path=? AND f.missing=0`, filepath.Base(p)).Scan(&id)
			return id
		}
		before := item(m[0])
		os.Rename(filepath.Join(dir, m[0]), filepath.Join(dir, m[1]))
		look()
		look()
		t.Logf("%-24s -> %-34s same item as before: %v", m[0], m[1], item(m[1]) == before && before != "")
		d.Close()
	}
}
