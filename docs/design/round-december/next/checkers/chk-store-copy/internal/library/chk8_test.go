package library

import "testing"

// New episodes are put into one library folder, and before the program has
// taken their fingerprints they are moved to the other one, under another
// number. One is watched; then the number is put right again.
func TestChkBackToTheNameItHadInTheOtherFolder(t *testing.T) {
	h := newHouse(t, "Films", "More")
	h.prints = false
	h.film("Films/x (1999).mkv", "x")
	h.film("More/y (1998).mkv", "y")
	h.film("More/Show/Show S01E05.mkv", "five")
	h.look()
	h.move("More/Show/Show S01E05.mkv", "Films/Show/Show S01E04.mkv")
	res := h.look()
	t.Logf("moved to the other folder: %+v %s", res, h.shelf())
	h.watch("ann", "Films/Show/Show S01E04.mkv")
	PrintPending(t.Context(), h.d, never) // the background work goes on
	h.move("Films/Show/Show S01E04.mkv", "Films/Show/Show S01E05.mkv")
	res = h.look()
	t.Logf("the number is put right: %+v %s; ann: %q", res, h.shelf(), h.mark("ann", "Films/Show/Show S01E05.mkv"))
	for i := 0; i < 3; i++ {
		PrintPending(t.Context(), h.d, never)
		h.look()
		t.Logf("after fingerprints and another look: %s; ann: %q", h.shelf(), h.mark("ann", "Films/Show/Show S01E05.mkv"))
	}
	h.marked(map[string]string{"ann Films/Show/Show S01E05.mkv": "watched"})
	chkDump(t, h, "end")
}
