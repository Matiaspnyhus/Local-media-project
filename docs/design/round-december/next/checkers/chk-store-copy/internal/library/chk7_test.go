package library

import "testing"

// The same as before, but the file that gets the old name is one the program
// knows already under another name.
func TestChkKnownFileGetsAnOldName(t *testing.T) {
	for _, prints := range []bool{true, false} {
		h := newHouse(t, "Films")
		h.prints = prints
		h.film("Films/Rest (1999).mkv", "rest")
		h.film("Films/Alpha (2001).mkv", "alpha old")
		h.film("Films/Gamma (2003).mkv", "really alpha")
		h.look()
		h.remove("Films/Alpha (2001).mkv")
		h.film("Films/Alpha (2001) 1080p.mkv", "really beta")
		h.look()
		h.move("Films/Alpha (2001) 1080p.mkv", "Films/Beta (2005).mkv")
		h.look()
		t.Log("it was Beta:", h.shelf())
		h.watch("ann", "Films/Beta (2005).mkv")
		h.move("Films/Gamma (2003).mkv", "Films/Alpha (2001).mkv")
		h.look()
		h.look()
		if got := h.shelf(); got != "Alpha (2001); Beta (2005); Rest (1999)" {
			t.Errorf("prints %v: the shelf is %s, want Alpha (2001); Beta (2005); Rest (1999)", prints, got)
		}
		t.Log("ann: Alpha", h.mark("ann", "Films/Alpha (2001).mkv"), "| Beta", h.mark("ann", "Films/Beta (2005).mkv"))
	}
}

// Episode 1 is a bad file: it is deleted, and by mistake the others are moved
// up, written another way. Later that is put right.
func TestChkKnownEpisodeGetsAnOldNumber(t *testing.T) {
	h := newHouse(t, "Films")
	for _, n := range []string{"1", "2", "3"} {
		h.film("Films/Show S01E0"+n+".mkv", "episode "+n)
	}
	h.look()
	h.remove("Films/Show S01E01.mkv")
	h.move("Films/Show S01E02.mkv", "Films/Show 1x01.mkv")
	h.move("Films/Show S01E03.mkv", "Films/Show 1x02.mkv")
	h.look()
	t.Log("moved up:", h.shelf())
	h.move("Films/Show 1x02.mkv", "Films/Show S01E01.mkv") // they were in the wrong order
	h.move("Films/Show 1x01.mkv", "Films/Show S01E02.mkv")
	h.look()
	h.look()
	if got := h.shelf(); got != "Show 1x1; Show 1x2" {
		t.Errorf("the shelf is %s, want Show 1x1; Show 1x2", got)
	}
	chkDump(t, h, "end")
}
