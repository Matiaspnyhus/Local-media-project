package hls

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// A converter that breaks off, and a disk that does not take what it made.
// What a viewer gets must be whole, and when they cannot have it they must
// be told why.

// takes counts how often the stand-in was started for each film, so that a
// test can have it do one thing the first time and another the next.
type takes struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *takes) next(film string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[film]++
	return c.n[film]
}

func (c *takes) of(film string) int { c.mu.Lock(); defer c.mu.Unlock(); return c.n[film] }

// The converter dies, or what it sends breaks off, in the middle of a
// chunk that is made of two pieces. The half of it that arrived is never
// handed over as the chunk: the converter is started again, and the viewer
// gets the whole.
func TestAChunkThatBrokeOffIsNotHandedOver(t *testing.T) {
	const killed, asked = 254, 255 // ended by something else on the PC, the hard way and by being asked to
	converted := standInSpec(t)
	untouched := converted
	untouched.Convert = nil
	last := len(converted.Grid.Cuts) - 1
	one, two := standInFragment(24024), standInFragment(24500)
	whole := append(bytes.Clone(one), two...)
	end := box("mfra", make([]byte, 20)) // how ffmpeg ends what it writes
	type film struct {
		sent   []byte // what the first converter sends of it
		status byte   // and how it ends
		starts int    // how many it takes
	}
	films := map[string]film{}
	for name, sent := range map[string][]byte{
		"between its two pieces":                    one,
		"in the first bytes of the second":          append(bytes.Clone(one), two[:5]...),
		"in the middle of the second's index":       append(bytes.Clone(one), two[:40]...),
		"after the second's index, before its data": append(bytes.Clone(one), standInIndex(24500, true)...),
		"in the middle of the second's data":        append(bytes.Clone(one), two[:len(two)-3]...),
	} {
		films[name+", failing"] = film{sent, 1, 2}
		films[name+", killed"] = film{sent, killed, 2}
		if !bytes.Equal(sent, one) {
			films[name+", though it calls that a success"] = film{sent, 0, 2}
		}
	}
	// Something on the PC may end it before it has sent anything of the chunk.
	films["before its first piece, killed"] = film{nil, killed, 2}
	films["before its first piece, asked to end"] = film{end, asked, 2}
	// Asked to end, ffmpeg ends what it is writing properly, wherever that
	// is. And at the end of a damaged film it says that something was wrong,
	// though it has sent all there is.
	films["between its two pieces, asked to end"] = film{append(bytes.Clone(one), end...), asked, 2}
	films["nowhere, with a complaint"] = film{append(bytes.Clone(whole), end...), 1, 1}

	var started takes
	m, _ := stage(t, func(a *actor) {
		name := a.after("-i")
		f := films[strings.TrimSuffix(name, " (converted)")]
		if started.next(name) > 1 {
			a.send(standInHeader(), whole)
			a.quit(0)
			return
		}
		a.send(standInHeader(), f.sent)
		if f.status == killed {
			if p, err := os.FindProcess(a.Pid); err == nil {
				p.Kill()
			}
			return
		}
		a.quit(f.status)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for name, f := range films {
		for _, spec := range []Spec{untouched, converted} {
			spec.Path = name
			if spec.Convert != nil {
				spec.Path += " (converted)"
			}
			b, err := m.Segment(ctx, m.Open(spec), last)
			if err != nil || !bytes.Equal(b, whole) {
				t.Errorf("a chunk that broke off %s: %v, %d bytes of %d", spec.Path, err, len(b), len(whole))
			}
			if n := started.of(spec.Path); n != f.starts {
				t.Errorf("a chunk that broke off %s: the converter was started %d times, want %d", spec.Path, n, f.starts)
			}
		}
	}
}

// unreadable is what ffmpeg says when the disk with the film fails.
const unreadable = "[in#0/matroska,webm @ 0x55d0a1b2c3d4] Error during demuxing: Input/output error\n"

// damaged is what it says when what is in the file makes no sense to it.
const damaged = "[in#0/avi @ 0x55d0a1b2c3d4] Error during demuxing: Invalid data found when processing input\n"

// shut is what it says when the disk fails as it opens the film, which it does
// at every jump.
const shut = "[in#0 @ 0x55d0a1b2c3d4] Error opening input: Input/output error\nError opening input file file:/films/film.mkv.\nError opening input files: Input/output error\n"

// upTo has a stand-in send a film from the chunk it was started for up to
// chunk n, and the first second of that one, and end as after a job done:
// that is what ffmpeg does where it can get no further. first it says why.
func (a *actor) upTo(spec Spec, n int, why string) {
	from := a.from(spec)
	n = max(n, from)
	all := chunksFrom(spec, from)
	a.say(why)
	a.send(append(all[:len(all)-len(spec.Grid.Cuts)+n:len(all)-len(spec.Grid.Cuts)+n], standInPart(float64(spec.Grid.Cuts[n])))...)
	a.quit(0)
}

// A plug is pulled, a network drive drops, or a part of the disk cannot be
// read any more, while a film is watched. ffmpeg ends as after a job done
// then: all it has written is properly ended, and only in words does it say
// that it could not read on. What came of the chunk it was at is not that
// chunk, and the film is not over. The viewer is told, can skip past the
// place, and if the disk is back the film goes on.
func TestAFilmThatCannotBeReadOn(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		var back atomic.Bool
		m, logged := stage(t, func(a *actor) {
			if n := a.from(spec); n < 8 && !back.Load() {
				a.upTo(spec, 5, unreadable)
				return
			}
			a.send(chunksFrom(spec, a.from(spec))...)
			a.quit(0)
		})
		token := m.Open(spec)
		if got := inOrder(t, m, token, spec, 0, 1, 2, 3, 4); got != "0+ 1+ 2+ 3+ 4+" {
			t.Errorf("up to the place that cannot be read: %s", got)
		}
		for i := 1; i <= 2; i++ {
			b, err := m.Segment(patient(t), token, 5)
			var told *Trouble
			if !errors.As(err, &told) || !strings.Contains(told.Say, `"film"`) || !strings.Contains(told.Say, "not connected") {
				t.Errorf("the chunk that cannot be read: %d bytes, %v (%+v)", len(b), err, told)
			}
			if n := startsOf(m, token); n != 1+2*i {
				t.Errorf("asked for it %d times: the converter was started %d times, want %d", i, n, 1+2*i)
			}
		}
		if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "could not be read any further") || !strings.Contains(text, "Input/output error") {
			t.Errorf("logged: %q", text)
		}
		if got := inOrder(t, m, token, spec, 9, 10); got != "9+ 10+" {
			t.Errorf("skipping past the place: %s", got)
		}
		back.Store(true)
		if got := inOrder(t, m, token, spec, 5, 6, 7, 8); got != "5+ 6+ 7+ 8+" {
			t.Errorf("when the disk is back: %s", got)
		}
	}
}

// The disk fails for a moment only, or something on the PC asks the
// converter to end. The viewer does not notice: it is started once more, and
// they get the whole chunk.
func TestAConverterThatEndsEarlyInGoodOrder(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		for how, end := range map[string]func(a *actor){
			"the disk fails in the middle of chunk 5": func(a *actor) { a.upTo(spec, 5, unreadable) },
			"the disk fails as the film is opened":    func(a *actor) { a.say(shut); a.quit(251) },
			"it is asked to end in the middle of chunk 5": func(a *actor) {
				a.send(append(chunksFrom(spec, 0)[:1+5:1+5], standInPart(float64(spec.Grid.Cuts[5])))...)
				a.quit(255)
			},
			"it is asked to end one picture before the end of chunk 5": func(a *actor) {
				from, to := float64(spec.Grid.Cuts[5]), float64(spec.Grid.Cuts[6])-42
				a.send(append(chunksFrom(spec, 0)[:1+5:1+5], standInIndexOf(span{from, to}, &span{from, from + 32}), standInData(from), box("mfra", make([]byte, 20)))...)
				a.quit(255)
			},
		} {
			var tried takes
			m, _ := stage(t, func(a *actor) {
				if tried.next("") == 1 {
					end(a)
					return
				}
				a.send(chunksFrom(spec, a.from(spec))...)
				a.quit(0)
			})
			token := m.Open(spec)
			if got := inOrder(t, m, token, spec, 3, 4, 5, 6, 7); got != "3+ 4+ 5+ 6+ 7+" {
				t.Errorf("picture converted %v, %s: %s", spec.Convert != nil, how, got)
			}
			if n := startsOf(m, token); n != 2 {
				t.Errorf("picture converted %v, %s: %d starts, want 2", spec.Convert != nil, how, n)
			}
		}
	}
}

// What a converter ended with, and whether something else on the PC ended it.
// Windows has numbers of its own for that. The fault: a converter that was
// killed there before it had sent anything was not started once more.
func TestWhoEndedTheConverter(t *testing.T) {
	const inputOutput, invalidData, crashed, byPowerShell = 0xFFFFFFFB, 0xBEBBB1B7, 0xC0000005, 0xFFFFFFFF // as Windows hands them on
	for _, c := range []struct {
		system  string
		status  int64
		outside bool
	}{
		{"linux", 0, false}, {"linux", 1, false}, {"linux", 251, false}, {"linux", 255, true}, {"linux", -1, true}, {"darwin", -1, true}, {"darwin", 1, false},
		{"windows", 0, false}, {"windows", 1, true}, {"windows", 255, true}, {"windows", inputOutput, false}, {"windows", invalidData, false}, {"windows", crashed, true}, {"windows", byPowerShell, true},
	} {
		if got := endedFromOutside(c.system, int(c.status)); got != c.outside {
			t.Errorf("%s, status %#x: ended from outside: %v, want %v", c.system, c.status, got, c.outside)
		}
	}
}

// A film that is damaged in the middle. ffmpeg gets no further there, and
// it will be the same the next time. What there is of the chunk is all there
// is of it, and right behind it is taken for the end. But whoever skips
// ahead finds the film going on.
func TestAFilmDamagedInTheMiddle(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		m, _ := stage(t, func(a *actor) {
			if a.from(spec) < 8 {
				a.upTo(spec, 5, damaged)
				return
			}
			a.send(chunksFrom(spec, a.from(spec))...)
			a.quit(0)
		})
		token := m.Open(spec)
		want := standInPart(float64(spec.Grid.Cuts[5]))
		if b, err := m.Segment(patient(t), token, 5); err != nil || !bytes.HasPrefix(want, b) || len(b) < 100 {
			t.Errorf("what there is of the chunk at the damaged place: %d bytes, %v", len(b), err)
		}
		if _, err := m.Segment(patient(t), token, 6); !errors.Is(err, ErrPastEnd) || startsOf(m, token) != 1 {
			t.Errorf("right behind it: %v, with %d starts", err, startsOf(m, token))
		}
		if got := inOrder(t, m, token, spec, 9, 10); got != "9+ 10+" {
			t.Errorf("skipping ahead: %s", got)
		}
	}
}

// The disk is full when the viewer jumps, and what fills it are the very
// chunks they were watching, which are kept for the case that they come back.
// Those are given up, and the jump is answered.
func TestAJumpOnAFullDisk(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has a file that answers as a full disk does")
	}
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		manager := make(chan *Manager, 1)
		m, _ := stage(t, func(a *actor) {
			if a.from(spec) == 12 {
				m := <-manager
				manager <- m
				if old, _ := filepath.Glob(filepath.Join(m.root, "*", "run-1")); len(old) > 0 {
					inTheWay(t, m, 12, func(path string) error { return os.Symlink("/dev/full", path) })
				}
			}
			a.send(chunksFrom(spec, a.from(spec))...)
		})
		manager <- m
		token, _ := watched(t, m, spec)
		if got := inOrder(t, m, token, spec, 12, 13); got != "12+ 13+" {
			t.Errorf("a jump, with a disk that is full as long as the old chunks are there: %s", got)
		}
		if n := startsOf(m, token); n != 3 {
			t.Errorf("the converter was started %d times, want 3: at first, for the jump, and when there was room", n)
		}
	}
}

// And if there is not even room for the folder the new ones go into.
func TestRoomIsMadeByGivingUpWhatIsKept(t *testing.T) {
	dir := t.TempDir()
	old := &run{dir: filepath.Join(dir, "run-1")}
	if err := os.Mkdir(old.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s, times := &session{dir: dir, kept: old}, 0
	full := func() error {
		times++
		if _, err := os.Stat(old.dir); err == nil {
			return syscall.ENOSPC
		}
		return nil
	}
	if err := s.room(full); err != nil || times != 2 || s.kept != nil {
		t.Errorf("with something that can be given up: %v after %d tries, and it is still kept: %v", err, times, s.kept != nil)
	}
	times = 0
	if err := s.room(func() error { times++; return syscall.ENOSPC }); !errors.Is(err, syscall.ENOSPC) || times != 1 {
		t.Errorf("with nothing that can be given up: %v after %d tries", err, times)
	}
}

// inTheWay sees to it that chunk n cannot be written by any run of the only
// open film: something else of that name is in its place already, put there
// by put.
func inTheWay(t *testing.T, m *Manager, n int, put func(path string) error) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if err := put(filepath.Join(s.dir, "run-"+strconv.Itoa(s.gen), "seg-"+strconv.Itoa(n)+".m4s.tmp")); err != nil {
			t.Error(err)
		}
	}
}

// A chunk cannot be written: the disk is full, or something else is wrong
// with it. The program ends the converter then, so ffmpeg has nothing to
// say about it: the program itself must. Whoever waits is told, and the log
// says it once, however often it happens, and names no folder.
func TestAViewerIsToldThatAChunkCouldNotBeWritten(t *testing.T) {
	ways := map[string]struct {
		put  func(path string) error
		says string
	}{
		"a folder is in its place": {func(path string) error { return os.Mkdir(path, 0o700) }, "could not be saved"},
	}
	if runtime.GOOS == "linux" { // which has a file that answers as a full disk does
		ways["the disk is full"] = struct {
			put  func(path string) error
			says string
		}{func(path string) error { return os.Symlink("/dev/full", path) }, "disk is full"}
	}
	for what, way := range ways {
		t.Run(what, func(t *testing.T) {
			manager := make(chan *Manager, 1)
			m, logged := stage(t, func(a *actor) {
				m := <-manager
				manager <- m
				inTheWay(t, m, 3, way.put)
				a.send(chunks(standInSpec(t))...)
			})
			manager <- m
			spec := standInSpec(t)
			spec.Path = filepath.Join(t.TempDir(), "Household Videos", "Test Film (2020).mkv")
			token := m.Open(spec)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			for k := 0; k < 3; k++ {
				if _, err := m.Segment(ctx, token, k); err != nil {
					t.Fatalf("chunk %d, which can be written: %v", k, err)
				}
			}
			for i := 0; i < 2; i++ {
				_, err := m.Segment(ctx, token, 3)
				var told *Trouble
				if !errors.As(err, &told) {
					t.Fatalf("the chunk that cannot be written: %v", err)
				}
				if !strings.Contains(err.Error(), "chunk 3 could not be written") || !strings.Contains(told.Say, way.says) || !strings.Contains(told.Say, "Test Film (2020)") {
					t.Errorf("the chunk that cannot be written: %q, and the viewer is told %q", err, told.Say)
				}
				for _, text := range []string{err.Error(), told.Say} {
					if strings.Contains(text, "Household") || strings.Contains(text, m.root) || strings.Contains(text, token) {
						t.Errorf("a folder is named: %s", text)
					}
				}
			}
			if text := logged(); strings.Count(text, "could not be written") != 1 || strings.Contains(text, m.root) || strings.Contains(text, token) || strings.Contains(text, "Household") {
				t.Errorf("the log should say once that a chunk could not be written, and name no folder:\n%s", text)
			}
			// Something else is wrong with one chunk only: the film goes on after it.
			if _, err := m.Segment(ctx, token, 4); err != nil {
				t.Errorf("the chunk after it: %v", err)
			}
		})
	}
}
