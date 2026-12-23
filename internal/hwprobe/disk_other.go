//go:build !windows

package hwprobe

import (
	"errors"
	"syscall"
)

// freeRoom is how much this program may still put on the disk that a folder is
// on.
func freeRoom(dir string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

// noRoom says whether something could not be written because the disk is full, or
// because this account may not have more of it.
func noRoom(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
