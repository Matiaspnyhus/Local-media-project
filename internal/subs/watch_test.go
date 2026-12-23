package subs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// quick is the patience these tests have: a look every twentieth of a
// second, and a second without a sign of life is a program that hangs.
// Where it cannot be seen how much a program has read (macOS), it is given
// five seconds.
//
// But a machine that is slow, or has much else to do, can need a second for
// no more than getting a program started. So that is tried, here and now,
// and if it takes long, every second in this is a longer one. How long one
// is, is what look says.
func quick(t *testing.T) patience {
	t.Helper()
	probe := standInTools(t, "ok").FFprobe
	var start time.Duration
	for range 3 {
		began := time.Now()
		if err := exec.Command(probe, "-print_format", "json").Run(); err != nil {
			t.Fatal(err)
		}
		start = max(start, time.Since(began))
	}
	second := min(max(time.Second, 8*start), 10*time.Second)
	if second > time.Second {
		t.Logf("a program takes %v to start here: a second is %v long", start, second)
	}
	return patience{tick: second / 20, quiet: 20, blind: 100, look: second, stop: second / 2}
}

// gone fails the test unless a stand-in that hung has been there and is
// there no longer: the file it writes to for as long as it lives has
// stopped growing.
func gone(t *testing.T, alive string) {
	t.Helper()
	size := func() int64 {
		st, err := os.Stat(alive)
		if err != nil {
			t.Fatalf("the stand-in never hung: %v", err)
		}
		return st.Size()
	}
	before := size()
	time.Sleep(300 * time.Millisecond)
	if after := size(); before == 0 || after != before {
		t.Errorf("the stand-in is still there: its file went from %d to %d", before, after)
	}
}

// A network drive whose PC has gone to sleep does not say that reading has
// failed; it says nothing at all, and whatever reads a film from it waits
// for ever. Such an extraction ends by itself, says that the film could not
// be read, keeps nothing and leaves no program running.
func TestAReadingThatHangsEndsByItself(t *testing.T) {
	for name, c := range map[string]struct {
		how, words string
		reported   bool
		left       bool // it leaves a program behind
	}{
		"the converter": {how: "hang", words: "nothing has moved for", reported: true},
		"ffprobe":       {how: "hang-probe", words: "ffprobe could not say what is in it"},
		// What a program that cannot be ended is like: it was told to end,
		// and yet its output is not closed. It is not waited for.
		"a converter that will not end": {how: "hang-held:120000", words: "nothing has moved for", reported: true, left: true},
	} {
		t.Run(name, func(t *testing.T) {
			wait := quick(t)
			alive := filepath.Join(t.TempDir(), "alive")
			t.Setenv(standInAliveVar, alive)
			dir := filepath.Join(t.TempDir(), "subs")
			var percents []int
			e := &extraction{tools: standInTools(t, c.how), film: filepath.Join(t.TempDir(), "Household Videos", "any.mkv"), dir: dir, wait: wait,
				progress: func(p int) { percents = append(percents, p) }}
			began := time.Now()
			_, err := e.run(context.Background())
			took := time.Since(began)
			if c.left {
				letGo(t, alive)
				if runtime.GOOS == "windows" {
					// There a folder that a program still has hold of cannot be
					// taken away. It is what the next run begins with.
					if err := removeWork(filepath.Join(dir, workName)); err != nil {
						t.Error(err)
					}
				}
			}
			if !errors.Is(err, ErrNotReadThrough) || !strings.Contains(err.Error(), c.words) || strings.Contains(err.Error(), "Household") {
				t.Errorf("error: %v", err)
			}
			if took > 10*wait.look {
				t.Errorf("it took %v", took)
			}
			if (len(percents) > 0) != c.reported || c.reported && percents[len(percents)-1] != 10 {
				t.Errorf("reports: %v", percents)
			}
			nothingKept(t, dir)
			gone(t, alive)
		})
	}
	if usualPatience.tick*time.Duration(usualPatience.quiet) < time.Minute || usualPatience.tick*time.Duration(usualPatience.quiet) > 10*time.Minute {
		t.Error("the usual patience is not a few minutes")
	}
}

// A converter that says nothing for long is not one that hangs, as long as
// it can be seen to read on: a film can have an hour without a caption, and
// no track that its reading could be followed by. (On macOS that cannot be
// seen. It is waited for longer there.)
func TestAReadingThatSaysNothingIsNotTakenToHang(t *testing.T) {
	wait := quick(t)
	e := &extraction{tools: standInTools(t, fmt.Sprintf("busy:%d", 3*wait.look.Milliseconds())), film: "any.mkv", dir: filepath.Join(t.TempDir(), "subs"), wait: wait}
	if _, err := e.run(context.Background()); err != nil {
		t.Errorf("a converter that was busy for three times as long as one may hang: %v", err)
	}
	// Nor does it count as hanging that whoever is told how far it has got
	// takes a long time to listen.
	e = &extraction{tools: standInTools(t, "ok"), film: "any.mkv", dir: filepath.Join(t.TempDir(), "subs"), wait: wait, progress: func(p int) {
		if p == 10 {
			time.Sleep(wait.look * 12 / 5)
		}
	}}
	if _, err := e.run(context.Background()); err != nil {
		t.Errorf("a listener that was slow: %v", err)
	}
}

// ffmpeg can go round in circles in a file that is damaged in just the
// wrong way. Something moves all the time then, so there is an end to how
// long it may take in all: twice the film's length, and an hour at least.
func TestAReadingThatNeverComesToAnEndIsEnded(t *testing.T) {
	wait := quick(t)
	tl := standInTools(t, "round")
	cmd := exec.Command(tl.FFmpeg, "-map", "0:a:0", "pipe:1")
	cmd.Dir = t.TempDir()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var passed tally
	began := time.Now()
	err = wait.attend(context.Background(), cmd, 30, func(func(int)) { io.Copy(&passed, out) }, func(int) {}, func() int64 { return passed.n.Load() })
	if !errors.Is(err, ErrNotReadThrough) || !strings.Contains(err.Error(), "still being read after") || passed.n.Load() == 0 {
		t.Errorf("after %v and %d bytes: %v", time.Since(began), passed.n.Load(), err)
	}
	if took := time.Since(began); took < wait.look || took > 10*wait.look {
		t.Errorf("30 looks, one every %v, took %v", wait.tick, took)
	}

	for lengthMs, want := range map[int64]time.Duration{0: 6 * time.Hour, 60000: time.Hour, 30 * 60000: time.Hour, 31 * 60000: 62 * time.Minute, 180 * 60000: 6 * time.Hour, -5: 6 * time.Hour,
		// A film that says it is seven weeks long, and one that says more than
		// can be reckoned with.
		4295079395: 48 * time.Hour, 1e15: 48 * time.Hour} {
		if got := time.Duration(usualPatience.most(lengthMs)) * usualPatience.tick; got != want {
			t.Errorf("a film of %d minutes may take %v, want %v", lengthMs/60000, got, want)
		}
	}
}

// Looking at the film's file can hang just as reading it can. Whoever asks
// is answered in time all the same.
func TestLookingAtAFileThatDoesNotAnswer(t *testing.T) {
	never := make(chan struct{})
	defer close(never)
	hangs := func(context.Context) (int, error) { <-never; return 1, nil }
	began := time.Now()
	if v, err := inTime(context.Background(), 200*time.Millisecond, hangs); v != 0 || !errors.Is(err, context.DeadlineExceeded) || time.Since(began) > 5*time.Second {
		t.Errorf("something that never comes back: %d, %v after %v", v, err, time.Since(began))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v, err := inTime(ctx, 200*time.Millisecond, hangs); v != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("nobody waits any longer: %d, %v", v, err)
	}
	if v, err := inTime(context.Background(), 5*time.Second, func(context.Context) (int, error) { return 7, io.EOF }); v != 7 || err != io.EOF {
		t.Errorf("something that comes back: %d, %v", v, err)
	}
	// What it says itself is better than that it took too long.
	if v, err := inTime(context.Background(), time.Second, func(ctx context.Context) (int, error) { <-ctx.Done(); return 3, io.ErrNoProgress }); v != 3 || err != io.ErrNoProgress {
		t.Errorf("something that ends when it is told to: %d, %v", v, err)
	}
	// And in an extraction, where it is the drive that does not answer.
	e := &extraction{wait: patience{look: time.Nanosecond}}
	if _, err := e.lookAt(context.Background(), written(t, "empty.mkv", nil), true); err != nil && !errors.Is(err, ErrNotReadThrough) {
		t.Errorf("no time at all to look at a file: %v", err)
	}
}

// How much a program has read can be seen from outside on the two systems
// this is made for, and it grows as the program reads.
func TestSeeingThatAProgramReads(t *testing.T) {
	tl := standInTools(t, "busy:1000")
	cmd := exec.Command(tl.FFmpeg, "-map", "0:a:0", "pipe:1")
	cmd.Dir = t.TempDir()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	first, ok := bytesRead(cmd.Process)
	if !ok {
		if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
			t.Fatal("it is not seen how much a program has read")
		}
		t.Skip("this system does not say how much a program has read")
	}
	for began := time.Now(); time.Since(began) < 10*time.Second; time.Sleep(20 * time.Millisecond) {
		if now, ok := bytesRead(cmd.Process); ok && now > first {
			return
		}
	}
	t.Errorf("a program that reads all the time is not seen to: still %d bytes", first)
}
