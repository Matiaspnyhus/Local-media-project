package hwprobe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Every way a process can end, with a real process for each. The limits are
// short here. What is asked is always the same: that the right word comes out,
// and that it comes out in time.
func TestEveryEnding(t *testing.T) {
	exe := standIn{How: "pretend", Rules: []answer{
		{Has: []string{"fine"}, Out: "one\ntwo\n", Said: "said"},
		{Has: []string{"broken"}, Exit: 8, Said: "[error] it broke"},
		{Has: []string{"silent"}, Hang: true, Said: "[verbose] about to"},
		{Has: []string{"dawdling"}, Hang: true, Out: "one\n"},
		{Has: []string{"flooding"}, Flood: maxOutput + 1<<20, Hang: true},
		{Has: []string{"talkative"}, Chat: 40000, Said: "[error] the last word", Exit: 1},
	}}.use(t)
	b := usual()
	dir := t.TempDir()
	run := func(ctx context.Context, p proc) outcome {
		t.Helper()
		p.exe = exe
		if p.whole == 0 {
			p.whole = 30 * time.Second
		}
		began := time.Now()
		e := b.process(ctx, dir, p)
		if took := time.Since(began); took > p.whole+b.stopLimit+drainLimit+5*time.Second {
			t.Errorf("%v came back only after %v", p.args, took)
		}
		return e
	}
	still := context.Background()

	var got []byte
	e := run(still, proc{args: []string{"fine"}, early: 20 * time.Second, out: func(_ time.Duration, b []byte) bool { got = append(got, b...); return false }})
	if e.how != endedOK || e.exit == nil || *e.exit != 0 || string(got) != "one\ntwo\n" || e.bytes != 8 || e.first < 0 || e.took < e.first {
		t.Errorf("a run that is fine: %+v, %q", e, got)
	}
	if said := e.said.lines(); len(said) != 1 || string(said[0]) != "said" {
		t.Errorf("it said %q", said)
	}

	e = run(still, proc{args: []string{"broken"}})
	if e.how != endedFailed || e.exit == nil || *e.exit != 8 || e.first >= 0 {
		t.Errorf("a run that breaks: %+v", e)
	}

	// Limits. The run has said something, which has to be there afterwards.
	e = run(still, proc{args: []string{"silent"}, early: 300 * time.Millisecond})
	if e.how != noOutput || e.exit != nil || len(e.said.lines()) != 1 {
		t.Errorf("a run without any output: %+v, %q", e, e.said.lines())
	}
	e = run(still, proc{args: []string{"dawdling"}, early: 20 * time.Second, whole: 700 * time.Millisecond})
	if e.how != timeLimit || e.exit != nil || e.first < 0 {
		t.Errorf("a run that begins and never ends: %+v", e)
	}
	e = run(still, proc{args: []string{"flooding"}, whole: 60 * time.Second})
	if e.how != tooMuch || e.bytes <= maxOutput {
		t.Errorf("a run that floods: %+v", e)
	}

	// Enough was seen: that is a good end.
	seen := 0
	e = run(still, proc{args: []string{"dawdling"}, out: func(time.Duration, []byte) bool { seen++; return true }})
	if e.how != endedOK || e.exit != nil || seen != 1 {
		t.Errorf("a run that had shown enough: %+v, seen %d", e, seen)
	}

	// Stopped from outside, before it began and in the middle.
	ctx, cancel := context.WithCancel(still)
	time.AfterFunc(300*time.Millisecond, cancel)
	if e = run(ctx, proc{args: []string{"silent"}}); e.how != wasCancelled {
		t.Errorf("a run that is stopped: %+v", e)
	}
	if e = run(ctx, proc{args: []string{"fine"}}); e.how != wasCancelled || e.first >= 0 {
		t.Errorf("a run that is not to begin: %+v", e)
	}

	// Very talkative: the first and the last words are kept, and whole lines only.
	e = run(still, proc{args: []string{"talkative"}})
	said := e.said.lines()
	if n := len(bytes.Join(said, nil)); n < keepBytes || n > 3*keepBytes+100 || e.how != endedFailed {
		t.Errorf("%d bytes were kept of a megabyte, %s", n, e.how)
	}
	if string(said[len(said)-1]) != "[error] the last word" {
		t.Errorf("the last line is %q", said[len(said)-1])
	}
	for _, line := range said[:len(said)-1] {
		if string(line) != "[verbose] and another thing" {
			t.Fatalf("half a line was kept: %q", line)
		}
	}

	e = b.process(still, dir, proc{exe: exe + "-that-is-not-there", whole: time.Second})
	if e.how != notStarted || len(e.said.lines()) == 0 {
		t.Errorf("a program that is not there: %+v", e)
	}
}

// A driver that hangs can hold on to a process that was killed. Nothing here can
// make such a process, so the killing is what fails: the process stays.
func TestOneThatCannotBeKilled(t *testing.T) {
	exe := standIn{How: "pretend", Rules: []answer{{Has: []string{"stubborn"}, Hang: true, Out: "one\n"}}}.use(t)
	b := usual()
	var left atomic.Pointer[os.Process]
	b.kill = func(p *os.Process) error { left.Store(p); return errors.New("access is denied") }
	b.stopLimit = 300 * time.Millisecond
	began := time.Now()
	e := b.process(context.Background(), t.TempDir(), proc{exe: exe, args: []string{"stubborn"}, whole: 500 * time.Millisecond})
	if took := time.Since(began); e.how != wasStuck || took > 10*time.Second {
		t.Errorf("%+v after %v", e, took)
	}
	left.Load().Kill() // it is a real one, and ours
}

// Something else can have hold of a process's output when it has ended, and then
// the output has no end. What has come by then has to do, also when the other
// one goes on writing.
func TestOutputHeldByAnother(t *testing.T) {
	for _, talks := range []bool{false, true} {
		here := filepath.Join(t.TempDir(), "here")
		exe := standIn{How: "pretend", Rules: []answer{{Has: []string{"parent"}, Out: "one\n", Said: "[error] the last word", Touch: here, Leaves: true, Talks: talks}}}.use(t)
		b, dir := usual(), t.TempDir()
		back := make(chan outcome, 1)
		go func() {
			back <- b.process(context.Background(), dir, proc{exe: exe, args: []string{"parent"}, whole: 30 * time.Second})
		}()
		var e outcome
		select {
		case e = <-back:
			os.Remove(here) // with that the other one ends as well
		case <-time.After(20 * time.Second):
			os.Remove(here)
			t.Fatalf("the other one talks: %v. Its output was still waited for after 20 seconds", talks)
		}
		if e.how != endedOK || e.exit == nil || *e.exit != 0 || e.bytes < 4 || !talks && e.bytes != 4 || len(e.said.lines()) != 1 {
			t.Errorf("%+v, %q", e, e.said.lines())
		}
		if e.took < drainLimit {
			t.Errorf("it took %v, and the output was held longer than that", e.took)
		}
	}
}

// A virus scanner can hold a program for most of a minute before the system may
// start it. Here nothing can be made to do that everywhere, so the starting is
// what waits.
func TestAStartThatIsHeld(t *testing.T) {
	here := filepath.Join(t.TempDir(), "here")
	exe := standIn{How: "pretend", Rules: []answer{{Has: []string{"late"}, Hang: true, Touch: here}}}.use(t)
	b := usual()
	b.startLimit = 500 * time.Millisecond
	release, ended := make(chan struct{}), make(chan error, 2)
	b.start = func(cmd *exec.Cmd) error { <-release; return cmd.Start() }
	b.kill = func(p *os.Process) error { err := p.Kill(); ended <- err; return err }
	dir := t.TempDir()
	run := func(ctx context.Context) outcome {
		t.Helper()
		back := make(chan outcome, 1)
		go func() { back <- b.process(ctx, dir, proc{exe: exe, args: []string{"late"}, whole: time.Minute}) }()
		select {
		case e := <-back:
			return e
		case <-time.After(15 * time.Second):
			close(release)
			t.Fatal("it is still waiting for the start")
		}
		return outcome{}
	}
	if e := run(context.Background()); e.how != notStarted || !e.late || len(e.said.lines()) != 1 {
		t.Errorf("a start that takes too long: %+v, %q", e, e.said.lines())
	}
	b.startLimit = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	if e := run(ctx); e.how != wasCancelled || e.late {
		t.Errorf("a test that is stopped while something is being started: %+v", e)
	}
	// Both start after all, and nobody waits for them any more.
	close(release)
	for range 2 {
		select {
		case err := <-ended:
			if err != nil {
				t.Error("one that started too late could not be ended:", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("one that started too late was left running")
		}
	}
}

func TestSleepIsNoticed(t *testing.T) {
	var ahead atomic.Int64
	w := newWatcher(func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) })
	defer w.stop()
	began := time.Now()
	before := w.look()
	if w.look() != before {
		t.Error("a jump of the clock was seen where there was none")
	}
	ahead.Store(int64(9 * time.Second)) // a PC that is very busy
	if w.look() != before {
		t.Error("nine seconds were taken for a sleep")
	}
	ahead.Store(int64(9*time.Second + 3*time.Hour))
	if w.look() != before+1 {
		t.Error("three hours were not noticed")
	}
	if awake := w.awake(began); awake < 8*time.Second || awake > 30*time.Second {
		t.Errorf("awake for %v, and it should be about nine seconds", awake)
	}
	ahead.Store(int64(9 * time.Second)) // and back again, as when somebody sets the clock
	if n := w.look(); n != before+1 {
		t.Errorf("%d jumps; a clock that is set back is no sleep", n-before)
	}
	if awake := w.awake(began); awake < 8*time.Second || awake > 30*time.Second {
		t.Errorf("awake for %v after the clock was set back", awake)
	}
}

// Two of ffmpeg's own variables would change what it writes.
func TestEnvironment(t *testing.T) {
	t.Setenv("FFREPORT", "file=somewhere.log")
	t.Setenv("AV_LOG_FORCE_COLOR", "1")
	t.Setenv("LM_SOMETHING", "kept")
	env := environment()
	if slices.ContainsFunc(env, func(v string) bool { return strings.HasPrefix(v, "FFREPORT") || strings.HasPrefix(v, "AV_LOG") }) {
		t.Error("a variable was handed on that spoils the output")
	}
	if !slices.Contains(env, "LM_SOMETHING=kept") {
		t.Error("the rest of the environment is gone")
	}
}

func TestKeeper(t *testing.T) {
	var k keeper
	var all []string
	for i := range 60000 {
		line := fmt.Sprintf("line %d", i)
		all = append(all, line)
		k.add([]byte(line + "\r\n"))
	}
	got := k.lines()
	if string(got[0]) != all[0] || string(got[len(got)-1]) != all[len(all)-1] {
		t.Errorf("from %q to %q", got[0], got[len(got)-1])
	}
	if len(got) >= len(all) {
		t.Error("nothing was left out of far too much")
	}
	for _, line := range got {
		if !slices.Contains(all[:1], string(line)) && !strings.HasPrefix(string(line), "line ") {
			t.Fatalf("half a line: %q", line)
		}
	}
	small := keeper{}
	small.add([]byte("one\ntw"))
	small.add([]byte("o\nthree"))
	if s := fmt.Sprintf("%s", small.lines()); s != "[one two three]" {
		t.Errorf("a few words in pieces: %s", s)
	}
}
