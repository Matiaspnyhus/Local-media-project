package hwprobe

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// How fast each is, and what is said then.
func TestZZSpeedSentences(t *testing.T) {
	for name, s := range map[string]map[string]float64{
		"the card is faster, but not three times playing speed": {software + "/sdr": 1.3, software + "/hdr": 0.4, nvidiaEncode + "/sdr": 2.6, nvidiaFull + "/sdr": 2.6, nvidiaEncode + "/hdr": 0.6, nvidiaFull + "/hdr": 2.6},
		"an old PC with a fair card for ordinary films":         {software + "/sdr": 0.8, software + "/hdr": 0.2, nvidiaEncode + "/sdr": 2.2, nvidiaFull + "/sdr": 2.8, nvidiaEncode + "/hdr": 0.3, nvidiaFull + "/hdr": 1.6},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := tested(t, context.Background(), standIn{Speeds: s}, nil)
			tell(t, r)
			v := Judge(r)
			for _, p := range pathsOf(nvidia) {
				t.Logf("    against %s: %v", p, v.Vendors[nvidia].Against[p])
			}
		})
	}
}

// The files a test left behind in a folder that is somebody else's too: what
// Sweep takes away.
func TestZZSweepTakesOnlyItsOwn(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"sdr.mkv", "hdr.mkv", "holiday.mkv", "nvidia-full-sdr-whole.mp4", "x.txt", "d-h264-8.mkv", "software-gaps-join.mp4"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	os.MkdirAll(filepath.Join(dir, "gaps.ts", "inside"), 0o700)
	Sweep(dir)
	t.Logf("left: %q", filesIn(t, dir))
}

// The converter answers late when it is asked for its version, as it may the
// first time a virus scanner sees it.
func TestZZLateVersion(t *testing.T) {
	exe, _ := os.Executable()
	o, b := options(t, exe, exe), quickBench()
	standIn{How: "pretend", Rules: []answer{{Has: []string{"-version"}, Only: 1, WaitMs: 11000, Work: true}}, Log: filepath.Join(t.TempDir(), "log")}.use(t)
	r, err := runTest(context.Background(), o, b)
	t.Logf("%v, %v; reports: %q", r, err, filesIn(t, o.Dir))
	r, err = runTest(context.Background(), o, b)
	t.Logf("pressed again: %v, %v", r != nil, err)
}
