package hwprobe

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func short(t *testing.T, r *Report) {
	t.Helper()
	bad := 0
	for _, e := range r.Runs {
		if e.Ended != endedOK || e.Unread != "" || e.Slept {
			if bad++; bad <= 14 {
				t.Logf("  %-28s %-12s %-18s unread %q slept %v %q", e.ID, e.Ended, e.Class, e.Unread, e.Slept, e.Said)
			}
		}
	}
	for _, f := range r.Films {
		if !f.AsExpected {
			t.Logf("  film %-6s made %v as expected %v ended %q class %q %q", f.ID, f.Made, f.AsExpected, f.Ended, f.Class, f.Said)
		}
	}
	for _, c := range r.Comparisons {
		if c.Ended != endedOK || c.Frames != c.Wanted {
			t.Logf("  comparison %s ended %q frames %d of %d %q", c.ID, c.Ended, c.Frames, c.Wanted, c.Said)
		}
	}
	t.Logf("  %d runs, not tried: %v", len(r.Runs), whyNot(r))
	tell(t, r)
	v := Judge(r)
	for _, p := range pathsOf(nvidia) {
		t.Logf("    against %s: %v", p, v.Vendors[nvidia].Against[p])
	}
}

// Nothing of the card's ever came out.
func TestZZNothingCameOut(t *testing.T) {
	onCard := func(path string) []string {
		if path == nvidiaFull {
			return []string{"scale_cuda", "-i sdr.mkv"}
		}
		return []string{"h264_nvenc", "-i sdr.mkv"}
	}
	for name, rules := range map[string][]answer{
		"refused": {{Has: []string{"h264_nvenc", "-i sdr.mkv"}, Said: "[h264_nvenc @ 0x5581] [error] InitializeEncoder failed: invalid param (8): (no details)", Exit: 1}},
		"unknown": {{Has: []string{"h264_nvenc", "-i sdr.mkv"}, Said: "[error] nobody knows this", Exit: 1}},
		"busy and silent": {{Has: onCard(nvidiaFull), Hang: true},
			{Has: onCard(nvidiaEncode), Said: "[h264_nvenc @ 0x5581] [error] OpenEncodeSessionEx failed: out of memory (10): (no details)", Exit: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := tested(t, context.Background(), standIn{Rules: rules}, func(o *Options, b *bench) { b.limits.early = 600 * time.Millisecond })
			short(t, r)
		})
	}
}

// The HDR film is not made in time, or the processor cannot convert it.
func TestZZNoHDRFilm(t *testing.T) {
	t.Run("the film takes too long", func(t *testing.T) {
		r, _ := tested(t, context.Background(), standIn{Rules: []answer{{Has: []string{" -y -f lavfi", "hdr.mkv"}, Hang: true}}}, func(o *Options, b *bench) {
			b.films = func() map[string]*film {
				all := usualFilms()
				all["hdr"].makeLimit = 500 * time.Millisecond
				return all
			}
		})
		short(t, r)
	})
	t.Run("the processor is too slow for it", func(t *testing.T) {
		r, _ := tested(t, context.Background(), standIn{Rules: []answer{{Has: []string{"libx264", "-i hdr.mkv", "-f mp4"}, Hang: true, Out: "x"}}}, func(o *Options, b *bench) {
			b.films = func() map[string]*film {
				all := usualFilms()
				all["hdr"].runLimit = 500 * time.Millisecond
				return all
			}
		})
		short(t, r)
	})
}

// The PC sleeps in the middle of something that opens no card. As on Windows,
// where Go's timers go on meanwhile, the limit is over when it wakes up.
func TestZZSleepElsewhere(t *testing.T) {
	for name, c := range map[string]struct {
		has   []string
		limit func(b *bench)
	}{
		"while the ordinary film is made": {[]string{" -y -f lavfi", "sdr.mkv"}, func(b *bench) {
			b.films = func() map[string]*film {
				all := usualFilms()
				all["sdr"].makeLimit = 500 * time.Millisecond
				return all
			}
		}},
		"while the HDR film is made": {[]string{" -y -f lavfi", "hdr.mkv"}, func(b *bench) {
			b.films = func() map[string]*film {
				all := usualFilms()
				all["hdr"].makeLimit = 500 * time.Millisecond
				return all
			}
		}},
		"while the first film is listed":  {[]string{"packet=pts_time -of", "sdr.mkv"}, func(b *bench) { b.limits.list = 500 * time.Millisecond }},
		"while a converted film is listed": {[]string{"packet=pts_time,dts_time", "nvidia-full-sdr-whole.mp4"}, func(b *bench) { b.limits.list = 500 * time.Millisecond }},
		"while two are compared":          {[]string{"psnr=stats_file=-", "-i nvidia-full-sdr-whole.mp4"}, func(b *bench) { b.limits.like = 500 * time.Millisecond }},
		"while the encoders are listed":    {[]string{"-encoders"}, func(b *bench) { b.limits.ask = 500 * time.Millisecond }},
	} {
		t.Run(name, func(t *testing.T) {
			here := filepath.Join(t.TempDir(), "here")
			var ahead atomic.Int64
			r, _ := tested(t, context.Background(), standIn{Rules: []answer{{Has: c.has, Only: 1, Hang: true, Touch: here}}}, func(o *Options, b *bench) {
				c.limit(b)
				b.now = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
				go func() {
					for range 2000 {
						if _, err := os.Stat(here); err == nil {
							ahead.Store(int64(3 * time.Hour)) // the lid was closed
							return
						}
						time.Sleep(5 * time.Millisecond)
					}
				}()
			})
			short(t, r)
		})
	}
}

// The card is asked whether it still answers, and says it has no room.
func TestZZCheckIsBusy(t *testing.T) {
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{
		{Has: []string{"h264_nvenc", "-i sdr.mkv", "-f mp4"}, Only: 1, Said: "[error] nobody knows this", Exit: 1},
		{Has: []string{"testsrc2=size=1920x1080", "h264_nvenc"}, From: 3, Said: "[h264_nvenc @ 0x5581] [error] OpenEncodeSessionEx failed: out of memory (10): (no details)", Exit: 1},
	}}, nil)
	short(t, r)
}

// The disk is full. /dev/full is one that always is.
func TestZZDiskFull(t *testing.T) {
	full := func(t *testing.T, dir string, names ...string) {
		for _, n := range names {
			os.Remove(filepath.Join(dir, n))
			if err := os.Symlink("/dev/full", filepath.Join(dir, n)); err != nil {
				t.Error(err)
			}
		}
	}
	for name, c := range map[string]struct {
		stage string
		names []string
	}{
		"no room for the first film":           {stageProcessorOrdinary, []string{"sdr.mkv"}},
		"no room for what the processor makes": {stageProcessorOrdinary, []string{"software-sdr-whole.mp4", "software-sdr-jump.mp4"}},
		"no room for what the card makes": {stageNvidiaOrdinary, []string{"nvidia-full-sdr-whole.mp4", "nvidia-full-sdr-jump.mp4", "nvidia-encode-sdr-whole.mp4", "nvidia-encode-sdr-jump.mp4"}},
		"no room for the HDR film":        {stageProcessorHDR, []string{"hdr.mkv"}},
	} {
		t.Run(name, func(t *testing.T) {
			exe, _ := os.Executable()
			o, b := options(t, exe, exe), quickBench()
			standIn{How: "pretend", Reports: o.Dir}.use(t)
			o.Progress = func(p Progress) {
				if p.Stage == c.stage {
					full(t, o.WorkDir, c.names...)
				}
			}
			r, err := runTest(context.Background(), o, b)
			if err != nil {
				t.Fatal(err)
			}
			short(t, r)
			t.Logf("    left: %q", filesIn(t, o.WorkDir))
		})
	}
	// The report's own disk.
	for _, stage := range []string{stageLooking, stageProcessorOrdinary, stageNvidiaOrdinary, stageSpeeds, stageWarm} {
		t.Run("no room for the report from "+stage, func(t *testing.T) {
			exe, _ := os.Executable()
			o, b := options(t, exe, exe), quickBench()
			standIn{How: "pretend", Reports: o.Dir}.use(t)
			o.Progress = func(p Progress) {
				if p.Stage == stage {
					full(t, o.Dir, newName)
				}
			}
			r, err := runTest(context.Background(), o, b)
			if err != nil {
				t.Fatal(err)
			}
			short(t, r)
			disk, err := Latest(o.Dir)
			if disk == nil {
				t.Errorf("no report on the disk: %v", err)
				return
			}
			t.Logf("    on the disk: state %s, %d runs, in flight %+v; Latest says %v; files %q", disk.State, len(disk.Runs), disk.InFlight, err, filesIn(t, o.Dir))
			if err := Recover(o.Dir); err != nil {
				t.Logf("    Recover: %v", err)
			}
			if disk, _ = Latest(o.Dir); disk != nil {
				t.Logf("    after Recover: state %s", disk.State)
				tell(t, disk)
			}
		})
	}
}

var _ = json.Marshal
var _ = strings.Contains
