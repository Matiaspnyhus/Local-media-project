//go:build !windows

package library

func connectedDrives() ([]drive, error) { return nil, nil }
