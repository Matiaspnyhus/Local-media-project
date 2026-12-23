//go:build !windows

package db

import (
	"errors"
	"syscall"
)

// diskFull reports whether a file could not be written because there is no
// room left on the disk.
func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
