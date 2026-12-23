package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

// What does it cost to ask, every 15 seconds, whether a drive is back?
func TestZZAskingWhetherADriveIsBack(t *testing.T) {
	for _, n := range []int{2000, 10000, 50000} {
		h := newHouse(t, "Films")
		h.film("Films/One (2001).mkv", "one")
		h.look()
		id := h.libs["Films"]
		var version string
		h.d.QueryRow(`SELECT version_id FROM files LIMIT 1`).Scan(&version)
		if _, err := h.d.Exec(`WITH RECURSIVE k(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM k WHERE n<`+strconv.Itoa(n)+`)
			INSERT INTO files(id,version_id,library_id,rel_path,size,mtime,fingerprint) SELECT printf('%032d',n), ?, ?, printf('Some folder %05d (2001)/Some folder %05d (2001) and a longer name 1080p.mkv',n,n), n+5000000, 1700000000+n, printf('%032x',n*7919) FROM k`, version, id); err != nil {
			t.Fatal(err)
		}
		h.d.Exec(`UPDATE libraries SET drive_serial='AB12CD34' WHERE id=?`, id)
		oldD, oldOf := drives, driveOf
		drives = func() ([]drive, error) { return []drive{{`C:\`, "11112222"}}, nil }
		driveOf = func(string) string { return `E:\` }
		os.Rename(h.path("Films"), h.path("Films")+"-off")
		away := func() time.Duration {
			b := time.Now()
			if a, err := StillAway(context.Background(), h.d, id); !a || err != nil {
				t.Fatal(a, err)
			}
			return time.Since(b)
		}
		away()
		best := time.Hour
		for range 5 {
			best = min(best, away())
		}
		h.d.Exec(`UPDATE libraries SET drive_serial='' WHERE id=?`, id)
		plain := time.Hour
		for range 5 {
			plain = min(plain, away())
		}
		drives, driveOf = oldD, oldOf
		fmt.Printf("%d files: %v each time with a drive letter that has a serial number, %v without\n", n, best, plain)
	}
	_ = sql.ErrNoRows
}
