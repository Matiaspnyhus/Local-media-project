package library

import (
	"os"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// Version 0.3.1 let one library folder be inside another. Such a library is
// still there after the update.
func TestChkNestedFromBefore(t *testing.T) {
	for _, prints := range []bool{true, false} {
		h := newHouse(t, "All")
		h.prints = prints
		os.MkdirAll(h.path("All/Films"), 0o755)
		in := ids.New()
		if _, err := h.d.Exec(`INSERT INTO libraries(id,name,path,created_at) VALUES(?,?,?,?)`, in, "Films", h.path("All/Films"), time.Now().Unix()); err != nil {
			t.Fatal(err)
		}
		libs := []string{h.libs["All"], in}
		look := func() {
			for _, l := range libs {
				res, err := Scan(h.d, l)
				if err != nil {
					t.Fatal(err)
				}
				_ = res
			}
			h.sound()
			if prints {
				PrintPending(t.Context(), h.d, never)
			}
		}
		h.film("All/Films/One (2001).mkv", "one")
		h.film("All/Films/Show S01E01.mkv", "e1")
		h.film("All/Films/Show S01E02.mkv", "e2")
		look()
		t.Log("nested:", h.shelf())
		h.watch("ann", "All/Films/One (2001).mkv")
		h.watch("ann", "All/Films/Show S01E01.mkv")
		h.move("All/Films/One (2001).mkv", "All/Films/Number One (2001).mkv")
		h.move("All/Films/Show S01E02.mkv", "All/Films/Show S01E03.mkv")
		h.move("All/Films/Show S01E01.mkv", "All/Films/Show S01E02.mkv")
		look()
		look()
		t.Log("renamed:", h.shelf(), "| One:", h.mark("ann", "All/Films/Number One (2001).mkv"), "| 1x2:", h.mark("ann", "All/Films/Show S01E02.mkv"), "| 1x3:", h.mark("ann", "All/Films/Show S01E03.mkv"))
		if err := Remove(h.d, in); err != nil {
			t.Fatal(err)
		}
		libs = libs[:1]
		look()
		t.Log("inner one taken out:", h.shelf(), "| One:", h.mark("ann", "All/Films/Number One (2001).mkv"), "| 1x2:", h.mark("ann", "All/Films/Show S01E02.mkv"), "| 1x3:", h.mark("ann", "All/Films/Show S01E03.mkv"))
	}
}

// The folder has moved, and its films have other dates there and are one
// folder deeper; no fingerprint had been taken yet.
func TestChkMovedFolderWithoutPrints(t *testing.T) {
	h := newHouse(t, "Films")
	h.prints = false
	for _, n := range []string{"One (2001)", "Two (2002)", "Show S01E01", "Show S01E02"} {
		h.film("Films/"+n+".mkv", n)
	}
	h.look()
	h.watch("ann", "Films/One (2001).mkv")
	h.watch("ann", "Films/Show S01E01.mkv")
	for _, n := range []string{"One (2001)", "Two (2002)", "Show S01E01", "Show S01E02"} {
		h.copy("Films/"+n+".mkv", "Backup/Films/"+n+".mkv", false)
	}
	c, err := MoveTo(t.Context(), h.d, h.libs["Films"], h.path("Backup"), false)
	t.Logf("%+v %v", c, err)
	h.libs = map[string]string{"Backup": h.libs["Films"]}
	res := h.look()
	t.Logf("%+v", res)
	t.Log(h.shelf(), "| One:", h.mark("ann", "Backup/Films/One (2001).mkv"), "| 1x1:", h.mark("ann", "Backup/Films/Show S01E01.mkv"))
}
