package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// Two films on a disk that does not answer (a USB drive that went to sleep
// for good, a network folder whose PC is off) and a healthy one on the PC's
// own disk. Somebody presses Play on both of the first two; then somebody
// else presses Play on the healthy one.
func TestZZHangingLooksHoldUpAHealthyFilm(t *testing.T) {
	e := newConvertEnv(t)
	slow := filepath.Join(t.TempDir(), "ffprobe")
	os.WriteFile(slow, []byte(`#!/bin/sh
case "$*" in
*Stuck*) exec sleep 300 ;;
esac
exec `+probe.Find()+` "$@"
`), 0o755)
	oldFilm(t, e, "Stuck One (1999).mkv", "25")
	oldFilm(t, e, "Stuck Two (1999).mkv", "25")
	oldFilm(t, e, "Healthy Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	e.s.ffprobe = slow
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	play := func(title string) (int, string, time.Duration) {
		at := time.Now()
		w := e.do("POST", "/api/items/"+e.firstItem(c, title)+"/play", remote, c, nil)
		var p struct {
			Error string
			Plan  struct{ Method, Playable string }
		}
		decode(t, w, &p)
		return w.Code, p.Error + p.Plan.Playable + "/" + p.Plan.Method, time.Since(at).Round(100 * time.Millisecond)
	}
	start := time.Now()
	say := func(who string, code int, what string, took time.Duration) {
		t.Logf("at %5.1f s  %-14s answered %d after %v: %s", time.Since(start).Seconds(), who, code, took, what)
	}
	done := make(chan bool, 2)
	for _, f := range []string{"Stuck One", "Stuck Two"} {
		go func() {
			code, what, took := play(f)
			say(f, code, what, took)
			done <- true
		}()
	}
	time.Sleep(500 * time.Millisecond)
	for i := 0; i < 3; i++ {
		code, what, took := play("Healthy Film")
		say("Healthy Film", code, what, took)
		if code == 200 {
			break
		}
		time.Sleep(5 * time.Second)
	}
	<-done
	<-done
}
