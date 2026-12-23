//go:build windows

package hwprobe

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hideWindow keeps the black window away that Windows otherwise opens for a
// program like ffmpeg, and puts work that is not measured behind everything
// else the PC is doing.
func hideWindow(cmd *exec.Cmd, quiet bool) {
	flags := uint32(windows.CREATE_NO_WINDOW)
	if quiet {
		flags |= windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
}

// exitCode is the number a process ended with. ffmpeg's are its own error
// numbers, which are below zero, and Windows hands them over as very large
// ones: -22 comes as 4294967274. (Linux keeps only the last eight bits: 234.)
func exitCode(s *os.ProcessState) int { return int(int32(uint32(s.ExitCode()))) }
