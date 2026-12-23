package hwprobe

import (
	"fmt"
	"testing"
	"time"
)

// Things that stand in a report and that Judge does not look at.
func TestZZNotLookedAt(t *testing.T) {
	late := int64(19000)
	for _, c := range []struct {
		name string
		do   func(r *Report, run func(string) *Entry)
	}{
		{"every card run takes 19 s to its first chunk", func(r *Report, run func(string) *Entry) {
			for _, e := range r.Runs {
				if vendorOfRun(e.ID) == nvidia {
					e.FirstChunkMs, e.FirstOutputMs, e.FirstFrameMs = &late, &late, &late
				}
			}
		}},
		{"two at once both failed, gaps and hlg came out wrong", func(r *Report, run func(string) *Entry) {
			no := false
			r.Runs = append(r.Runs,
				&Entry{ID: "nvidia-full/hdr/pair-1", Ended: endedFailed, Class: busyCard},
				&Entry{ID: "nvidia-full/hdr/pair-2", Ended: endedFailed, Class: busyCard},
				&Entry{ID: "nvidia-full/gaps/whole", Ended: endedOK, MissingMs: []int64{5005, 8008}, OrderOK: &no, TimesSame: &no},
				&Entry{ID: "nvidia-full/hlg/whole", Ended: endedOK, OrderOK: &no, TimesSame: &no})
			r.Comparisons = append(r.Comparisons, &Comparison{ID: "nvidia-full/hlg/whole:picture", Ended: endedOK, Frames: 72, Wanted: 72, Average: 9, Lowest: 7})
		}},
		{"the highest second is five times the ceiling", func(r *Report, run func(string) *Entry) {
			for _, e := range r.Runs {
				if vendorOfRun(e.ID) == nvidia && e.AverageKbit > 0 {
					e.HighestKbit = 50000
				}
			}
		}},
		{"cut after a minute: no speeds yet", func(r *Report, run func(string) *Entry) {
			takenOut(r, func(id string) bool {
				return len(id) > 6 && (id[len(id)-6:] == "/speed") || vendorOfRun(id) == intel && id != "intel-encode/open"
			}, "")
			r.State, r.Cause = "cancelled", "film"
		}},
	} {
		r := changed(t, func(r *Report, run func(string) *Entry, _ func(string) *Comparison) { c.do(r, run) })
		v := Judge(r)
		n := v.Vendors[nvidia]
		t.Logf("RESULT %-56s nvidia %-15s intel %-15s notes %v %s", c.name, n.Word, v.Vendors[intel].Word, v.Notes, fmt.Sprint(n.Against))
	}
	_ = time.Now
}
