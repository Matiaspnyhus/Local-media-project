package hls

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A converter that sends nothing any more, and one that does not end when it
// is told to.

// looked waits until every converter that is running has been looked after
// from beginning to end since looked was called. One that is still starting is
// waited for first: it is at work then, as anybody can see from outside, and
// a test's clock must not run ahead of that.
func looked(t *testing.T, m *Manager) {
	t.Helper()
	eventually(func() bool {
		var running []int
		m.mu.Lock()
		for r := range m.live {
			if r.going() {
				running = append(running, r.cmd.Process.Pid)
			}
		}
		m.mu.Unlock()
		for _, pid := range running {
			if start, ok := up.Load(pid); !ok || !start.(*beginning).isOver(pid) {
				return false
			}
		}
		return true
	})
	was := map[*run]int{}
	m.mu.Lock()
	for r := range m.live {
		was[r] = r.looks
	}
	m.mu.Unlock()
	if !eventually(func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		for r, n := range was {
			if r.going() && r.looks < n+2 {
				return false
			}
		}
		return true
	}) {
		t.Fatal("a converter is not being looked after")
	}
}

// pass lets time go by: a few seconds at a time, because a program that
// finds more gone than that since it last looked takes the PC to have slept.
func pass(t *testing.T, m *Manager, clock *handClock, d time.Duration) {
	t.Helper()
	for looked(t, m); d > 0; looked(t, m) {
		step := min(d, 4*time.Second)
		clock.goOn(step)
		d -= step
	}
}

// shortGrace is for tests that wait for a converter to be given up on: as
// long as is given to one for real, but a fifth of it.
var shortGrace = grace{parting: usualGrace.parting / 5, farewell: usualGrace.farewell / 5, all: usualGrace.all / 5}

// answer is what became of a request.
type answer struct {
	b   []byte
	err error
}

// asking makes a request that its player gives up when giveUp is called,
// and returns once the manager knows of it.
func asking(t *testing.T, m *Manager, token string, n int) (got <-chan answer, giveUp func()) {
	t.Helper()
	ctx, giveUp := context.WithCancel(patient(t))
	done := make(chan answer, 1)
	go func() {
		b, err := m.wait(ctx, token, n)
		done <- answer{b, err}
	}()
	if !eventually(func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		for a := range m.sessions[token].asks {
			if a.n == n && a.live() {
				return true
			}
		}
		return len(done) > 0
	}) {
		t.Fatal("the request did not arrive")
	}
	return done, giveUp
}

// told waits for the answer to a request, and fails the test if there is
// none for as long as any test would wait. what says who asked.
func told(t *testing.T, got <-chan answer, what string) answer {
	t.Helper()
	select {
	case a := <-got:
		return a
	case <-time.After(90 * time.Second):
		t.Fatalf("%s: no answer", what)
		return answer{}
	}
}

// waiting fails the test if a request has been answered already, or if the
// converter it waits for is about to be ended or has been: nothing was to
// happen yet. starts is how often one has been started so far.
func waiting(t *testing.T, m *Manager, token string, starts int, got <-chan answer, when string) {
	t.Helper()
	select {
	case a := <-got:
		t.Fatalf("%s: answered already (%d bytes, %v)", when, len(a.b), a.err)
	default:
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[token]; s.starts != starts || s.run == nil || !s.run.going() {
		t.Fatalf("%s: the converter was ended (%d starts, want %d)", when, s.starts, starts)
	}
}

// The converter falls silent in the middle of a film. It is ended and
// started once more at the chunk the viewer waits for. The viewer's browser
// gives up after ten seconds each time and asks again: how long the
// converter has been silent counts, not how long one request has waited.
func TestAConverterThatFallsSilentIsStartedOnceMore(t *testing.T) {
	film := standInSpec(t)
	for _, spec := range []Spec{untouched(film), film} {
		var started takes
		m, logged := stage(t, func(a *actor) {
			all := chunksFrom(spec, a.from(spec))
			if started.next("") == 1 {
				all = all[:3] // the header and two chunks
				if spec.Convert == nil {
					all = all[:4] // the second is whole when the third begins
				}
			}
			a.send(all...)
		})
		clock := byHand(m)
		token := m.Open(spec)
		bg := patient(t)
		for n := 0; n < 2; n++ {
			if _, err := m.Segment(bg, token, n); err != nil {
				t.Fatal(err)
			}
		}
		got, giveUp := asking(t, m, token, 2)
		pass(t, m, clock, 10*time.Second)
		waiting(t, m, token, 1, got, "after ten seconds")
		giveUp()
		<-got
		looked(t, m)
		got, _ = asking(t, m, token, 2)
		pass(t, m, clock, 19*time.Second)
		waiting(t, m, token, 1, got, "after 29 seconds of silence")
		pass(t, m, clock, 2*time.Second)
		if a := <-got; a.err != nil {
			t.Errorf("the chunk the converter was silent about: %v", a.err)
		}
		if _, err := m.Segment(bg, token, 3); err != nil {
			t.Errorf("the chunk after it: %v", err)
		}
		if n := startsOf(m, token); n != 2 {
			t.Errorf("the converter was started %d times, want twice", n)
		}
		m.mu.Lock()
		at := m.sessions[token].run.first
		m.mu.Unlock()
		if at != 2 {
			t.Errorf("the converter was started again at chunk %d, want 2, which the viewer waited for", at)
		}
		if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "film.mkv did nothing at all for 30s") {
			t.Errorf("the log should have one line about it:\n%s", text)
		}
	}
}

// Nothing comes however often the converter is started: the disk the film
// is on has gone to sleep, or has gone. Everybody who waits is told what is
// wrong and what to do about it, and nothing is left running. A player asks
// again by itself after that, for half a minute; it gets the same answer at
// once. Later, or somewhere else in the film, it is tried again.
func TestAViewerIsToldWhenNothingCame(t *testing.T) {
	spec := standInSpec(t)
	spec.Path = filepath.Join(t.TempDir(), "Household Videos", "Test Film (2020).mkv")
	m, logged := stage(t, func(a *actor) {})
	clock := byHand(m)
	token := m.Open(spec)
	tried := func(times int, what string) {
		t.Helper()
		if n := startsOf(m, token); n != times {
			t.Fatalf("%s: the converter was started %d times, want %d", what, n, times)
		}
	}
	silent := func(times int) { // until it has been started so many times
		t.Helper()
		pass(t, m, clock, 30*time.Second)
		if !eventually(func() bool { return startsOf(m, token) == times }) {
			t.Fatalf("after 30 seconds of silence the converter was not started again: %d times", startsOf(m, token))
		}
	}
	isTold := func(a answer, who string) {
		t.Helper()
		var told *Trouble
		if !errors.As(a.err, &told) || !strings.Contains(told.Say, "Nothing is coming from the disk") || !strings.Contains(told.Say, `"Test Film (2020)"`) || strings.Contains(told.Say+told.Error(), "Household") {
			t.Errorf("%s: %v (%+v)", who, a.err, told)
		}
	}
	chunk, _ := asking(t, m, token, 5)
	header, _ := asking(t, m, token, -1)
	next, _ := asking(t, m, token, 6)
	silent(2)
	pass(t, m, clock, 14*time.Second)
	for _, got := range []<-chan answer{header, chunk, next} {
		waiting(t, m, token, 2, got, "after 44 seconds, 14 of them for the second converter")
	}
	pass(t, m, clock, 2*time.Second)
	isTold(told(t, header, "the header"), "who waited for the header")
	isTold(told(t, chunk, "a chunk"), "who waited for a chunk")
	isTold(told(t, next, "the chunk after it"), "who waited for the chunk after it")
	if !eventually(func() bool { return m.Running() == 0 }) {
		t.Error("something is still running")
	}
	again := func() {
		for _, later := range []time.Duration{0, 1, 2, 4, 8, 8, 8} { // as hls.js asks again after an error
			pass(t, m, clock, later*time.Second)
			ctx, giveUp := context.WithTimeout(context.Background(), 20*time.Second) // it is told at once
			_, err := m.Segment(ctx, token, 5)
			giveUp()
			isTold(answer{nil, err}, "who asked again")
		}
	}
	again()
	tried(2, "after half a minute of asking again")
	if text := logged(); strings.Count(text, "\n") != 2 || strings.Count(text, ", started once more, did nothing at all") != 1 || strings.Contains(text, "Household") {
		t.Errorf("the log should have one line for each of the two converters, naming no folder:\n%s", text)
	}
	got, giveUp := asking(t, m, token, 1)
	if !eventually(func() bool { return startsOf(m, token) == 3 }) {
		t.Fatal("somewhere else in the film it is not tried")
	}
	giveUp()
	<-got
	got, giveUp = asking(t, m, token, 5)
	eventually(func() bool { return startsOf(m, token) == 4 })
	tried(4, "back where nothing came, after having been elsewhere")
	silent(5)
	pass(t, m, clock, 16*time.Second)
	isTold(told(t, got, "one more try"), "who tried there once more")
	giveUp()
	again()
	tried(5, "after another half a minute of asking again")
	pass(t, m, clock, 9*time.Second)
	_, giveUp = asking(t, m, token, 5)
	if !eventually(func() bool { return startsOf(m, token) == 6 }) {
		t.Errorf("after 40 seconds it is not tried again: %d starts", startsOf(m, token))
	}
	giveUp()
}

// The one more try is given half the time, because a disk that was only
// asleep is awake by then. Once it has made something it is like any other:
// that disk may fall asleep again.
func TestASecondTryThatGoesWellIsLikeAnyOther(t *testing.T) {
	spec := standInSpec(t)
	var started takes
	m, _ := stage(t, func(a *actor) {
		switch started.next("") {
		case 1: // nothing
		case 2:
			a.send(chunksFrom(spec, 0)[:3]...) // the header and two chunks
		default:
			a.send(chunksFrom(spec, a.from(spec))...)
		}
	})
	clock := byHand(m)
	token := m.Open(spec)
	got, _ := asking(t, m, token, 0)
	pass(t, m, clock, 31*time.Second)
	if a := told(t, got, "the first chunk"); a.err != nil {
		t.Fatal(a.err)
	}
	if _, err := m.Segment(patient(t), token, 1); err != nil {
		t.Fatal(err)
	}
	got, _ = asking(t, m, token, 2)
	pass(t, m, clock, 28*time.Second)
	waiting(t, m, token, 2, got, "28 seconds after the second one fell silent")
	pass(t, m, clock, 3*time.Second)
	if a := told(t, got, "the chunk it was silent about"); a.err != nil || startsOf(m, token) != 3 {
		t.Errorf("the chunk it was silent about: %v, with %d starts, want 3", a.err, startsOf(m, token))
	}
}

// It is not the converter that keeps the viewer waiting, but the PC's own
// disk, which does not take what came. They are told to look after that one,
// and not after the disk the film is on.
func TestAViewerIsToldWhichDiskItIs(t *testing.T) {
	spec := standInSpec(t)
	m, logged := stage(t, func(a *actor) { a.send(chunksFrom(spec, a.from(spec))...) })
	m.grace = shortGrace
	clock := byHand(m)
	stuck, answers := make(chan struct{}, 9), make(chan struct{})
	defer close(answers)
	m.inChunk = func(r *run, n int) {
		if n == 2 {
			stuck <- struct{}{}
			<-answers
		}
	}
	token := m.Open(spec)
	got, _ := asking(t, m, token, 2)
	<-stuck
	pass(t, m, clock, 28*time.Second)
	waiting(t, m, token, 1, got, "after 28 seconds")
	pass(t, m, clock, 4*time.Second)
	var why *Trouble
	if a := told(t, got, "the chunk that is not taken"); !errors.As(a.err, &why) || !strings.Contains(why.Say, "its own disk") || !strings.Contains(why.Say, `"film"`) {
		t.Errorf("who waited is told %v (%+v)", a.err, why)
	}
	if n := startsOf(m, token); n != 1 {
		t.Errorf("the converter was started %d times, want once", n)
	}
	if text := logged(); strings.Count(text, "did not answer for 30s") != 1 {
		t.Errorf("logged: %q", text)
	}
}

// Not even the system can end a converter that waits for a disk that does
// not answer. The log says that it is left behind. (Here it is given no time
// at all to go.)
func TestTheLogSaysThatAConverterCannotBeEnded(t *testing.T) {
	spec := standInSpec(t)
	m, logged := stage(t, func(a *actor) {
		a.send(standInHeader(), standInFragment(0))
		a.do(toShut)
	})
	m.grace = grace{parting: 1, farewell: 1, all: usualGrace.all}
	left := func() bool { return strings.Contains(logged(), "is still there") }
	for i := 0; i < 20 && !left(); i++ {
		token := m.Open(spec)
		m.Segment(patient(t), token, 1)
		m.Stop(token)
	}
	if !left() {
		t.Errorf("the log does not say that a converter could not be ended: %q", logged())
	}
}

// The same trouble again and again is one line in the log, though ffmpeg
// names its parts by where they are in memory, which differs each time, and
// though it was another chunk.
func TestTheSameTroubleIsLoggedOnce(t *testing.T) {
	spec := Spec{Path: "film.mkv"}
	for where, said := range map[string][]string{
		"on Linux and the Mac": {"[h264 @ 0x55d0a1b2c3d4] no frame!", "[h264 @ 0x7f12a1b2c3d4] no frame!"},
		"on Windows":           {"[h264 @ 000001f2a3b4c5d6] no frame!", "[h264 @ 0000020b7c41e3c0] no frame!"},
	} {
		s := &session{}
		for _, text := range append(said, said...) {
			s.news(spec.trouble(nil, "exit status 1", text))
		}
		if len(s.notes) != 1 {
			t.Errorf("%s: %q", where, s.notes)
		}
		s.news(spec.trouble(nil, "exit status 1", "[h264 @ 0x55d0a1b2c3d4] something else"))
		if len(s.notes) != 2 {
			t.Errorf("%s, and something else: %q", where, s.notes)
		}
	}
	s := &session{}
	for _, chunk := range []string{"chunk 7", "chunk 12"} {
		s.news(spec.trouble(unwritten(chunk, errors.New("no space left on device")), "", ""))
	}
	if len(s.notes) != 1 {
		t.Errorf("two chunks for which there is no room: %q", s.notes)
	}
}

// What is not silence: a converter that says how far it is, or keeps the
// processor busy; one that is held back here; and a PC that slept.
func TestWhatIsNotTakenForSilence(t *testing.T) {
	spec := standInSpec(t)
	begin := func(t *testing.T) (m *Manager, a *actor, clock *handClock, token string, logged func() string) {
		came := make(chan *actor, 9)
		m, logged = stage(t, func(a *actor) {
			a.send(chunksFrom(spec, a.from(spec))[:2]...)
			came <- a
		})
		clock = byHand(m)
		token = m.Open(spec)
		if _, err := m.Segment(patient(t), token, 0); err != nil {
			t.Fatal(err)
		}
		return m, <-came, clock, token, logged
	}
	comes := func(t *testing.T, m *Manager, a *actor, token string, got <-chan answer) {
		t.Helper()
		waiting(t, m, token, 1, got, "before it was sent")
		a.send(standInFragment(3003))
		if a := <-got; a.err != nil {
			t.Errorf("when it comes at last: %v", a.err)
		}
		if n := startsOf(m, token); n != 1 {
			t.Errorf("the converter was started %d times, want once", n)
		}
	}
	t.Run("it says how far it is", func(t *testing.T) {
		m, a, clock, token, logged := begin(t)
		got, giveUp := asking(t, m, token, 1)
		for _, made := range []string{"3.003", "3.045", "3.086"} { // a frame every 28 seconds
			pass(t, m, clock, 14*time.Second)
			giveUp()
			got, giveUp = asking(t, m, token, 1)
			pass(t, m, clock, 14*time.Second)
			a.say("made:" + made + "\n")
		}
		comes(t, m, a, token, got)
		if text := logged(); text != "" {
			t.Errorf("logged: %s", text)
		}
	})
	t.Run("it is at work", func(t *testing.T) {
		m, a, clock, token, logged := begin(t)
		got, _ := asking(t, m, token, 1)
		a.do(toWork)
		// It has to be seen at work after each step, however little of the
		// processor this machine has to spare for it.
		seen := func() bool {
			before, _ := used(a.Pid)
			return eventually(func() bool {
				now, err := used(a.Pid)
				return err == nil && now.processor >= before.processor+200*time.Millisecond
			})
		}
		for i := 0; i < 3; i++ {
			if !seen() {
				t.Fatal("the stand-in does not get to work")
			}
			pass(t, m, clock, 14*time.Second)
		}
		waiting(t, m, token, 1, got, "after 42 seconds of work")
		// Three quarters of a minute's work with nothing to show for it is
		// enough, though. It is not tried once more: the player gives up after
		// fifty seconds, and its viewer is to be told why.
		seen()
		clock.goOn(4 * time.Second)
		for _, who := range []string{"who waited", "who asked again"} {
			var why *Trouble
			if a := told(t, got, who); !errors.As(a.err, &why) || !strings.Contains(why.Say, "nothing has come of it") {
				t.Errorf("%s for a converter that is at work for ever: %v", who, a.err)
			}
			got, _ = asking(t, m, token, 1)
		}
		if n := startsOf(m, token); n != 1 {
			t.Errorf("the converter was started %d times, want once", n)
		}
		if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "was at work for 45s") {
			t.Errorf("logged: %q", text)
		}
	})
	t.Run("the PC slept", func(t *testing.T) {
		m, a, clock, token, _ := begin(t)
		got, _ := asking(t, m, token, 1)
		pass(t, m, clock, 25*time.Second)
		clock.goOn(500 * time.Second) // it went to sleep in the middle of this, and woke up
		looked(t, m)
		pass(t, m, clock, 25*time.Second)
		comes(t, m, a, token, got)
	})
	t.Run("it was held back", func(t *testing.T) {
		m, a, clock, token, _ := begin(t)
		m.mu.Lock()
		m.ConvertAhead = 3
		m.mu.Unlock()
		a.send(chunks(spec)[2:4]...)
		running(t, m, token, "chunk 2 is held back", func(s *session, r *run) bool { return r.held && r.next == 2 })
		pass(t, m, clock, 60*time.Second)
		if _, err := m.Segment(patient(t), token, 2); err != nil {
			t.Errorf("the chunk that was held back: %v", err)
		}
		got, _ := asking(t, m, token, 3)
		pass(t, m, clock, 25*time.Second)
		waiting(t, m, token, 1, got, "25 seconds after it was let go on")
		a.send(standInFragment(9009))
		if a := <-got; a.err != nil {
			t.Error(a.err)
		}
		if n := startsOf(m, token); n != 1 {
			t.Errorf("the converter was started %d times, want once", n)
		}
	})
	t.Run("nobody waits", func(t *testing.T) {
		m, a, clock, token, _ := begin(t)
		pass(t, m, clock, 60*time.Second)
		if n := m.Running(); n != 1 {
			t.Error("a converter nobody waits for was ended for being silent")
		}
		a.send(standInFragment(3003))
		if _, err := m.Segment(patient(t), token, 1); err != nil {
			t.Error(err)
		}
	})
}

// Ending a converter takes no longer than a few seconds, whatever it does
// meanwhile, for the viewer who closes the film or signs out and for the
// program when it is closed. And nothing is left behind.
func TestEndingAConverterTakesSecondsWhateverItDoes(t *testing.T) {
	const seconds = 10 * time.Second // on a machine that has other things to do
	ways := map[string]func(a *actor){
		"it just sits there":                                  func(a *actor) {},
		"it is busy":                                          func(a *actor) { a.do(toWork) },
		"it has closed its outputs and stays":                 func(a *actor) { a.do(toShut) },
		"it sends and sends, and nobody takes it":             func(a *actor) { a.tell(toSend, make([]byte, 1<<20)) },
		"something it started holds its outputs":              func(a *actor) { a.do(toBreed) },
		"something it started holds them, and it is gone":     func(a *actor) { a.do(toBreed); a.tell(toQuit, []byte{1}) },
		"it is gone, and what it sent has not been taken yet": func(a *actor) { a.send(standInFragment(6006)); a.tell(toQuit, []byte{1}) },
	}
	for how, shut := range map[string]func(m *Manager, tokens []string){
		"the films are closed one after the other": func(m *Manager, tokens []string) {
			for _, token := range tokens {
				m.Stop(token)
			}
		},
		"the viewer signs out":  func(m *Manager, tokens []string) { m.Drop("ann") },
		"the program is closed": func(m *Manager, tokens []string) { m.Close() },
	} {
		t.Run(how, func(t *testing.T) {
			spec := standInSpec(t)
			ready := make(chan *actor, len(ways))
			m, _ := stage(t, func(a *actor) {
				a.send(standInHeader(), standInFragment(0), standInFragment(3003))
				ways[a.after("-i")](a)
				ready <- a
			})
			m.ConvertAhead = 3
			m.grace = shortGrace
			var actors []*actor
			var tokens []string
			for what := range ways {
				spec.Path, spec.Owner = what, "ann"
				if len(tokens) >= maxPerOwner && how != "the viewer signs out" {
					spec.Owner = "ben" // one of Ann's would be closed for it
				} else if len(tokens) == maxPerOwner {
					break
				}
				tokens = append(tokens, m.Open(spec))
				if _, err := m.Segment(patient(t), tokens[len(tokens)-1], 0); err != nil {
					t.Fatal(err)
				}
				actors = append(actors, <-ready)
			}
			began := time.Now()
			shut(m, tokens)
			took := time.Since(began)
			t.Logf("%d converters are gone after %v", len(tokens), took.Round(time.Millisecond))
			if took > seconds {
				t.Errorf("it took %v", took)
			}
			for _, a := range actors {
				select {
				case <-a.gone:
				case <-time.After(seconds):
					t.Errorf("still there: %s", a.after("-i"))
				}
			}
			if left, _ := filepath.Glob(filepath.Join(m.root, "*")); len(left) != 0 {
				t.Errorf("folders left: %v", left)
			}
			nothingLeft(t, m, math.MaxInt)
			// (What the stand-ins started is still there, and so is what the
			// test has to do with it.)
			if !settled(func() bool { return managers() == "" }) {
				t.Errorf("the manager is closed, and this still goes on:\n%s", managers())
			}
		})
	}
}

// managers returns what this program is still doing for any manager: the
// stacks of its goroutines that have to do with one.
func managers() string {
	b := make([]byte, 1<<20)
	b = b[:runtime.Stack(b, true)]
	var found []string
	for _, one := range strings.Split(string(b), "\n\n") {
		if strings.Contains(one, "hls.(*") || strings.Contains(one, "hls.start.") || strings.Contains(one, "os/exec.(*Cmd)") {
			if !strings.Contains(one, "hls.(*actor)") {
				found = append(found, one)
			}
		}
	}
	return strings.Join(found, "\n\n")
}

// One that has sent the whole film, and closed its output, but does not go
// away: the last chunk of the film is not kept from the viewer for it.
func TestAConverterThatDoesNotLeaveAfterItsWork(t *testing.T) {
	spec := standInSpec(t)
	m, logged := stage(t, func(a *actor) {
		a.send(chunks(spec)...)
		a.send(box("mfra", make([]byte, 16))) // how ffmpeg ends every output
		a.do(toShut)
	})
	m.grace = shortGrace
	token := m.Open(spec)
	last := len(spec.Grid.Cuts) - 1
	if _, err := m.Segment(patient(t), token, last-1); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	b, err := m.Segment(patient(t), token, last)
	if err != nil {
		t.Fatalf("the last chunk: %v", err)
	}
	if wrong := wholeChunk(spec, standInHeader(), b, last); wrong != "" {
		t.Errorf("the last chunk: %s", wrong)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("the last chunk came after %v", took)
	}
	if !eventually(func() bool { return m.Running() == 0 }) {
		t.Error("the converter is still there")
	}
	if n := startsOf(m, token); n != 1 || logged() != "" {
		t.Errorf("the converter was started %d times, want once; logged: %q", n, logged())
	}
}

// Whoever cuts the converter's output into chunks may be held up as well,
// by a disk that takes what is written to it and does not answer. Neither
// a viewer who jumps nor the program when it is closed waits for that for
// longer than a few seconds; and when the disk does answer, nothing stays
// behind.
func TestNobodyWaitsForADiskThatDoesNotAnswer(t *testing.T) {
	spec := standInSpec(t)
	m, logged := stage(t, func(a *actor) { a.send(chunksFrom(spec, a.from(spec))...) })
	goroutines := runtime.NumGoroutine() - 1 // without the manager's own
	m.grace = shortGrace
	stuck, answers := make(chan struct{}, 9), make(chan struct{})
	m.inChunk = func(r *run, n int) {
		if n == 1 || n == 6 {
			stuck <- struct{}{}
			<-answers
		}
	}
	token := m.Open(spec)
	for _, n := range []int{0, 5} { // the start of the film, and a jump away from where the disk is stuck
		began := time.Now()
		got, _ := asking(t, m, token, n)
		if a := told(t, got, "a chunk that can be written"); a.err != nil {
			t.Fatalf("chunk %d: %v", n, a.err)
		}
		if took := time.Since(began); took > 10*time.Second {
			t.Errorf("chunk %d came after %v", n, took)
		}
		select {
		case <-stuck:
		case <-time.After(90 * time.Second):
			t.Fatalf("the chunk after %d is not begun", n)
		}
	}
	began := time.Now()
	m.Close()
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("closing the program took %v", took)
	}
	if text := logged(); strings.Count(text, "is still there") != 2 {
		t.Errorf("the log should say of both converters that they are still there:\n%s", text)
	}
	close(answers)
	if !settled(func() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.live) == 0 }) {
		t.Error("the disk answers again, and a converter is not over yet")
	}
	nothingLeft(t, m, goroutines)
}
