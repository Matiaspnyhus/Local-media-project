package hwprobe

import (
	"context"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// A program that ends at once and leaves behind another that goes on writing
// into its output, a word a second.
func TestZZLeftBehindAndTalking(t *testing.T) {
	b := quickBench()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	back := make(chan outcome, 1)
	began := time.Now()
	go func() {
		back <- b.process(ctx, t.TempDir(), proc{exe: "/bin/sh", args: []string{"-c", "(for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25; do echo word; sleep 1; done) & exit 0"}, whole: 3 * time.Second})
	}()
	select {
	case e := <-back:
		t.Logf("came back after %v: %s", time.Since(began), e.how)
	case <-time.After(60 * time.Second):
		t.Error("still not back after a minute")
	}
}

// Reports of cancelled tests push out the one that was complete.
func TestZZCancelledPushOut(t *testing.T) {
	exe := standIn{How: "pretend"}.use(t)
	o, b := options(t, exe, exe), quickBench()
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("first test: %s, %d runs, nvidia %s", r.State, len(r.Runs), Judge(r).Vendors[nvidia].Word)
	for i := 1; i <= 4; i++ {
		ctx, cancel := context.WithCancelCause(context.Background())
		time.AfterFunc(300*time.Millisecond, func() { cancel(ErrFilmStarted) })
		r, err = runTest(ctx, o, b)
		cancel(nil)
		if err != nil {
			t.Logf("%d: %v", i, err)
			continue
		}
		last, _ := Latest(o.Dir)
		v := Judge(last)
		kept := ""
		for _, n := range reportNames {
			if x, err := read(o.Dir, n); err == nil {
				kept += " " + x.State + "(" + strconv.Itoa(len(x.Runs)) + " runs)"
			}
		}
		t.Logf("cancelled test %d: %s; the newest says nvidia %s, intel %s; kept:%s", i, r.State, v.Vendors[nvidia].Word, v.Vendors[intel].Word, kept)
	}
	_ = exec.ErrNotFound
}

// Windows' list of adapters cannot be read, and the driver is missing.
func TestZZNoListNoDriver(t *testing.T) {
	r := &Report{State: stateFinished, NotKnown: []string{"adapters"}, Runs: []*Entry{{ID: "nvidia-encode/open", Ended: endedFailed, Class: noDriver, Said: []string{"[AVHWDeviceContext] [error] Cannot load nvcuda.dll"}}}}
	v := Judge(r)
	t.Logf("nvidia: %s, listed %v; notes %v", v.Vendors[nvidia].Word, v.Vendors[nvidia].Listed, v.Notes)
	r.PC.Adapters = []Adapter{{Vendor: nvidia, Name: "NVIDIA GeForce RTX 3060 Laptop GPU"}}
	v = Judge(r)
	t.Logf("with a list: nvidia: %s, listed %v; notes %v", v.Vendors[nvidia].Word, v.Vendors[nvidia].Listed, v.Notes)
}
