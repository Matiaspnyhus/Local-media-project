//go:build !windows

package hwprobe

import (
	"os"
	"os/exec"
)

func hideWindow(cmd *exec.Cmd, quiet bool) {}

func exitCode(s *os.ProcessState) int { return s.ExitCode() }
