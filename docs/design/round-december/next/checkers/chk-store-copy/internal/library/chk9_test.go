package library

import "testing"

// Watched before the program has taken its fingerprint, then moved to the
// other library folder: under the same name, and under a better one.
func TestChkWatchedBeforeTheFingerprintThenMoved(t *testing.T) {
	for _, to := range []string{"More/title (2001).mkv", "More/The Right Title (2001).mkv", "Films/The Right Title (2001).mkv"} {
		h := newHouse(t, "Films", "More")
		h.prints = false
		h.film("Films/x (1999).mkv", "x")
		h.film("More/y (1998).mkv", "y")
		h.film("Films/title (2001).mkv", "the film")
		h.look()
		h.watch("ann", "Films/title (2001).mkv")
		h.move("Films/title (2001).mkv", to)
		res := h.look()
		for i := 0; i < 2; i++ {
			PrintPending(t.Context(), h.d, never)
			h.look()
		}
		t.Logf("%-36s added=%d moved=%d missing=%d; ann: %q", to, res.Added, res.Moved, res.Missing, h.mark("ann", to))
	}
}
