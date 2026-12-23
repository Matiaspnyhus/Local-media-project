package library

import (
	"path/filepath"
	"sync"
	"testing"
)

// A film is watched on the first day, before the program has taken its
// fingerprint, and then moved to the library folder that is looked at
// first, so that it turns up there before it is missed where it was.
func TestAFilmIsMovedToTheFirstFolderBeforeItHasAFingerprint(t *testing.T) {
	for _, m := range [][2]string{
		{"More/Show S01E05.mkv", "Films/Show S01E05.mkv"}, {"More/Show S01E05.mkv", "Films/Show S01E04.mkv"}, {"More/Show S01E05.mkv", "Films/Show - 1x05.mkv"},
		{"More/title (2001).mkv", "Films/title (2001).mkv"}, {"More/title (2001).mkv", "Films/The Right Title (2001).mkv"}, {"More/title (2001).mkv", "Films/title (2001)/title.mkv"},
	} {
		t.Run(filepath.Base(m[0])+" to "+filepath.Base(m[1]), func(t *testing.T) {
			h := newHouse(t, "Films", "More")
			h.prints = false
			h.film("Films/Rest (1999).mkv", "rest")
			h.film("More/Another (1998).mkv", "another")
			h.film(m[0], "the film")
			h.look()
			h.watch("ann", m[0])
			h.move(m[0], m[1])
			if res := h.look(); res.Moved != 1 || res.Added+res.Missing != 0 {
				t.Errorf("%+v, want one move", res)
			}
			h.marked(map[string]string{"ann " + m[1]: "watched"})
		})
	}
}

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
