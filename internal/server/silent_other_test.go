//go:build !windows

package server

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The program can be closed, and so be updated, whatever is waiting for a disk
// that does not answer. The fault: only the first read of a film's file was
// left to itself when the program closed. The search for where to cut the film
// reads the file in the program as well, whatever kind of film it is, and then
// the program had stopped serving and did not end until the disk answered.
//
// The silent disk is a named pipe that nobody writes to: whoever opens it
// waits.
func TestTheProgramClosesWhateverWaitsForASilentDisk(t *testing.T) {
	usual := readHead
	readHead = func(string) string { return "this much was read before the disk fell silent" }
	t.Cleanup(func() { readHead = usual })
	const film, size, date, length = "film", 1000, 1, 60_000
	there := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	for _, tc := range []struct {
		what string
		// start has something begin that waits for the file, and returns what
		// says whether it has come that far.
		start func(ctx context.Context, e *env, path string) (waits func() bool)
	}{
		{"the search for where to cut a film", func(ctx context.Context, e *env, path string) func() bool {
			// It begins with a question to ffprobe. The film is read when that
			// has ended.
			asked := path + ".asked"
			e.s.ffprobe = script(t, `echo asked > '`+asked+`'`)
			go e.s.grid(ctx, film, path, size, date, length)
			return func() bool { return there(asked) }
		}},
		{"a look at a film by an ffprobe that does not end when it is told to", func(ctx context.Context, e *env, path string) func() bool {
			// It has started another program, which goes on and holds on to
			// its output. That one ends when its note is gone, with the
			// folder of this test at the latest.
			begun := path + ".begun"
			t.Cleanup(func() { os.Remove(begun) })
			e.s.ffprobe = script(t, `echo begun > '`+begun+`'
( while [ -e '`+begun+`' ]; do sleep 0.1; done ) &
wait`)
			go e.s.pictureFacts(ctx, fileNow{id: film, path: path, size: size, mtime: date})
			return func() bool { return there(begun) }
		}},
		{"reading a subtitle file", func(ctx context.Context, e *env, path string) func() bool {
			dir := t.TempDir()
			e.s.joinSubtitleJob("subtitles", func(ctx context.Context, job *subtitleJob) {
				e.s.runSubtitleJob(ctx, job, path, 0, true, dir, filepath.Join(dir, "subtitles.vtt"))
			})
			return func() bool { return len(e.s.helpers.subSlots) == 1 }
		}},
	} {
		e := newConvertEnv(t)
		path := filepath.Join(t.TempDir(), "Silent Film (2001).mkv")
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		until(t, tc.what+" to begin", tc.start(ctx, e, path))
		time.Sleep(200 * time.Millisecond) // by now it waits for the file itself
		cancel()                           // and nobody waits for it
		closed := make(chan bool)
		go func() {
			e.s.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(15 * time.Second):
			t.Errorf("%s: the program was still not closed after 15 seconds", tc.what)
		}
		// Whoever is still waiting is let go.
		if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	}
}
