package hls

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// Requests nobody waits for any more. A player that jumps about gives up
// one request for the next, and a browser gives up after ten seconds and
// asks again. What was asked for and given up says nothing about where the
// viewer is: the converter goes by what somebody waits for, and by what
// they were last given.

// untouched is a film like spec with its picture passed on as it is.
func untouched(spec Spec) Spec {
	spec.Convert = nil
	return spec
}

// patient is what a request has whose player waits for as long as any test
// would: long enough on a slow machine, and not for ever.
func patient(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// givenUp is what a request has whose player is no longer waiting.
func givenUp() context.Context {
	ctx, giveUp := context.WithCancel(context.Background())
	giveUp()
	return ctx
}

// watched opens the stand-in's film, has its viewer watch the first chunk
// and waits until the converter has made the two after it, which is as far
// ahead as it may go here, and is held back.
func watched(t *testing.T, m *Manager, spec Spec) (token string, stays func(why string)) {
	t.Helper()
	m.Ahead, m.ConvertAhead = 2, 7
	token = m.Open(spec)
	if _, err := m.Segment(patient(t), token, 0); err != nil {
		t.Fatal(err)
	}
	stays = func(why string) {
		t.Helper()
		running(t, m, token, "it is two chunks ahead of its viewer and held back, "+why, func(s *session, r *run) bool {
			return r.held && r.first == 0 && r.next == 3 && m.early(s, r, 3)
		})
	}
	stays("to begin with")
	return token, stays
}

// folders lists the runs that have chunks on the disk for a session.
func folders(m *Manager, token string) (names []string) {
	found, _ := filepath.Glob(filepath.Join(m.root, token, "*"))
	for _, f := range found {
		names = append(names, filepath.Base(f))
	}
	return names
}

// startsOf is how often ffmpeg was started for a session.
func startsOf(m *Manager, token string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[token].starts
}

// A jump far ahead is asked for and given up before it began. The converter
// stays where it was: it does not run on to a place nobody will watch, and
// the chunks the viewer is about to ask for are still there.
func TestAJumpGivenUpAtOnceLeavesTheConverterAlone(t *testing.T) {
	film := standInFilm(t, 40)
	for _, spec := range []Spec{untouched(film), film} {
		m, _ := standIn(t, true, chunks(spec)...)
		m.Behind, m.ConvertBehind = 1, 3
		token, stays := watched(t, m, spec)
		// Far off, just after what is being made, and made already.
		for _, n := range []int{30, 4, 2} {
			if _, err := m.Segment(givenUp(), token, n); !errors.Is(err, context.Canceled) && (n > 2 || err != nil) {
				t.Errorf("chunk %d, which nobody waits for: %v", n, err)
			}
			stays(fmt.Sprintf("whoever asked for chunk %d has given up", n))
		}
		for n := 1; n < 4; n++ {
			if _, err := m.Segment(patient(t), token, n); err != nil {
				t.Errorf("chunk %d, which the viewer watches next: %v", n, err)
			}
		}
		if n := startsOf(m, token); n != 1 {
			t.Errorf("the converter was started %d times for a viewer who just watches, want once", n)
		}
	}
}

// A jump is given up while the old converter is being stopped for it. What
// that one made is what the viewer goes on with, so it is still there, and
// it does not stay on the disk for good either.
func TestAJumpGivenUpWhileTheConverterIsStoppedCostsNothing(t *testing.T) {
	spec := untouched(standInFilm(t, 40))
	m, _ := stage(t, func(a *actor) { a.send(chunksFrom(spec, a.from(spec))...) })
	clock := byHand(m)
	token, _ := watched(t, m, spec)
	bg := patient(t)
	jump := func(when func(giveUp func())) {
		t.Helper()
		ctx, giveUp := context.WithCancel(bg)
		done := make(chan error, 1)
		reached, resume := gap(t, m)
		go func() {
			_, err := m.Segment(ctx, token, 30)
			done <- err
		}()
		arrive(t, reached)
		when(func() { giveUp(); resume() })
		giveUp()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("the jump that was given up: %v", err)
		}
	}
	jump(func(giveUp func()) { giveUp() })
	for n := 1; n < 3; n++ {
		if _, err := m.Segment(bg, token, n); err != nil {
			t.Errorf("chunk %d, made before the jump that was given up: %v", n, err)
		}
	}
	if n := startsOf(m, token); n != 1 {
		t.Errorf("the converter was started %d times, want once: the chunks were there", n)
	}
	// The film goes on where that left it.
	if _, err := m.Segment(bg, token, 3); err != nil {
		t.Fatal(err)
	}
	if n := startsOf(m, token); n != 2 {
		t.Errorf("the converter was started %d times, want twice", n)
	}
	running(t, m, token, "it is two chunks ahead", func(s *session, r *run) bool { return r.next == 6 })
	// Given up once more, and then nobody asks for anything: after a while
	// the disk has its room back.
	jump(func(giveUp func()) { giveUp() })
	clock.goOn(m.IdleStop + time.Second)
	if !settled(func() bool { return len(folders(m, token)) == 0 }) {
		t.Errorf("left on the disk after nobody asked for anything for a while: %v", folders(m, token))
	}
}

// chunksFrom is what a converter started at chunk n sends.
func chunksFrom(spec Spec, n int) [][]byte {
	all := chunks(spec)
	return append(all[:1:1], all[1+n:]...)
}

// A jump is given up when the converter has already been started where it
// went, but has sent nothing yet that anybody was given. The viewer is still
// where they were, and what was made there is still there.
func TestAJumpGivenUpOnceTheConverterHasMovedKeepsTheOldChunks(t *testing.T) {
	spec := untouched(standInFilm(t, 40))
	came := make(chan *actor, 8)
	m, _ := stage(t, func(a *actor) {
		if a.from(spec) == 30 {
			came <- a // sends what it is told to, and not before
			return
		}
		a.send(chunksFrom(spec, a.from(spec))...)
	})
	token, _ := watched(t, m, spec)
	bg := patient(t)
	ctx, giveUp := context.WithCancel(bg)
	done := make(chan error, 1)
	go func() {
		_, err := m.Segment(ctx, token, 30)
		done <- err
	}()
	moved := <-came
	giveUp()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("the jump that was given up: %v", err)
	}
	moved.tell(toSend, chunksFrom(spec, 30)...)
	for n := 1; n < 3; n++ {
		if _, err := m.Segment(bg, token, n); err != nil {
			t.Errorf("chunk %d, made before the jump that was given up: %v", n, err)
		}
	}
	if n := startsOf(m, token); n != 2 {
		t.Errorf("the converter was started %d times, want twice: the film and the jump", n)
	}
	// It goes on there; then, once the viewer has truly moved, the chunks of
	// where they were are given up too.
	for i, n := range []int{3, 30} {
		if _, err := m.Segment(bg, token, n); err != nil {
			t.Fatalf("chunk %d: %v", n, err)
		}
		if left := folders(m, token); len(left) != 1 {
			t.Errorf("after chunk %d was handed over, the disk holds what these runs made: %v", n, left)
		}
		if n := startsOf(m, token); n != 3+i {
			t.Errorf("the converter was started %d times, want %d", n, 3+i)
		}
		// The second time the place is jumped to, the chunks come at once.
		go func() {
			if a, ok := <-came; ok {
				a.tell(toSend, chunksFrom(spec, 30)...)
			}
		}()
	}
	close(came)
}

// A player asks for several chunks in a row at once, and for the header with
// them. Whichever of them is looked at first, one converter makes them all.
func TestSeveralChunksAskedForAtOnceTakeOneConverter(t *testing.T) {
	ctx, film := patient(t), standInFilm(t, 40)
	for _, spec := range []Spec{untouched(film), film} {
		m, _ := stage(t, func(a *actor) { a.send(chunksFrom(spec, a.from(spec))...) })
		m.Ahead, m.ConvertAhead = 2, 7
		for _, order := range [][]int{{20, 21, 22, 23, -1}, {23, 22, 21, 20, -1}, {-1, 22, 20, 23, 21}, {20, 21, 22, 23, 24, 25}, {20, 22, 21}, {20, 24, 22, 23, 21}} {
			token := m.Open(spec)
			got := make(chan error, len(order))
			// They come one after the other, but none is answered in between:
			// the manager gets no further than noting them.
			m.mu.Lock()
			s := m.sessions[token]
			s.halting = make(chan struct{})
			m.mu.Unlock()
			for i, n := range order {
				go func() {
					_, err := m.wait(ctx, token, n)
					if err != nil {
						err = fmt.Errorf("chunk %d: %w", n, err)
					}
					got <- err
				}()
				if !eventually(func() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(s.asks) == i+1 }) {
					t.Fatal("the requests did not arrive")
				}
			}
			m.mu.Lock()
			close(s.halting)
			s.halting = nil
			m.mu.Unlock()
			for range order {
				if err := <-got; err != nil {
					t.Errorf("asked for in the order %v: %v", order, err)
				}
			}
			// The header alone would be made from the top.
			if n := startsOf(m, token); n > 2 || n > 1 && order[0] != -1 {
				t.Errorf("asked for in the order %v: the converter was started %d times", order, n)
			}
			m.Stop(token)
		}
	}
}

// Three chunks in a row are asked for at once, and the last of them arrives
// before the one in the middle, when the converter has just been started for
// the first. It stays there for all three.
func TestTheLastOfThreeChunksArrivesBeforeTheSecond(t *testing.T) {
	film := standInFilm(t, 40)
	for _, spec := range []Spec{untouched(film), film} {
		came, all := make(chan struct{}, 9), make(chan struct{})
		m, _ := stage(t, func(a *actor) {
			came <- struct{}{}
			<-all
			a.send(chunksFrom(spec, a.from(spec))...)
		})
		token := m.Open(spec)
		first, _ := asking(t, m, token, 20)
		<-came
		second, _ := asking(t, m, token, 21)
		last, _ := asking(t, m, token, 23)
		middle, _ := asking(t, m, token, 22)
		time.Sleep(2 * moment) // each of them has looked for its chunk by now
		close(all)
		for n, got := range map[int]<-chan answer{20: first, 21: second, 22: middle, 23: last} {
			if a := told(t, got, "one of the chunks"); a.err != nil {
				t.Errorf("chunk %d: %v", n, a.err)
			}
		}
		if n := startsOf(m, token); n != 1 {
			t.Errorf("the converter was started %d times, want once", n)
		}
	}
}

// A converter that was moved for a jump nobody waits for any more makes two
// chunks there, in case they come back to it, and no more.
func TestAConverterMovedForNobodyMakesTwoChunksThere(t *testing.T) {
	film := standInFilm(t, 40)
	for _, spec := range []Spec{untouched(film), film} {
		came := make(chan *actor, 8)
		m, _ := stage(t, func(a *actor) {
			if a.from(spec) == 20 {
				came <- a
				return
			}
			a.send(chunksFrom(spec, a.from(spec))...)
		})
		token, _ := watched(t, m, spec)
		got, giveUp := asking(t, m, token, 20)
		moved := <-came
		giveUp()
		told(t, got, "the jump that was given up")
		go moved.send(chunksFrom(spec, 20)...)
		running(t, m, token, "nobody waits for what it makes, so it makes two chunks and is held back", func(s *session, r *run) bool {
			return r.first == 20 && r.next == 22 && r.held && m.early(s, r, 22)
		})
	}
}

// Only the header is asked for, after the converter was stopped because
// nobody was watching. It is known, and nothing is started for it.
func TestTheHeaderNeedsNoConverterOnceItIsKnown(t *testing.T) {
	spec := untouched(standInFilm(t, 40))
	m, _ := stage(t, func(a *actor) { a.send(chunksFrom(spec, a.from(spec))...) })
	clock := byHand(m)
	token, _ := watched(t, m, spec)
	clock.goOn(m.IdleStop + time.Second)
	if !settled(func() bool { return m.Running() == 0 && len(folders(m, token)) == 0 }) {
		t.Fatal("the converter was not stopped")
	}
	if _, err := m.Init(patient(t), token); err != nil {
		t.Fatal(err)
	}
	if n := startsOf(m, token); n != 1 {
		t.Errorf("the converter was started %d times, want once: the header was there", n)
	}
}

// Nobody has asked for anything for a while, and the converter is being
// stopped for that, when the viewer comes back. What is there is handed over
// at once, and as they are watching again it is not taken away after all.
func TestAViewerWhoComesBackAsTheConverterIsStoppedFindsTheirChunks(t *testing.T) {
	spec := untouched(standInFilm(t, 40))
	m, _ := stage(t, func(a *actor) { a.send(chunksFrom(spec, a.from(spec))...) })
	clock := byHand(m)
	token, _ := watched(t, m, spec)
	reached, resume := gap(t, m)
	clock.goOn(m.IdleStop + time.Second)
	arrive(t, reached)
	for n := 1; n < 3; n++ {
		if n == 2 {
			resume()
			if !eventually(func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.sessions[token].halting == nil }) {
				t.Fatal("the converter is being stopped still")
			}
		}
		if _, err := m.Segment(patient(t), token, n); err != nil {
			t.Errorf("chunk %d: %v", n, err)
		}
	}
	if n := startsOf(m, token); n != 1 {
		t.Errorf("the converter was started %d times, want once: the chunks were there", n)
	}
}
