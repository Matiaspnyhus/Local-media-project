package hls

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// How far ahead of its viewer a film is read, or converted, is decided here
// and not by ffmpeg (see Manager.hold).

// A viewer who waits for a chunk gets it as fast as the file can be read.
// The limit on how fast a film is read is there for what nobody has asked
// for yet. It used to hold back the chunk being waited for as well: after a
// jump to just past the part read at full speed, that was the whole wait.
func TestAViewerWhoWaitsIsNotHeldToTheReadingSpeed(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	src := source(t, ffmpeg, "plain")
	m := manager(t, ffmpeg)
	m.ReadRate, m.Burst = 1, 6 // as slow as the film plays: 34 seconds for all of it
	g := grid(t, ffprobe, src, 40000)
	token := m.Open(Spec{Path: src, Grid: g, VideoCodec: "h264", AudioTrack: 0, AudioCopy: false})
	start := time.Now()
	for k := range g.Cuts {
		if _, err := m.Segment(context.Background(), token, k); err != nil {
			t.Fatalf("chunk %d: %v", k, err)
		}
	}
	took := time.Since(start)
	t.Logf("all %d chunks, each asked for when the one before had come: %v", len(g.Cuts), took.Round(10*time.Millisecond))
	if took > 12*time.Second {
		t.Errorf("a viewer who waited for every chunk of a 40-second film waited %v, over 12 seconds", took)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.sessions[token].starts; n != 1 {
		t.Errorf("ffmpeg was started %d times, want once", n)
	}
}

// Nobody asks for more: the film is read at full speed for the first
// seconds and then no faster than it was set to be.
func TestWhatNobodyAskedForIsReadAtTheReadingSpeed(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	src := source(t, ffmpeg, "plain")
	m := manager(t, ffmpeg)
	m.ReadRate, m.Burst = 1, 13
	g := grid(t, ffprobe, src, 40000)
	token := m.Open(Spec{Path: src, Grid: g, VideoCodec: "h264", AudioTrack: 0, AudioCopy: true})
	start := time.Now()
	if _, err := m.Segment(context.Background(), token, 0); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	r := m.sessions[token].run
	m.mu.Unlock()
	next := func() int {
		m.mu.Lock()
		defer m.mu.Unlock()
		return r.next
	}
	// Chunks 0 to 2 begin within the first 13 seconds of film. Chunk 3
	// begins at 18 and may be taken after five seconds of the clock.
	if !eventually(func() bool { return next() == 3 }) {
		t.Fatalf("the first chunks were not made ahead of the viewer: %d are there", next())
	}
	time.Sleep(time.Second)
	if n := next(); n != 3 && time.Since(start) < 5*time.Second {
		t.Errorf("%v after the start %d chunks are made, want 3", time.Since(start).Round(time.Millisecond), n)
	}
	// And it does go on by itself.
	for next() < 4 {
		if time.Since(start) > 25*time.Second {
			t.Fatal("the converter did not go on without being asked")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if took := time.Since(start); took < 4500*time.Millisecond {
		t.Errorf("chunk 3 was made %v after the start, want 5 seconds or more", took)
	}
}

// The wait as a viewer met it, with everything set as it ships: a film
// opened at its start, then a jump to one minute, which is where the part
// read at full speed ends. In this film the picture then stands still for
// twenty seconds. The ffmpeg that ships, told to limit its own reading,
// sleeps through every such stretch in full; and on a machine that wakes
// it late from its many short sleeps, it falls below the speed of the film
// in any film.
func TestAJumpToWhereTheFullSpeedPartEnds(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	src := filepath.Join(t.TempDir(), "still.mkv")
	if out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=110",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=110",
		"-vf", "select='not(between(t,61,81))'", "-fps_mode", "vfr",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "48", "-pix_fmt", "yuv420p", "-c:a", "ac3", "-b:a", "96k", src).CombinedOutput(); err != nil {
		t.Fatalf("making the film: %v %s", err, out)
	}
	m := manager(t, ffmpeg)
	g := grid(t, ffprobe, src, 110000)
	token := m.Open(Spec{Path: src, Grid: g, VideoCodec: "h264", AudioTrack: 0, AudioCopy: false})
	ctx := context.Background()
	if _, err := m.Segment(ctx, token, 0); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	s := m.sessions[token]
	m.mu.Unlock()
	// The viewer has watched for a moment: the first minute is made.
	at := g.index(60000)
	if !eventually(func() bool { m.mu.Lock(); defer m.mu.Unlock(); return s.run.next >= at-1 }) {
		t.Fatal("the first minute was not made ahead of the viewer")
	}
	start := time.Now()
	for k := at; k < at+2; k++ {
		if _, err := m.Segment(ctx, token, k); err != nil {
			t.Fatal(err)
		}
	}
	took := time.Since(start)
	t.Logf("the jump to chunk %d and the one after it took %v", at, took.Round(10*time.Millisecond))
	if took > 8*time.Second {
		t.Errorf("a jump to one minute, and the chunk after it, took %v, over 8 seconds", took)
	}
}

// ffmpeg is never told to limit how fast it reads. The one that ships, told
// to read no faster than eight times the film's speed, sent nothing for
// twenty seconds when a film stood still for twenty, converted or not.
func TestFfmpegIsNotLeftToLimitItsOwnReading(t *testing.T) {
	untouched := Spec{Path: "x", Grid: Grid{EndMs: 18000, Cuts: []int64{0, 6000, 12000}}, VideoCodec: "h264", AudioTrack: 0}
	for what, spec := range map[string]Spec{"an untouched": untouched, "a converted": standInSpec(t)} {
		for seg := range spec.Grid.Cuts {
			if a := strings.Join(args(spec, seg), " "); strings.Contains(a, "-readrate") {
				t.Errorf("chunk %d of %s picture: %s", seg, what, a)
			}
		}
	}
}

// chunks is everything the converter sends for a film, a header and then
// each of its chunks.
func chunks(spec Spec) [][]byte {
	all := [][]byte{standInHeader()}
	for _, at := range spec.Grid.Cuts {
		all = append(all, standInFragment(float64(at)))
	}
	return all
}

// running waits until ok is true of the session's run.
func running(t *testing.T, m *Manager, token, what string, ok func(s *session, r *run) bool) {
	t.Helper()
	var is string
	if !eventually(func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		s := m.sessions[token]
		if s == nil || s.run == nil {
			is = "nothing is running"
			return false
		}
		is = fmt.Sprintf("the run from chunk %d has made those up to %d (held back: %v)", s.run.first, s.run.next-1, s.run.held)
		return ok(s, s.run)
	}) {
		t.Fatalf("waited for: %s. Instead %s", what, is)
	}
}

// A converted picture is made ahead of its viewer as an untouched one is
// read ahead: some seconds at once, then so many for each second of the
// clock, and never further than ConvertAhead. Each second made too much is
// work the PC did for nothing if the viewer stops or jumps.
func TestHowFarAheadAConvertedPictureIsMade(t *testing.T) {
	spec := standInSpec(t)
	m, _ := standIn(t, true, chunks(spec)...)
	clock := byHand(m)
	m.ConvertAhead, m.Burst, m.ReadRate = 15, 7, 2 // five chunks ahead
	token := m.Open(spec)
	bg := context.Background()
	if _, err := m.Segment(bg, token, 0); err != nil {
		t.Fatal(err)
	}
	stays := func(n int, why string) {
		t.Helper()
		running(t, m, token, fmt.Sprintf("chunk %d is held back: %s", n, why), func(s *session, r *run) bool {
			return r.held && r.next == n && m.early(s, r, n)
		})
	}
	stays(3, "it begins at 9 seconds, and only 7 are made at once")
	clock.goOn(1000 * time.Millisecond)
	stays(3, "one second later 9 seconds may be made, and it begins at 9.009")
	clock.goOn(10 * time.Millisecond)
	stays(4, "chunk 3 is made now, and this one begins at 12 seconds")
	clock.goOn(time.Hour)
	stays(6, "it is more than five chunks ahead of the viewer, however long that takes")
	if _, err := m.Segment(bg, token, 1); err != nil {
		t.Fatal(err)
	}
	stays(7, "the viewer has gone on by one chunk")
}

// The chunk a viewer waits for and the one after it are made at once,
// whatever the limits say about the rest. The clock does not move here at
// all: were either held back, it would be held back for good.
func TestWhatAViewerOfAConvertedPictureWaitsForIsNotHeldBack(t *testing.T) {
	spec := standInSpec(t)
	m, _ := standIn(t, true, append(chunks(spec), standInFragment(31000))...)
	byHand(m)
	m.ConvertAhead, m.Burst, m.ReadRate = 1, 1, 1
	token := m.Open(spec)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	last := len(spec.Grid.Cuts) - 1
	for k := 0; k < last; k++ {
		if _, err := m.Segment(ctx, token, k); err != nil {
			t.Fatalf("chunk %d: %v", k, err)
		}
		if k+1 < last { // (the last chunk is whole when the converter is done)
			running(t, m, token, fmt.Sprintf("chunk %d is made, the viewer has just had the one before", k+1), func(s *session, r *run) bool { return r.next >= k+2 })
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.sessions[token].starts; n != 1 {
		t.Errorf("the converter was started %d times, want once", n)
	}
}

// How fast the picture is converted is measured by the time the converter
// needed for it. The time it was held back, because it was far enough ahead
// of its viewer, says nothing about how fast it is.
func TestThePaceLeavesOutTheTimeTheConverterWasHeldBack(t *testing.T) {
	spec := standInSpec(t)
	came := make(chan *actor, 1)
	m, _ := stage(t, func(a *actor) { came <- a })
	clock := byHand(m)
	m.ConvertAhead = 3 // one chunk
	token := m.Open(spec)
	bg := context.Background()
	first := make(chan error, 1)
	go func() {
		_, err := m.Segment(bg, token, 0)
		first <- err
	}()
	a := <-came
	all := chunks(spec)
	clock.goOn(40 * time.Second) // it is slow to begin, which is left out too
	a.send(all[0], all[1])
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	clock.goOn(2 * time.Second)
	a.send(all[2])
	running(t, m, token, "chunk 1 is made", func(s *session, r *run) bool { return r.next == 2 })
	clock.goOn(1 * time.Second)
	a.send(all[3])
	running(t, m, token, "chunk 2 is held back", func(s *session, r *run) bool { return r.held && r.next == 2 })
	clock.goOn(100 * time.Second)
	if _, err := m.Segment(bg, token, 1); err != nil {
		t.Fatal(err)
	}
	running(t, m, token, "chunk 2 is made", func(s *session, r *run) bool { return r.next == 3 })
	// Six seconds of film in three.
	if pace, n := m.Pace(token); n != 2 || math.Abs(pace-2.002) > 0.001 {
		t.Errorf("the pace is given as %.3f over %d chunks, want 2.002 over 2", pace, n)
	}
}
