package hwprobe

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// More mistakes a card could make: what it says of its own film is wrong, while
// every dot of the picture is right.
func init() {
	mistakes["says that its picture is HDR"] = inPicture(func(p string) string {
		i := strings.LastIndex(p, "setparams=")
		return p[:i] + "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv"
	})
	mistakes["says that its picture is twice as wide"] = inPicture(func(p string) string { return strings.Replace(p, "setsar=1", "setsar=2", 1) })
	mistakes["a level that phones refuse"] = func(a []string) []string {
		i := slices.Index(a, "-profile:v")
		return slices.Insert(slices.Clone(a), i, "-level", "6.2")
	}
}

func TestZZHeaderSaysOtherwise(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	faults := map[string]string{nvidiaFull: "says that its picture is HDR", nvidiaEncode: "a level that phones refuse", intelFull: "says that its picture is twice as wide"}
	exe := standIn{How: "twin", Real: ffmpeg, Faults: faults}.use(t)
	o := options(t, exe, ffprobe)
	b := twinBench()
	// The films are looked at before they are taken away.
	o.Progress = func(p Progress) {
		if p.Stage != stageNvidiaCloser && p.Stage != stageOthers {
			return
		}
		for _, f := range []string{"software-sdr-whole.mp4", "nvidia-encode-sdr-whole.mp4", "software-hdr-whole.mp4", "nvidia-full-hdr-whole.mp4", "intel-encode-sdr-whole.mp4"} {
			cmd := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=profile,level,width,height,sample_aspect_ratio,color_range,color_space,color_transfer,color_primaries", "-of", "compact=p=0", f)
			cmd.Dir = o.WorkDir
			out, _ := cmd.CombinedOutput()
			t.Logf("at %s: %s: %s", p.Stage, f, strings.TrimSpace(string(out)))
		}
	}
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	v := Judge(r)
	for _, vendor := range []string{nvidia, intel} {
		for _, p := range pathsOf(vendor) {
			for _, f := range judged {
				t.Logf("%s, %s, mistake %q: against it: %q", p, f, faults[p], unmeasured(v.Vendors[vendor].Against[p][f]))
			}
		}
	}
	for _, id := range []string{"software/sdr/whole", "nvidia-encode/sdr/whole", "nvidia-full/sdr/whole", "software/hdr/whole", "nvidia-full/hdr/whole", "intel-full/sdr/whole"} {
		e := find(t, r, id)
		t.Logf("%s: header %d bytes, %s", id, e.HeaderBytes, e.Header)
	}
	tell(t, r)
}
