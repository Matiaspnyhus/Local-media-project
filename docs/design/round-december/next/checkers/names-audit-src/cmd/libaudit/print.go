package main

import (
	"database/sql"
	"fmt"
)

func Print(d *sql.DB) {
	rows, _ := d.Query(`SELECT i.id, i.kind, i.title, i.year, COALESCE(sh.title,''), COALESCE(i.season_number,0), COALESCE(i.episode_number,0), COALESCE(i.episode_end,0),
		(SELECT count(*) FROM versions v JOIN files f ON f.version_id=v.id AND f.missing=0 WHERE v.item_id=i.id)
		FROM items i LEFT JOIN items sh ON sh.id=i.show_id WHERE i.kind IN ('movie','episode') ORDER BY i.kind DESC, sh.title, i.season_number, i.episode_number, i.sort_title`)
	type it struct {
		id, kind, title, show     string
		year, s, e, end, nf int
	}
	var list []it
	for rows.Next() {
		var x it
		rows.Scan(&x.id, &x.kind, &x.title, &x.year, &x.show, &x.s, &x.e, &x.end, &x.nf)
		list = append(list, x)
	}
	rows.Close()
	hidden := 0
	for _, x := range list {
		if x.kind == "movie" {
			fmt.Printf("  FILM  %q (%d)  files=%d\n", x.title, x.year, x.nf)
		} else {
			fmt.Printf("  SHOW  %q  S%dE%d-%d %q  files=%d\n", x.show, x.s, x.e, x.end, x.title, x.nf)
		}
		if x.nf > 1 {
			hidden += x.nf - 1
			fs, _ := d.Query(`SELECT f.rel_path FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=? ORDER BY f.rel_path`, x.id)
			for fs.Next() {
				var r string
				fs.Scan(&r)
				fmt.Printf("            %s\n", r)
			}
			fs.Close()
		}
	}
	fmt.Printf("items shown: %d; files that sit behind another file of the same item: %d\n", len(list), hidden)
}
