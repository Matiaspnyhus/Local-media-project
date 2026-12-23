package hls

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
			var m *Manager
			m, logged := stage(t, func(a *actor) {
				inTheWay(t, m, 3, way.put)
				a.send(chunks(standInSpec(t))...)
			})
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

var _ = fmt.Sprint
