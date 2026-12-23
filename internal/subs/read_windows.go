package subs

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetProcessIoCounters = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessIoCounters")

// ioCounters is Windows' IO_COUNTERS.
type ioCounters struct {
	ReadOperations, WriteOperations, OtherOperations uint64
	ReadBytes, WriteBytes, OtherBytes                uint64
}

// bytesRead is how much a running program has read since it was started,
// from anywhere. Windows keeps count of it for every program.
func bytesRead(p *os.Process) (n int64, ok bool) {
	if procGetProcessIoCounters.Find() != nil {
		return 0, false
	}
	var c ioCounters
	err := p.WithHandle(func(handle uintptr) {
		done, _, _ := procGetProcessIoCounters.Call(handle, uintptr(unsafe.Pointer(&c)))
		ok = done != 0
	})
	return int64(c.ReadBytes), ok && err == nil
}
