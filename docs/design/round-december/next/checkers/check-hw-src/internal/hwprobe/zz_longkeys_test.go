package hwprobe

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

// Key frames nobody asked for that come only later in a film than the test
// films last: they are in the lines of the speed runs, and nobody reads them.
func TestZZKeysInLongRuns(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	mistakes["Z a key frame of its own now and then, late in a film"] = func(a []string) []string {
		i := slices.Index(a, "-force_key_frames")
		if i < 0 || !slices.Contains(a, "-stream_loop") {
			return a
		}
		a = slices.Clone(a)
		a[i+1] = "expr:gte(t,n_forced*2)"
		return a
	}
	b := twinBench()
	b.order = func(films map[string]*film) []step {
		var few []task
		for _, s := range order(films) {
			for _, k := range s.tasks {
				keep := k.film == nil && len(k.runs) == 0
				for _, r := range k.runs {
					keep = keep || (r.path == software || r.path == nvidiaFull) && (r.kind == kindSpeed || r.kind == kindWhole || r.kind == kindJump || r.kind == kindLong) && r.film != nil && (r.film.id == "sdr" || r.film.id == "hdr")
				}
				if k.film != nil && len(k.runs) == 0 && (k.film.id == "sdr" || k.film.id == "hdr") {
					keep = true
				}
				if keep {
					few = append(few, k)
				}
			}
		}
		return []step{{stageNvidiaCloser, few}}
	}
	r, err := runTest(context.Background(), options(t, standIn{How: "twin", Real: ffmpeg, Faults: map[string]string{nvidiaFull: "Z a key frame of its own now and then, late in a film"}}.use(t), ffprobe), b)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range r.Runs {
		if e.Speed != nil {
			e.Args = nil
			j, _ := json.Marshal(e)
			t.Logf("ENTRY %s", j)
		}
	}
	v := Judge(r)
	t.Logf("RESULT nvidia %s, against nvidia-full %v", v.Vendors[nvidia].Word, v.Vendors[nvidia].Against[nvidiaFull])
}
