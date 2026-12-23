package hls

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A converter that sends nothing any more, and one that does not end when it
// is told to.

// looked waits until every converter that is running has been looked after
// from beginning to end since looked was called.
func looked(t *testing.T, m *Manager) {
	t.Helper()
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

// waiting fails the test if a request has been answered already.
func waiting(t *testing.T, got <-chan answer, when string) {
	t.Helper()
	select {
	case a := <-got:
		t.Fatalf("%s: answered already (%d bytes, %v)", when, len(a.b), a.err)
	default:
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
				all = all[:3]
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
		waiting(t, got, "after ten seconds")
		giveUp()
		<-got
		got, _ = asking(t, m, token, 2)
		pass(t, m, clock, 9*time.Second)
		waiting(t, got, "after 19 seconds of silence")
		if n := startsOf(m, token); n != 1 {
			t.Errorf("after 19 seconds of silence the converter was started %d times, want once", n)
		}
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
		if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "film.mkv did nothing at all for 20s") {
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
			t.Errorf("%s: the converter was started %d times, want %d", what, n, times)
		}
	}
	isTold := func(a answer, who string) {
		t.Helper()
		var told *Trouble
		if !errors.As(a.err, &told) || !strings.Contains(told.Say, "Nothing is coming from the disk") || !strings.Contains(told.Say, `"Test Film (2020)"`) || strings.Contains(told.Say+told.Error(), "Household") {
			t.Errorf("%s: %v (%+v)", who, a.err, told)
		}
	}
	header, _ := asking(t, m, token, -1)
	chunk, _ := asking(t, m, token, 5)
	next, _ := asking(t, m, token, 6)
	pass(t, m, clock, 39*time.Second)
	for _, got := range []<-chan answer{header, chunk, next} {
		waiting(t, got, "after 39 seconds, 19 of them for the second converter")
	}
	tried(2, "after 39 seconds")
	pass(t, m, clock, 3*time.Second)
	isTold(<-header, "who waited for the header")
	isTold(<-chunk, "who waited for a chunk")
	isTold(<-next, "who waited for the chunk after it")
	if !eventually(func() bool { return m.Running() == 0 }) {
		t.Error("something is still running")
	}
	for _, later := range []time.Duration{0, 1, 2, 4, 8, 8, 8} { // as hls.js asks again after an error
		pass(t, m, clock, later*time.Second)
		_, err := m.Segment(patient(t), token, 5)
		isTold(answer{nil, err}, "who asked again")
	}
	tried(2, "after half a minute of asking again")
	if text := logged(); strings.Count(text, "\n") != 1 || strings.Contains(text, "Household") {
		t.Errorf("the log should have one line about it, naming no folder:\n%s", text)
	}
	got, giveUp := asking(t, m, token, 1)
	tried(3, "somewhere else in the film")
	giveUp()
	<-got
	got, giveUp = asking(t, m, token, 5)
	tried(4, "back where nothing came, after having been elsewhere")
	pass(t, m, clock, 42*time.Second)
	isTold(<-got, "who tried there once more")
	giveUp()
	pass(t, m, clock, 21*time.Second)
	_, giveUp = asking(t, m, token, 5)
	tried(6, "when nobody has asked for a while")
	giveUp()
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
		waiting(t, got, "before it was sent")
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
		for _, made := range []string{"3.003", "3.045", "3.086", "3.128", "3.170"} { // a frame every 18 seconds
			pass(t, m, clock, 9*time.Second)
			giveUp()
			got, giveUp = asking(t, m, token, 1)
			pass(t, m, clock, 9*time.Second)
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
		for i := 0; i < 11; i++ {
			pass(t, m, clock, 5*time.Second)
			// It has to have been seen at work since, however little of the
			// processor this machine has to spare.
			before, _ := used(a.Pid)
			if !eventually(func() bool {
				now, err := used(a.Pid)
				return err == nil && now.processor >= before.processor+200*time.Millisecond
			}) {
				t.Fatal("the stand-in does not get to work")
			}
			looked(t, m)
		}
		waiting(t, got, "after 55 seconds of work")
		if n := startsOf(m, token); n != 1 {
			t.Errorf("after 55 seconds of work the converter was started %d times, want once", n)
		}
		// A minute's work with nothing to show for it is enough, though.
		clock.goOn(4 * time.Second)
		looked(t, m)
		clock.goOn(4 * time.Second)
		if !eventually(func() bool { return startsOf(m, token) == 2 }) {
			t.Error("a converter that is at work for ever and sends nothing is let be")
		}
		if text := logged(); !strings.Contains(text, "was at work for 1m0s") {
			t.Errorf("logged: %q", text)
		}
	})
	t.Run("the PC slept", func(t *testing.T) {
		m, a, clock, token, _ := begin(t)
		got, _ := asking(t, m, token, 1)
		pass(t, m, clock, 15*time.Second)
		clock.goOn(50 * time.Second) // it went to sleep in the middle of this, and woke up
		looked(t, m)
		pass(t, m, clock, 15*time.Second)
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
		pass(t, m, clock, 15*time.Second)
		waiting(t, got, "15 seconds after it was let go on")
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
// meanwhile, for the viewer who closes the film and for the program when it
// is closed. And nothing is left behind.
func TestEndingAConverterTakesSecondsWhateverItDoes(t *testing.T) {
	const seconds = 10 * time.Second // on a machine that has other things to do
	ways := map[string]func(a *actor){
		"it just sits there":                        func(a *actor) {},
		"it is busy":                                func(a *actor) { a.do(toWork) },
		"something it started holds its outputs":    func(a *actor) { a.do(toBreed) },
		"it has closed its outputs and stays":       func(a *actor) { a.do(toShut) },
		"it sends and sends, and nobody takes it":   func(a *actor) { a.tell(toSend, make([]byte, 1<<20)) },
		"something it started holds them, and dies": func(a *actor) { a.do(toBreed); a.tell(toQuit, []byte{1}) },
	}
	for how, close := range map[string]func(m *Manager, token string){
		"the film is closed":    func(m *Manager, token string) { m.Stop(token) },
		"the viewer signs out":  func(m *Manager, token string) { m.Drop("ann") },
		"the program is closed": func(m *Manager, token string) { m.Close() },
	} {
		t.Run(how, func(t *testing.T) {
			goroutines := runtime.NumGoroutine()
			spec := standInSpec(t)
			ready := make(chan *actor, len(ways))
			m, _ := stage(t, func(a *actor) {
				a.send(standInHeader(), standInFragment(0), standInFragment(3003))
				ways[a.after("-i")](a)
				ready <- a
			})
			var actors []*actor
			var token string
			for what := range ways {
				spec.Path, spec.Owner = what, "ann"
				token = m.Open(spec)
				if _, err := m.Segment(patient(t), token, 0); err != nil {
					t.Fatal(err)
				}
				actors = append(actors, <-ready)
			}
			_ = goroutines
			began := time.Now()
			close(m, token)
			if took := time.Since(began); took > seconds {
				t.Errorf("it took %v", took)
			}
			if how == "the film is closed" {
				return
			}
			for _, a := range actors {
				select {
				case <-a.gone:
				case <-time.After(5 * time.Second):
					t.Errorf("still there: %s", a.after("-i"))
				}
			}
			m.mu.Lock()
			left := len(m.live)
			m.mu.Unlock()
			if left != 0 {
				t.Errorf("%d converters are still known to run", left)
			}
			if left, _ := filepath.Glob(filepath.Join(m.root, "*")); len(left) != 0 {
				t.Errorf("folders left: %v", left)
			}
			if _, err := os.Stat(m.root); err == nil && how == "the program is closed" {
				t.Error("the chunks' folder is still there")
			}
		})
	}
}
