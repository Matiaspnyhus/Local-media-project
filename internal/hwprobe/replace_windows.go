//go:build windows

package hwprobe

import "golang.org/x/sys/windows"

// replaceFile puts one file in the place of another in one step, and comes back
// only when that is on the disk itself: a PC that a graphics driver takes down
// loses whatever Windows was still going to write.
func replaceFile(from, to string) error {
	f, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	t, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(f, t, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
