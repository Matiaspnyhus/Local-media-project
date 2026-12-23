//go:build !windows

package hwprobe

import "runtime"

// Nobody runs the server with a graphics card on another system than Windows
// yet, so there is nothing to find out there.

func lookAtPC() (PC, []string) { return PC{Cores: runtime.NumCPU()}, nil }

func powerNow() *Power { return nil }

func findNvidiaSmi() string { return "" }
