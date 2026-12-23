//go:build !linux && !windows

package subs

import "os"

// bytesRead is how much a running program has read since it was started,
// where the system says so. macOS does, but not to a program written as
// this one is.
func bytesRead(p *os.Process) (int64, bool) { return 0, false }
