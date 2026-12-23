package server

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// The first day: a big folder on a slow drive is being looked through for the
// first time (in the answer to "setup"), and the program is told to close.
func TestZZClosingDuringTheFirstLook(t *testing.T) {
	was := askEvery
	askEvery = time.Second
	e := newEnv(t)
	for n := range 400 {
		p := filepath.Join(e.media, fmt.Sprintf("Film %d (2001)", n))
		os.MkdirAll(p, 0o755)
		os.WriteFile(filepath.Join(p, fmt.Sprintf("Film %d (2001).mkv", n)), nil, 0o644)
	}
	library.SetTouch(func(string) error { time.Sleep(50 * time.Millisecond); return nil }) // 20 answers a second: 40 s for this folder
	e.s.KeepLooking()
	began := time.Now()
	set := make(chan time.Duration, 1)
	go func() {
		e.do("POST", "/api/setup", local, nil, map[string]string{"name": "owner", "password": "a good password", "folder": e.media})
		set <- time.Since(began)
	}()
	time.Sleep(4 * time.Second)
	asked := time.Now()
	e.s.Close()
	t.Logf("closing took %.1f s; the look took %.1f s", time.Since(asked).Seconds(), (<-set).Seconds())
	askEvery = was
}

// The same, when the folder is added later: that look gives way.
func TestZZClosingDuringALaterLook(t *testing.T) {
	was := askEvery
	askEvery = time.Second
	e := newEnv(t)
	c := e.setup()
	more := t.TempDir()
	for n := range 400 {
		p := filepath.Join(more, fmt.Sprintf("Film %d (2001)", n))
		os.MkdirAll(p, 0o755)
		os.WriteFile(filepath.Join(p, fmt.Sprintf("Film %d (2001).mkv", n)), nil, 0o644)
	}
	library.SetTouch(func(string) error { time.Sleep(50 * time.Millisecond); return nil })
	e.s.KeepLooking()
	set := make(chan bool, 1)
	go func() {
		e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": more})
		set <- true
	}()
	time.Sleep(4 * time.Second)
	asked := time.Now()
	e.s.Close()
	t.Logf("closing took %.1f s", time.Since(asked).Seconds())
	<-set
	askEvery = was
}
