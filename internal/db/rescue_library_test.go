package db_test

import (
	"database/sql"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

func write(t *testing.T, path string, seed int64) {
	t.Helper()
	b := make([]byte, 20_000)
	rand.New(rand.NewSource(seed)).Read(b)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// household is a library folder with its films, and the program's own folder.
type household struct {
	t           *testing.T
	films, data string
	d           *sql.DB
}

func (h *household) run(q string, args ...any) {
	h.t.Helper()
	if _, err := h.d.Exec(q, args...); err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
}

func (h *household) scan() {
	h.t.Helper()
	rows, err := h.d.Query(`SELECT id FROM libraries`)
	if err != nil {
		h.t.Fatal(err)
	}
	var all []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		all = append(all, id)
	}
	rows.Close()
	for _, id := range all {
		if _, err := library.Scan(h.d, id); err != nil {
			h.t.Fatal(err)
		}
	}
}

// watch is somebody watching a film up to a place, or to its end (-1).
func (h *household) watch(user, title string, place int64, at time.Time) {
	h.t.Helper()
	watched := 0
	if place < 0 {
		watched, place = 1, 0
	}
	res, err := h.d.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at)
		SELECT ?, id, ?, 7000000, ?, ? FROM items WHERE title=? AND kind='movie'
		ON CONFLICT DO UPDATE SET position_ms=excluded.position_ms, played=max(played,excluded.played), updated_at=excluded.updated_at`, user, place, watched, at.Unix(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		h.t.Fatalf("there are %d films called %s", n, title)
	}
}

// says is what one person sees of a film.
func (h *household) says(user, title string) string {
	var place int64
	var watched bool
	err := h.d.QueryRow(`SELECT p.position_ms, p.played FROM progress p JOIN items i ON i.id=p.item_id
		JOIN versions v ON v.item_id=i.id JOIN files f ON f.version_id=v.id AND f.missing=0 WHERE p.user_id=? AND i.title=?`, user, title).Scan(&place, &watched)
	if err != nil {
		return "nothing"
	}
	return fmt.Sprintf("%d s, watched %v", place/1000, watched)
}

// spoil overwrites the page on which an index begins.
func (h *household) spoil(index string) {
	h.t.Helper()
	var page int64
	if err := h.d.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE name=?`, index).Scan(&page); err != nil {
		h.t.Fatal(err)
	}
	h.d.Close()
	f, err := os.OpenFile(filepath.Join(h.data, db.FileName), os.O_RDWR, 0)
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	f.WriteAt([]byte(strings.Repeat("spoilt! ", 512)), (page-1)*4096)
}

func (h *household) open() {
	h.t.Helper()
	d, err := db.Open(h.data)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { d.Close() })
	h.d = d
}

const ane, bo, cato = "0a000000000000000000000000000001", "0b000000000000000000000000000002", "0c000000000000000000000000000003"

// Since the copy was made, films were added, moved and exchanged, a folder
// was taken out, another was added, and somebody joined the household. The
// copy knows nothing of it. What was watched finds its film all the same.
func TestMarksFindTheirFilmsAgain(t *testing.T) {
	root := t.TempDir()
	h := &household{t: t, films: filepath.Join(root, "films"), data: filepath.Join(root, "data")}
	other, third := filepath.Join(root, "other"), filepath.Join(root, "third")
	for i, name := range []string{"Amber Road (2001)", "Blue Harbour (2002)", "Cold Lane (2003)", "Dry Season (2004)"} {
		write(t, filepath.Join(h.films, name+".mkv"), int64(i))
	}
	write(t, filepath.Join(other, "Early Train (2005).mkv"), 10)
	write(t, filepath.Join(other, "Far Island (2006).mkv"), 11)
	h.open()
	h.run(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,'Ane','$argon2id$a','owner',1),(?,'Bo','$argon2id$b','member',1)`, ane, bo)
	for _, f := range []string{h.films, other} {
		if _, err := library.Add(h.d, f); err != nil {
			t.Fatal(err)
		}
	}
	h.scan()
	long, lately := time.Now().Add(-30*24*time.Hour), time.Now().Add(-24*time.Hour)
	h.watch(ane, "Amber Road", 600_000, long)
	h.watch(bo, "Cold Lane", -1, long)
	h.watch(ane, "Early Train", 300_000, long)
	if out, err := db.CopyIfDue(h.d, h.data, time.Now().Add(-20*24*time.Hour)); out == "" || err != nil {
		t.Fatal(out, err)
	}

	// What the copy does not know.
	h.watch(ane, "Amber Road", 1_200_000, lately)
	h.watch(bo, "Amber Road", -1, lately)
	h.watch(bo, "Cold Lane", 900_000, lately) // again
	h.watch(bo, "Early Train", -1, lately)
	h.watch(ane, "Far Island", 700_000, lately)
	write(t, filepath.Join(h.films, "Green Door (2007).mkv"), 20)
	write(t, filepath.Join(third, "High Water (2008).mkv"), 21)
	os.Rename(filepath.Join(h.films, "Blue Harbour (2002).mkv"), filepath.Join(h.films, "x"))
	os.Rename(filepath.Join(h.films, "Dry Season (2004).mkv"), filepath.Join(h.films, "Blue Harbour (2002).mkv"))
	os.Rename(filepath.Join(h.films, "x"), filepath.Join(h.films, "Dry Season (2004).mkv"))
	if _, err := library.Add(h.d, third); err != nil {
		t.Fatal(err)
	}
	h.scan()
	h.run(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,'Cato','$argon2id$c','member',2)`, cato)
	h.watch(ane, "Green Door", -1, lately)
	h.watch(cato, "Green Door", 800_000, lately)
	h.watch(cato, "Amber Road", -1, lately)
	h.watch(bo, "High Water", 500_000, lately)
	h.watch(ane, "Blue Harbour", 400_000, lately)
	var id string
	h.d.QueryRow(`SELECT id FROM libraries WHERE name='other'`).Scan(&id) // (not by its path: a folder for temporary files can have two)
	if err := library.Remove(h.d, id); err != nil {
		t.Fatal(err)
	}

	h.spoil("items_library")
	h.open()
	h.scan()
	if _, err := library.Add(h.d, third); err != nil { // that has to be done again
		t.Fatal(err)
	}
	h.scan()
	for _, want := range []struct{ user, title, says string }{
		{ane, "Amber Road", "1200 s, watched false"},
		{bo, "Amber Road", "0 s, watched true"},
		{cato, "Amber Road", "0 s, watched true"},
		{bo, "Cold Lane", "900 s, watched true"},
		{ane, "Cold Lane", "nothing"},
		{ane, "Blue Harbour", "400 s, watched false"},
		{ane, "Dry Season", "nothing"},
		// Its folder is in the library again, as it was in the copy.
		{ane, "Early Train", "300 s, watched false"},
		{bo, "Early Train", "0 s, watched true"},
		{ane, "Far Island", "700 s, watched false"},
		{ane, "Green Door", "0 s, watched true"},
		{cato, "Green Door", "800 s, watched false"},
		{bo, "Green Door", "nothing"},
		{bo, "High Water", "500 s, watched false"},
	} {
		if got := h.says(want.user, want.title); got != want.says {
			t.Errorf("%s of %s: %s, want %s", want.title, want.user[:2], got, want.says)
		}
	}
}

// The database joins two marks by the same rule as the library does.
func TestTheRuleForTwoMarksIsTheSame(t *testing.T) {
	marks := []library.Mark{
		{}, {Watched: true, At: 100}, {Watched: true, Length: 7_000_000, At: 300}, {Place: 600_000, Length: 7_000_000, At: 100},
		{Place: 900_000, Length: 6_000_000, At: 200}, {Watched: true, Place: 1_200_000, Length: 7_000_000, At: 200}, {Place: 300_000, At: 400},
	}
	h := &household{t: t, data: t.TempDir()}
	h.open()
	h.run(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,'Ane','$argon2id$a','owner',1)`, ane)
	h.run(`INSERT INTO libraries(id,name,path,created_at) VALUES('l','films','/sample/films',1)`)
	set := func(item string, m library.Mark) {
		h.run(`INSERT OR REPLACE INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,?,?)`, ane, item, m.Place, m.Length, m.Watched, m.At)
	}
	pairs := map[string][2]library.Mark{}
	for i, a := range marks {
		for j, b := range marks {
			item := fmt.Sprint("i", i, j)
			pairs[item] = [2]library.Mark{a, b}
			h.run(`INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES(?,'l','movie','x','x',1)`, item)
			if a != (library.Mark{}) {
				set(item, a)
			}
		}
	}
	if _, err := db.CopyIfDue(h.d, h.data, time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	h.run(`DELETE FROM progress`)
	for item, p := range pairs {
		if p[1] != (library.Mark{}) {
			set(item, p[1])
		}
	}
	h.spoil("items_library")
	h.open()
	for item, p := range pairs {
		var got library.Mark
		h.d.QueryRow(`SELECT position_ms, duration_ms, played, updated_at FROM progress WHERE item_id=?`, item).Scan(&got.Place, &got.Length, &got.Watched, &got.At)
		if want := p[0].With(p[1]); got != want {
			t.Errorf("%+v in the copy and %+v since: %+v, want %+v", p[0], p[1], got, want)
		}
	}
}
