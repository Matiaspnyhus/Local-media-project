package library

import "testing"

func TestChkEpisodeWatchedBeforeTheFingerprintThenMoved(t *testing.T) {
	for _, to := range []string{"More/Show S01E05.mkv", "More/Show S01E04.mkv", "Films/Show S01E04.mkv"} {
		h := newHouse(t, "Films", "More")
		h.prints = false
		h.film("Films/x (1999).mkv", "x")
		h.film("More/y (1998).mkv", "y")
		h.film("Films/Show S01E05.mkv", "the episode")
		h.look()
		h.watch("ann", "Films/Show S01E05.mkv")
		h.move("Films/Show S01E05.mkv", to)
		res := h.look()
		for i := 0; i < 2; i++ {
			PrintPending(t.Context(), h.d, never)
			h.look()
		}
		t.Logf("%-24s added=%d moved=%d missing=%d; ann: %q", to, res.Added, res.Moved, res.Missing, h.mark("ann", to))
	}
}
