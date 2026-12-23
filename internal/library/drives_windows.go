package library

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// connectedDrives lists the drives with a letter and a serial number. (From
// Microsoft's documentation of GetLogicalDrives, GetDriveType and
// GetVolumeInformation. It could be compiled here, but not run: there is a
// test for it that only the checks on Windows run.) Only disks and what is
// plugged in like one are asked: a shared folder of another computer has
// its letter from the owner, and may take long to answer; a disc in a DVD
// drive would start to turn.
func connectedDrives() ([]drive, error) {
	letters, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var out []drive
	for i := range 26 {
		if letters&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		name, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if t := windows.GetDriveType(name); t != windows.DRIVE_FIXED && t != windows.DRIVE_REMOVABLE {
			continue
		}
		// An empty card reader has a letter and answers with an error. (Go
		// sees to it that Windows does not ask for a disc to be put in.)
		var serial uint32
		if err := windows.GetVolumeInformation(name, nil, 0, &serial, nil, nil, nil, 0); err != nil || serial == 0 {
			continue
		}
		out = append(out, drive{root, fmt.Sprintf("%08X", serial)})
	}
	return out, nil
}
