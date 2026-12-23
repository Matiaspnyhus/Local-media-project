package subs

import (
	"bytes"
	"os"
	"strconv"
)

// bytesRead is how much a running program has read since it was started,
// from anywhere. Linux keeps count of it for every program ("rchar", the
// first line of /proc/<its number>/io).
func bytesRead(p *os.Process) (int64, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(p.Pid) + "/io")
	if err != nil {
		return 0, false
	}
	line, _, _ := bytes.Cut(b, []byte("\n"))
	count, ok := bytes.CutPrefix(line, []byte("rchar: "))
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(string(count), 10, 64)
	return n, err == nil
}
