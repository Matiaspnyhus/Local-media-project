//go:build windows

package hwprobe

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"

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

var procSetProcessInformation = kernel32.NewProc("SetProcessInformation")

// fullSpeed asks Windows not to hold a program back. Windows 11 may have one
// without a window do its work slowly, on the small cores of the processor, to
// save power. Nobody who wrote this has seen that happen to ffmpeg. The test
// makes one run with this and the same one without it, which will tell.
func fullSpeed(p *os.Process) error {
	if err := procSetProcessInformation.Find(); err != nil {
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(p.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	const (
		processPowerThrottling = 4 // of PROCESS_INFORMATION_CLASS
		executionSpeed         = 1 // PROCESS_POWER_THROTTLING_EXECUTION_SPEED
	)
	// PROCESS_POWER_THROTTLING_STATE: which of its holdings-back is meant, and
	// that it is off.
	state := struct{ version, control, state uint32 }{1, executionSpeed, 0}
	ok, _, err := procSetProcessInformation.Call(uintptr(h), processPowerThrottling, uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state))
	if ok == 0 {
		return err
	}
	return nil
}
