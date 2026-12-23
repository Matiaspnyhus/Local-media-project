//go:build !windows

package hls

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func hideWindow(cmd *exec.Cmd) {}

// apart has a converter started as the head of a group of its own, so that
// it can be ended together with whatever it starts. (ffmpeg starts nothing,
// but what stands in its place on somebody's PC may be a script that starts
// the real one.)
func apart(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// end ends a converter, and its group, in the way that cannot be refused.
// It must not be called once the converter is gone: its number, and its
// group's, may be somebody else's by then.
func end(p *os.Process) {
	p.Kill()
	syscall.Kill(-p.Pid, syscall.SIGKILL)
}

// diskFull reports whether something could not be written because there is
// no room for it.
func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
