package library

import "testing"

// A film with a title from the web or from its info file goes away for a
// while and is back. It keeps what is known of it.
func TestVerReturnedKeepsItsTitle(t *testing.T) {
	for _, nfo := range []bool{false, true} {
		h := newHouse(t, "Films")
		h.film("Films/x (1999).mkv", "x")
		h.film("Films/Alph (2001).mkv", "alpha")
		h.film("Films/Shw/Shw S01E01.mkv", "one")
		h.film("Films/Shw/Shw S01E02.mkv", "two")
		if nfo {
			h.write("Films/Alph (2001).nfo", []byte("<movie><title>Alpha the Great</title><year>2002</year><plot>P</plot></movie>"))
		}
		h.look()
		if !nfo {
			h.d.Exec(`UPDATE items SET title='Alpha the Great', sort_title='alpha the great', year=2002, overview='P', tmdb_id=5, poster='p.jpg', name_source='tmdb', lookup_state=1 WHERE id=?`, h.item("Films/Alph (2001).mkv"))
			h.d.Exec(`UPDATE items SET title='The Real Show', year=2009, tmdb_id=6, poster='s.jpg', name_source='tmdb', lookup_state=1 WHERE kind='show'`)
		}
		h.watch("ann", "Films/Alph (2001).mkv")
		h.watch("ann", "Films/Shw/Shw S01E01.mkv")
		t.Log("before: ", h.shelf())
		before := h.shelf()
		h.move("Films/Alph (2001).mkv", "bin1.mkv")
		h.move("Films/Shw", "bin2")
		h.look()
		h.move("bin1.mkv", "Films/Alph (2001).mkv")
		h.move("bin2", "Films/Shw")
		h.look()
		h.look()
		if h.shelf() != before {
			t.Errorf("nfo %v: the shelf was %s and is %s", nfo, before, h.shelf())
		}
		var state, posters int
		h.d.QueryRow(`SELECT sum(lookup_state), count(NULLIF(poster,'')) FROM items WHERE kind IN ('movie','show')`).Scan(&state, &posters)
		t.Logf("nfo %v: looked up %d, posters %d", nfo, state, posters)
		if !nfo && (state != 2 || posters != 2) {
			t.Errorf("what was looked up is gone: %d %d", state, posters)
		}
		h.marked(map[string]string{"ann Films/Alph (2001).mkv": "watched", "ann Films/Shw/Shw S01E01.mkv": "watched"})
	}
}
