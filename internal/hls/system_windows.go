package hls

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// apart has nothing to do on Windows, where programs are not ended by the
// group. If a converter has started something itself (some ways of
// installing ffmpeg put a small program in its place that starts the real
// one), that ends when it finds that nobody takes what it sends any more:
// see process.close.
func apart(cmd *exec.Cmd) {}

// end ends a converter, in the way that cannot be refused.
func end(p *os.Process) { p.Kill() }

// diskFull reports whether something could not be written because there is
// no room for it.
func diskFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
