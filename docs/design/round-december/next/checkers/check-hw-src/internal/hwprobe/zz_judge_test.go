package hwprobe

import (
	"encoding/json"
	"testing"
)

// What Judge says of a comparison that never got to compare anything.
func TestZZComparisonThatNeverRan(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(c *Comparison)
	}{
		{"hit its time limit before the first line", func(c *Comparison) { c.Ended, c.Frames, c.Average, c.Lowest = timeLimit, 0, 0, 0 }},
		{"hit its time limit half way, all well so far", func(c *Comparison) { c.Ended, c.Frames = timeLimit, 60 }},
		{"never started", func(c *Comparison) { c.Ended, c.Frames, c.Average, c.Lowest = notStarted, 0, 0, 0 }},
		{"cancelled before the first line", func(c *Comparison) { c.Ended, c.Frames, c.Average, c.Lowest = wasCancelled, 0, 0, 0 }},
		{"stuck", func(c *Comparison) { c.Ended, c.Frames, c.Average, c.Lowest = wasStuck, 0, 0, 0 }},
	} {
		r := changed(t, func(_ *Report, _ func(string) *Entry, like func(string) *Comparison) {
			for _, p := range []string{"nvidia-full/sdr/whole:picture", "nvidia-encode/sdr/whole:picture"} {
				c.do(like(p))
			}
		})
		v := Judge(r)
		b, _ := json.Marshal(v)
		t.Logf("RESULT %-48s %s", c.name, b)
	}
}
