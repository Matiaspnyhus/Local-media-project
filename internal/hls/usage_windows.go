package hls

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	getMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
	getIoCounters = kernel32.NewProc("GetProcessIoCounters")
)

// memoryCounters is what Windows says about a program's memory
// (PROCESS_MEMORY_COUNTERS).
type memoryCounters struct {
	size, pageFaults           uint32
	peakWorkingSet, workingSet uintptr
	peakPagedPool, pagedPool   uintptr
	peakOtherPool, otherPool   uintptr
	own, peakOwn               uintptr // what it has asked for, on the disk or not
}

// usageEvery is how often a program may be asked about: here as often as
// anybody likes, it costs next to nothing.
const usageEvery = 0

// used reads what a program has used so far. It fails when the program is
// gone.
func used(pid int) (u usage, err error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return u, err
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return u, err
	}
	// Both are lengths of time here, in steps of 100 nanoseconds.
	length := func(t windows.Filetime) time.Duration {
		return time.Duration(int64(t.HighDateTime)<<32|int64(t.LowDateTime)) * 100
	}
	u.processor = length(kernel) + length(user)
	m := memoryCounters{}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, err := getMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.size)); ok == 0 {
		return u, err
	}
	u.memory = int64(m.own)
	u.read = -1
	var io windows.IO_COUNTERS
	if ok, _, _ := getIoCounters.Call(uintptr(h), uintptr(unsafe.Pointer(&io))); ok != 0 {
		u.read = int64(io.ReadTransferCount)
	}
	return u, nil
}
