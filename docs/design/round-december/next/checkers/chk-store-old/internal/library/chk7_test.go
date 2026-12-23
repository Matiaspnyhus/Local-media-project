package library

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
)

func TestChkKnownFileGetsAnOldName(t *testing.T) {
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
	move := func(a, b string) { os.Rename(filepath.Join(dir, a), filepath.Join(dir, b)) }
	shelf := func() string {
		rows, err := d.Query(`SELECT i.title||' ('||COALESCE(i.year,0)||') ['||(SELECT group_concat(f.rel_path,' + ') FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=i.id AND f.missing=0)||']' FROM items i WHERE i.kind='movie' AND EXISTS(SELECT 1 FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=i.id AND f.missing=0)`)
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
		return strings.Join(out, "; ")
	}
	film("Rest (1999).mkv", "rest")
	film("Alpha (2001).mkv", "alpha old")
	film("Gamma (2003).mkv", "really alpha")
	lib, err := Add(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	look := func() {
		if _, err := Scan(d, lib); err != nil {
			t.Fatal(err)
		}
		t.Log(shelf())
	}
	_ = context.Background
	look()
	os.Remove(filepath.Join(dir, "Alpha (2001).mkv"))
	film("Alpha (2001) 1080p.mkv", "really beta")
	look()
	move("Alpha (2001) 1080p.mkv", "Beta (2005).mkv")
	look()
	move("Gamma (2003).mkv", "Alpha (2001).mkv")
	look()
	look()
}
