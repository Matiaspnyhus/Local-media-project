package hwprobe

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// The whole test with the twin on a PC that is too busy for one of the parts
// that only the processor does.
func TestZZSlowPC(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	for _, c := range []struct {
		name string
		do   func(b *bench)
	}{
		{"nothing is slow", func(*bench) {}},
		{"comparisons run into their limit", func(b *bench) { b.like = 20 * time.Millisecond }},
		{"the 4K film is not made in time", func(b *bench) {
			films := b.films
			b.films = func() map[string]*film {
				all := films()
				all["hdr"].makeLimit = 20 * time.Millisecond
				return all
			}
		}},
	} {
		b := twinBench()
		c.do(b)
		usualOrder := b.order
		b.order = func(films map[string]*film) []step { // the steps that decide, and Intel's
			var few []step
			for i, s := range usualOrder(films) {
				if i < 5 {
					few = append(few, s)
				}
			}
			return few
		}
		r, err := runTest(context.Background(), options(t, standIn{How: "twin", Real: ffmpeg}.use(t), ffprobe), b)
		if err != nil {
			t.Fatal(err)
		}
		v := Judge(r)
		n, _ := json.Marshal(v.Vendors[nvidia])
		t.Logf("RESULT %s: %s, %d ms, %s", c.name, r.State, r.TookMs, n)
		for _, f := range r.Films {
			t.Logf("   film %s made %v after %d ms, ended %q", f.ID, f.Made, f.TookMs, f.Ended)
		}
		for _, l := range r.Comparisons {
			if vendorOf(pathOf(l.ID)) == nvidia || l.Ended != endedOK {
				t.Logf("   %-36s %-10s %d of %d frames, average %v, lowest %v", l.ID, l.Ended, l.Frames, l.Wanted, l.Average, l.Lowest)
			}
		}
	}
}
