//go:build windows

package hwprobe

import (
	"errors"

	"golang.org/x/sys/windows"
)

// freeRoom is how much this program may still put on the disk that a folder is
// on.
func freeRoom(dir string) (int64, error) {
	d, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(d, &free, nil, nil)
	return int64(min(free, 1<<62)), err
}

// noRoom says whether something could not be written because the disk is full.
// Windows has two numbers for that.
func noRoom(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
