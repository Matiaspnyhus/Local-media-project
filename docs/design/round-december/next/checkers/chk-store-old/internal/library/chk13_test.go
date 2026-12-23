package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
)

func TestChkCascade(t *testing.T) {
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	dir := t.TempDir()
	age := 100 * time.Hour
	film := func(n, c string) {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte(strings.Repeat(c+"|", 9000+100*len(c))), 0o644)
		age -= time.Minute
		at := time.Now().Add(-age)
		os.Chtimes(p, at, at)
	}
	for i := 1; i <= 5; i++ {
		film(fmt.Sprintf("Show S01E0%d 720p.mkv", i), fmt.Sprint("a", i))
		film(fmt.Sprintf("Show S01E0%d 1080p.mkv", i), fmt.Sprint("bb", i))
	}
	a, _ := Add(d, dir)
	Scan(d, a)
	item := func(p string) (id string) {
		d.QueryRow(`SELECT v.item_id FROM versions v JOIN files f ON f.version_id=v.id WHERE f.rel_path=? AND f.missing=0`, p).Scan(&id)
		return
	}
	if _, err := d.Exec(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES('ann','ann','x','member',0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('ann',?,0,5000,1,1)`, item("Show S01E01 720p.mkv")); err != nil {
		t.Fatal(err)
	}
	for i := 5; i >= 1; i-- {
		os.Rename(filepath.Join(dir, fmt.Sprintf("Show S01E0%d 1080p.mkv", i)), filepath.Join(dir, fmt.Sprintf("Show S01E0%d 1080p.mkv", i+1)))
	}
	Scan(d, a)
	Scan(d, a)
	rows, _ := d.Query(`SELECT f.rel_path, COALESCE((SELECT played FROM progress p WHERE p.item_id=v.item_id),0) FROM files f JOIN versions v ON f.version_id=v.id WHERE f.missing=0 ORDER BY 1`)
	defer rows.Close()
	for rows.Next() {
		var p string
		var w int
		rows.Scan(&p, &w)
		t.Log(p, "watched:", w)
	}
}
