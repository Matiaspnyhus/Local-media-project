//go:build !windows

package hls

import (
	"io"
	"net"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"
)

// outOfReach sees to it that a program is not ended along with the one that
// starts it.
func outOfReach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// What stands in ffmpeg's place on somebody's PC may be a script that
// starts the real one. When it is ended, what it started ends too, even
// though it sends nothing and so does not find out that nobody listens.
// (On Windows the program as a whole sees to that: see cmd/localmedia.)
func TestWhatAConverterStartedEndsWithIt(t *testing.T) {
	var here atomic.Int32
	t.Setenv(standInSeen, listen(t, func(conn net.Conn) {
		here.Add(1)
		io.Copy(io.Discard, conn)
		here.Add(-1)
	}))
	m, _ := stage(t, func(a *actor) {
		a.do(toBreed, []byte("in the same group"))
		a.send(standInHeader(), standInFragment(0))
	})
	token := m.Open(standInSpec(t))
	if _, err := m.Segment(patient(t), token, 0); err != nil {
		t.Fatal(err)
	}
	if !eventually(func() bool { return here.Load() == 2 }) {
		t.Fatalf("%d programs are there, want the stand-in and the one it started", here.Load())
	}
	m.Stop(token)
	if !eventually(func() bool { return here.Load() == 0 }) {
		t.Errorf("the film is closed, and %d programs are still there", here.Load())
	}
}
