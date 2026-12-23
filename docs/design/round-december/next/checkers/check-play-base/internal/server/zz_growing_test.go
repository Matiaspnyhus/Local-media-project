package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// A TV recording that is still being made: Play is pressed several times
// while it grows. Its cuts are found by reading it through, which on a slow
// disk takes a long time (here: ffprobe sleeps 6 seconds before a read
// through). How many reads run, and how long does another film wait?
func TestZZPlayWhileAFileGrows(t *testing.T) {
	old := cutWait
	cutWait = 1500 * time.Millisecond
	defer func() { cutWait = old }()
	e := newConvertEnv(t)
	dir := t.TempDir()
	runs := filepath.Join(dir, "runs")
	os.MkdirAll(runs, 0o755)
	// A stand-in for ffprobe on a slow disk: a read through (packet=pts_time,flags
	// without -read_intervals) of the recording is noted and takes 6 s.
	slow := filepath.Join(dir, "ffprobe")
	os.WriteFile(slow, []byte(`#!/bin/sh
case "$*" in
*read_intervals*) ;;
*packet=pts_time,flags*) n=$(mktemp `+runs+`/run.XXXXXX); echo "$*" > $n; sleep 6 ;;
esac
exec `+probe.Find()+` "$@"
`), 0o755)
	rec := filepath.Join(e.media, "Evening Recording (2020).ts")
	other := filepath.Join(e.media, "Other Recording (2021).ts")
	for _, p := range []string{rec, other} {
		made(t, "make "+filepath.Base(p), "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration=40", "-f", "lavfi", "-i", "sine=frequency=440:duration=40", "-c:v", "libx264", "-preset", "ultrafast", "-g", "50", "-pix_fmt", "yuv420p", "-c:a", "ac3", p)
	}
	c := e.setup()
	e.s.InspectNow()
	e.s.ffprobe = slow
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	id := e.firstItem(c, "Evening Recording")
	grow := func() {
		f, err := os.OpenFile(rec, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(make([]byte, 188*50))
		f.Close()
	}
	play := func(id string) string {
		at := time.Now()
		w := e.do("POST", "/api/items/"+id+"/play", remote, c, nil)
		var p struct {
			HLS  string
			Plan struct{ Method string }
		}
		decode(t, w, &p)
		return fmt.Sprintf("%d %s after %v", w.Code, p.Plan.Method, time.Since(at).Round(100*time.Millisecond))
	}
	for i := 0; i < 4; i++ {
		grow()
		t.Logf("Play %d of the growing recording: %s", i+1, play(id))
	}
	t.Logf("Play of another recording: %s", play(e.firstItem(c, "Other Recording")))
	time.Sleep(1 * time.Second)
	n, _ := os.ReadDir(runs)
	which := map[string]int{}
	for _, f := range n {
		b, _ := os.ReadFile(filepath.Join(runs, f.Name()))
		for _, name := range []string{"Evening", "Other"} {
			if strings.Contains(string(b), name) {
				which[name]++
			}
		}
	}
	e.s.helpers.cutMu.Lock()
	t.Logf("reads through begun so far: %v; searches running or waiting: %d", which, len(e.s.helpers.cutRuns))
	e.s.helpers.cutMu.Unlock()
	end := time.Now()
	for {
		e.s.helpers.cutMu.Lock()
		left := len(e.s.helpers.cutRuns)
		e.s.helpers.cutMu.Unlock()
		if left == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	n, _ = os.ReadDir(runs)
	t.Logf("all searches ended %v later; reads through in all: %d", time.Since(end).Round(100*time.Millisecond), len(n))
}
