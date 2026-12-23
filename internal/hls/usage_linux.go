package hls

import (
	"bytes"
	"os"
	"strconv"
	"time"
)

// usageEvery is how often a program may be asked about: here as often as
// anybody likes, it costs next to nothing.
const usageEvery = 0

// used reads what a program has used so far, from the files the system
// keeps about it. It fails when the program is gone.
func used(pid int) (u usage, err error) {
	of := "/proc/" + strconv.Itoa(pid)
	b, err := os.ReadFile(of + "/stat")
	if err != nil {
		return u, err
	}
	// The second field is the program's name in brackets, and may hold
	// anything. The ones wanted are the 14th and 15th, which are how long
	// the processor was at work for it, in hundredths of a second, and the
	// 24th, which is its memory, in pages.
	fields := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:])
	if len(fields) < 22 {
		return u, errOddUsage
	}
	at := func(n int) int64 { v, _ := strconv.ParseInt(string(fields[n-3]), 10, 64); return v }
	u.processor = time.Duration(at(14)+at(15)) * 10 * time.Millisecond
	u.memory = at(24) * int64(os.Getpagesize())
	u.read = -1
	if b, err := os.ReadFile(of + "/io"); err == nil {
		if _, rest, ok := bytes.Cut(b, []byte("rchar: ")); ok {
			n, _, _ := bytes.Cut(rest, []byte("\n"))
			u.read, _ = strconv.ParseInt(string(n), 10, 64)
		}
	}
	return u, nil
}
