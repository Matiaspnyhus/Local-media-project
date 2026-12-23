package library

import "testing"

// A copy is replaced by a better one that turns out to be another film. It
// gets its right name, and the first film is fetched again under its old one.
func TestChkOldNameComesBackAfterTheItemWasRenamed(t *testing.T) {
	for _, prints := range []bool{true, false} {
		h := newHouse(t, "Films")
		h.prints = prints
		h.film("Films/Rest (1999).mkv", "rest")
		h.film("Films/Alpha (2001).mkv", "alpha old")
		h.look()
		h.remove("Films/Alpha (2001).mkv")
		h.film("Films/Alpha (2001) 1080p.mkv", "really beta")
		h.look()
		t.Log("a better copy:", h.shelf())
		h.move("Films/Alpha (2001) 1080p.mkv", "Films/Beta (2005).mkv")
		h.look()
		t.Log("it was Beta:", h.shelf())
		h.watch("ann", "Films/Beta (2005).mkv")
		h.film("Films/Alpha (2001).mkv", "alpha new")
		h.look()
		h.look()
		if got := h.shelf(); got != "Alpha (2001); Beta (2005); Rest (1999)" {
			t.Errorf("prints %v: the shelf is %s", prints, got)
		}
		h.marked(map[string]string{"ann Films/Alpha (2001).mkv": "", "ann Films/Beta (2005).mkv": "watched"})
		chkDump(t, h, "end")
	}
}

func TestChkOldNumberComesBack(t *testing.T) {
	h := newHouse(t, "Films")
	for i, n := range []string{"1", "2", "3"} {
		h.film("Films/Show S01E0"+n+".mkv", "episode "+string(rune('a'+i)))
	}
	h.look()
	// The first is deleted, and the others move up and are written another way.
	h.remove("Films/Show S01E01.mkv")
	h.move("Films/Show S01E02.mkv", "Films/Show - 1x01.mkv")
	h.move("Films/Show S01E03.mkv", "Films/Show - 1x02.mkv")
	h.look()
	t.Log("moved up:", h.shelf())
	// That was wrong: the numbers go back, and the first is fetched again.
	h.move("Films/Show - 1x02.mkv", "Films/Show - 1x03.mkv")
	h.move("Films/Show - 1x01.mkv", "Films/Show - 1x02.mkv")
	h.look()
	t.Log("back again:", h.shelf())
	h.film("Films/Show S01E01.mkv", "the first again")
	h.look()
	h.look()
	if got := h.shelf(); got != "Show 1x1; Show 1x2; Show 1x3" {
		t.Errorf("the shelf is %s", got)
	}
	chkDump(t, h, "end")
}
