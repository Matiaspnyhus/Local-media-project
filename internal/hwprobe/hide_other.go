//go:build !windows

package hwprobe

import (
	"errors"
	"os"
	"os/exec"
)

func hideWindow(cmd *exec.Cmd, quiet bool) {}

func exitCode(s *os.ProcessState) int { return s.ExitCode() }

// fullSpeed is for Windows only.
func fullSpeed(p *os.Process) error { return errors.ErrUnsupported }
