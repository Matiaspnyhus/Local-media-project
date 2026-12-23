package hwprobe

import (
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Stopped at any moment, with real films: does it come back, are its processes
// gone and its files, is the marker away and the report right?
func TestZZStoppedAnywhere(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	var worst time.Duration
	ends := map[string]int{}
	n := 0
	for began := time.Now(); time.Since(began) < 150*time.Second; {
		n++
		o := options(t, "", ffprobe)
		o.FFmpeg = standIn{How: "twin", Real: ffmpeg, Log: filepath.Join(t.TempDir(), "log")}.use(t)
		b := twinBench()
		ctx, cancel := context.WithCancelCause(context.Background())
		cause := []error{ErrFilmStarted, ErrStopped, ErrClosing, context.Canceled}[n%4]
		var at time.Time
		after := time.Duration(rand.Intn(45000)) * time.Millisecond
		timer := time.AfterFunc(after, func() { at = time.Now(); cancel(cause) })
		r, err := runTest(ctx, o, b)
		back := time.Now()
		timer.Stop()
		cancel(nil)
		if err != nil {
			t.Fatal(err)
		}
		if at.IsZero() {
			ends["done before"]++
			continue
		}
		if took := back.Sub(at); took > worst {
			worst = took
		}
		if p := inFolder(o.WorkDir); len(p) > 0 {
			t.Errorf("stopped after %v: still running: %v", after, p)
		}
		if f := filesIn(t, o.WorkDir); len(f) > 0 {
			t.Errorf("stopped after %v: left: %q", after, f)
		}
		disk, err := Latest(o.Dir)
		if err != nil || disk.State != r.State || disk.InFlight != nil || r.InFlight != nil {
			t.Errorf("stopped after %v: %v, on disk %+v", after, err, disk)
		}
		want := map[error]string{ErrFilmStarted: "film", ErrStopped: "owner", ErrClosing: "closing", context.Canceled: "closing"}[cause]
		if r.State != stateCancelled || r.Cause != want {
			t.Errorf("stopped after %v: %s %s, and it was %v", after, r.State, r.Cause, cause)
		}
		v := Judge(r)
		ends[r.State+", nvidia "+v.Vendors[nvidia].Word+", intel "+v.Vendors[intel].Word]++
	}
	t.Logf("%d times, the slowest return %v", n, worst)
	for w, k := range ends {
		t.Logf("  %3d %s", k, w)
	}
	_ = os.Remove
}
