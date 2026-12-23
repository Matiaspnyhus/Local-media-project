package library

import "testing"

// Only two seasons: the first is deleted, the second becomes the first.
func TestLCTwoSeasons(t *testing.T) {
	for _, look := range []bool{true, false} {
		h := newHouse(t, "Films")
		h.film("Films/Show S01E01.mkv", "a")
		h.film("Films/Show S02E01.mkv", "b")
		h.look()
		h.watch("ann", "Films/Show S01E01.mkv")
		h.remove("Films/Show S01E01.mkv")
		if look {
			h.look()
		}
		h.move("Films/Show S02E01.mkv", "Films/Show S01E01.mkv")
		h.look()
		t.Logf("look between %v: ann %q", look, h.mark("ann", "Films/Show S01E01.mkv"))
	}
	// A show was watched and deleted; another one, not watched, gets its name.
	h := newHouse(t, "Films")
	h.film("Films/Office S01E01.mkv", "uk")
	h.film("Films/Office US S01E01.mkv", "us")
	h.look()
	h.watch("ann", "Films/Office S01E01.mkv")
	h.remove("Films/Office S01E01.mkv")
	h.look()
	h.move("Films/Office US S01E01.mkv", "Films/Office S01E01.mkv")
	h.look()
	t.Logf("another show gets the name: ann %q", h.mark("ann", "Films/Office S01E01.mkv"))
}
