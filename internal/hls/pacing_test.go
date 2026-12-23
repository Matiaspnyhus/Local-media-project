package hls

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// How far ahead of its viewer a film is read, when its picture is passed on
// untouched, is decided here and not by ffmpeg (see Manager.hold).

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

func TestFfmpegIsNotLeftToLimitItsOwnReading(t *testing.T) {
	g := Grid{EndMs: 18000, Cuts: []int64{0, 6000, 12000}}
	for seg := range g.Cuts {
		if a := strings.Join(args(Spec{Path: "x", Grid: g, VideoCodec: "h264", AudioTrack: 0}, seg, 8, 60), " "); strings.Contains(a, "-readrate") {
			t.Errorf("chunk %d of an untouched picture: %s", seg, a)
		}
	}
}
