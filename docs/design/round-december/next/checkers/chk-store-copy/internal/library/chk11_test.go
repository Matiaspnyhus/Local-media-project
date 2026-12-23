package library

import "testing"

// To the folder that is looked at first, so that the file is found there
// before it is missed in the other one.
func TestChkWatchedBeforeTheFingerprintThenMovedToTheFirstFolder(t *testing.T) {
	for _, m := range [][2]string{{"More/Show S01E05.mkv", "Films/Show S01E05.mkv"}, {"More/Show S01E05.mkv", "Films/Show S01E04.mkv"}, {"More/Show S01E05.mkv", "Films/Show - 1x05.mkv"},
		{"More/title (2001).mkv", "Films/title (2001).mkv"}, {"More/title (2001).mkv", "Films/The Right Title (2001).mkv"}, {"More/title (2001).mkv", "Films/title (2001)/title.mkv"}} {
		h := newHouse(t, "Films", "More")
		h.prints = false
		h.film("Films/x (1999).mkv", "x")
		h.film("More/y (1998).mkv", "y")
		h.film(m[0], "the film")
		h.look()
		h.watch("ann", m[0])
		h.move(m[0], m[1])
		res := h.look()
		for i := 0; i < 3; i++ {
			PrintPending(t.Context(), h.d, never)
			h.look()
		}
		t.Logf("%-24s -> %-34s added=%d moved=%d missing=%d; ann: %q", m[0], m[1], res.Added, res.Moved, res.Missing, h.mark("ann", m[1]))
	}
}
