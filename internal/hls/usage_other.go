//go:build !linux && !windows

package hls

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// usageEvery is how often a program may be asked about: each time costs the
// starting of another program.
const usageEvery = 100 * time.Millisecond

// used asks the system's own ps what a program has used so far: there is no
// file to read it from, and asking the system directly takes more than Go
// has to offer. ps does not know how much a program has read. It fails when
// the program is gone.
func used(pid int) (u usage, err error) {
	b, err := exec.Command("ps", "-o", "rss=", "-o", "time=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return u, err
	}
	fields := strings.Fields(string(b))
	if len(fields) != 2 {
		return u, errOddUsage
	}
	kb, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return u, errOddUsage
	}
	// Minutes and seconds ("0:01.25"), or hours before them, or days
	// ("1-02:03:04").
	var seconds float64
	days, clock, ok := strings.Cut(fields[1], "-")
	if !ok {
		days, clock = "0", fields[1]
	}
	for _, part := range strings.Split(clock, ":") {
		n, err := strconv.ParseFloat(strings.Replace(part, ",", ".", 1), 64)
		if err != nil {
			return u, errOddUsage
		}
		seconds = seconds*60 + n
	}
	d, _ := strconv.ParseFloat(days, 64)
	return usage{processor: time.Duration((d*86400 + seconds) * float64(time.Second)), memory: kb << 10, read: -1}, nil
}
