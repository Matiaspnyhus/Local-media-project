//go:build !windows

package hls

import (
	"errors"
	"os/exec"
	"syscall"
)

func hideWindow(cmd *exec.Cmd) {}

// diskFull reports whether something could not be written because there is
// no room for it.
func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
