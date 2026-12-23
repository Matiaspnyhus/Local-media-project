//go:build !windows

package hls

import (
	"os/exec"
	"syscall"
)

// outOfReach sees to it that a program is not ended along with the one that
// starts it.
func outOfReach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
