//go:build windows

package hwprobe

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// What Windows is asked about a program that was started: whether it runs behind
// everything else, and that it is not held back. This is a real one, though not
// ffmpeg.
func TestHowWindowsRunsIt(t *testing.T) {
	// A program that runs behind the others itself hands that on to those it
	// starts, unless it says otherwise.
	normal := uint32(windows.NORMAL_PRIORITY_CLASS)
	switch own, err := windows.GetPriorityClass(windows.CurrentProcess()); {
	case err != nil:
		t.Error(err)
	case own == windows.BELOW_NORMAL_PRIORITY_CLASS, own == windows.IDLE_PRIORITY_CLASS:
		normal = own
	}
	for _, quiet := range []bool{true, false} {
		here := filepath.Join(t.TempDir(), "here")
		exe := standIn{How: "pretend", Rules: []answer{{Has: []string{"anything"}, Out: "one\n", Hang: true, Touch: here}}}.use(t)
		b := usual()
		var program *os.Process
		asked := false
		b.fullSpeed = func(p *os.Process) error {
			program, asked = p, true
			return fullSpeed(p)
		}
		class := uint32(0)
		e := b.process(context.Background(), t.TempDir(), proc{exe: exe, args: []string{"anything"}, whole: time.Minute, quiet: quiet, fullSpeed: true,
			out: func(time.Duration, []byte) bool {
				h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(program.Pid))
				if err != nil {
					t.Error(err)
					return true
				}
				defer windows.CloseHandle(h)
				if class, err = windows.GetPriorityClass(h); err != nil {
					t.Error(err)
				}
				return true
			}})
		want := normal
		if quiet {
			want = windows.BELOW_NORMAL_PRIORITY_CLASS
		}
		if e.how != endedOK || class != want {
			t.Errorf("quiet: %v. It ended with %q, its priority is %#x and not %#x", quiet, e.how, class, want)
		}
		if !asked {
			t.Error("Windows was not asked to let it run at full speed")
		}
		if e.heldBack {
			// Windows 10 before 1709 does not know the question. Every one after it does.
			t.Error("Windows would not do it")
		}
	}
}
