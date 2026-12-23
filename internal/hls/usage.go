package hls

import (
	"errors"
	"time"
)

// usage is what a program has used of the PC since it was started. Each
// system is asked in its own way (see used).
type usage struct {
	processor time.Duration // how long the processor has been at work for it
	memory    int64         // the bytes of memory it takes up now
	read      int64         // the bytes it has read, from the disk or anywhere else; -1 if the system does not say
}

var errOddUsage = errors.New("the system describes the program in an unknown way")
