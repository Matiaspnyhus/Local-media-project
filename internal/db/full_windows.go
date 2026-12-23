//go:build windows

package db

import (
	"errors"

	"golang.org/x/sys/windows"
)

// diskFull reports whether a file could not be written because there is no
// room left on the disk.
func diskFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
