package library

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
)

func TestChkTwoDrivesPutTogether(t *testing.T) {
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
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
	film("Films/rest (1999).mkv", "rest")
	film("Films/Film (2001) 720p.mkv", "f720")
	film("Films/Show/Show S01E01 720p.mkv", "e1 720")
	film("More/Film (2001) 1080p.mkv", "f1080")
	film("More/Show/Show S01E01 1080p.mkv", "e1 1080")
	a, _ := Add(d, filepath.Join(dir, "Films"))
	b, _ := Add(d, filepath.Join(dir, "More"))
	look := func(when string) {
		Scan(d, a)
		Scan(d, b)
		rows, err := d.Query(`SELECT i.title||COALESCE(' '||i.season_number||'x'||i.episode_number,'')||' ['||(SELECT count(*) FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=i.id AND f.missing=0)||']' FROM items i WHERE EXISTS(SELECT 1 FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=i.id AND f.missing=0)`)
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
		sort.Strings(out)
		t.Log(when, strings.Join(out, "; "))
	}
	look("before:")
	os.MkdirAll(filepath.Join(dir, "More/Show"), 0o755)
	for _, n := range []string{"Film (2001) 720p.mkv", "Show/Show S01E01 720p.mkv"} {
		os.Rename(filepath.Join(dir, "Films", n), filepath.Join(dir, "More", n))
	}
	look("put together:")
	look("again:")
}
