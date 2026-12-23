package library

import (
	"sync"
	"testing"
)

// Two films have each other's names, and that is put right while both wait
// to be inspected. What is read must not be stored for the wrong one.
func TestFilesRenamedWhileTheyWaitToBeInspected(t *testing.T) {
	h, ff := clips(t, 1)
	h.film("Films/Film 2 (2002).mp4", "nothing that can be played")
	h.look()
	var once sync.Once
	faulty(t, func(string) error {
		once.Do(func() {
			h.move("Films/Film 1 (2001).mp4", "Films/x")
			h.move("Films/Film 2 (2002).mp4", "Films/Film 1 (2001).mp4")
			h.move("Films/x", "Films/Film 2 (2002).mp4")
		})
		return nil
	})
	if res := h.inspect(ff, "v1"); res.Inspected+res.Failed+res.PutOff != 0 {
		t.Errorf("%+v, want nothing to be stored", res)
	}
	h.look()
	if res := h.inspect(ff, "v1"); res.Inspected != 1 || res.Failed != 1 {
		t.Errorf("after the next look: %+v, want both inspected", res)
	}
	for p, want := range map[string]int{"Film 1 (2001).mp4": 2, "Film 2 (2002).mp4": 1} {
		if got := count(t, h.d, `SELECT probed FROM files WHERE rel_path=?`, p); got != want {
			t.Errorf("%s: %d, want %d", p, got, want)
		}
	}
}
