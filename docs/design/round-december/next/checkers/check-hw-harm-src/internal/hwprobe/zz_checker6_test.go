package hwprobe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Every kind of command misbehaves in every way, one after the other.
func TestZZEveryMischief(t *testing.T) {
	kinds := []struct {
		name string
		has  []string
		not  []string
	}{
		{"version", []string{"-version"}, nil},
		{"hwaccels", []string{"-hwaccels"}, nil},
		{"encoders", []string{"-encoders"}, nil},
		{"filters", []string{"-filters"}, nil},
		{"nvidia-smi", []string{"--query-gpu="}, nil},
		{"opening nvidia", []string{"h264_nvenc", "testsrc2=size=1920x1080:rate"}, nil},
		{"opening intel", []string{"h264_qsv", "testsrc2=size=1920x1080:rate"}, nil},
		{"making sdr", []string{" -y -f lavfi", "sdr.mkv"}, nil},
		{"making hdr", []string{" -y -f lavfi", "hdr.mkv"}, nil},
		{"listing a film", []string{"packet=pts_time -of"}, nil},
		{"listing the result", []string{"packet=pts_time,dts_time"}, nil},
		{"processor whole", []string{"libx264", "-i sdr.mkv", "-f mp4"}, []string{"trim=start"}},
		{"nvidia whole", []string{"scale_cuda", "-i sdr.mkv", "-f mp4"}, []string{"trim=start"}},
		{"comparison", []string{"psnr=stats_file=-", ".mp4 -i"}, nil},
		{"speed", []string{"scale_cuda", "-stream_loop"}, nil},
		{"decoding", []string{"psnr=stats_file=-", "-hwaccel cuda"}, nil},
	}
	for _, c := range []struct {
		name  string
		a     answer
		stuck bool
	}{
		{"hangs", answer{Hang: true}, false},
		{"hangs and cannot be killed", answer{Hang: true}, true},
		{"floods its output", answer{Flood: 1 << 30, Hang: true}, false},
		{"floods its complaints", answer{Chat: 2000000, Hang: true}, false},
		{"leaves another behind", answer{Leaves: true, Work: true}, false},
		{"is killed by something", answer{Exit: 137}, false},
	} {
		for _, k := range kinds {
			a := c.a
			a.Has, a.Not = k.has, k.not
			var mu sync.Mutex
			var stubborn []*os.Process
			exe, _ := os.Executable()
			o, b := options(t, exe, exe), quickBench()
			a.Touch = filepath.Join(t.TempDir(), "here")
			standIn{How: "pretend", Rules: []answer{a}}.use(t)
			b.limits.ask, b.limits.early, b.limits.open, b.limits.speed, b.limits.long = 1500*time.Millisecond, time.Second, 1500*time.Millisecond, 1500*time.Millisecond, 1500*time.Millisecond
			b.limits.list, b.limits.like, b.limits.decode, b.limits.sample, b.limits.smi = 1500*time.Millisecond, 1500*time.Millisecond, 1500*time.Millisecond, 1500*time.Millisecond, 1500*time.Millisecond
			b.films = func() map[string]*film {
				all := usualFilms()
				for _, f := range all {
					f.makeLimit, f.runLimit = 1500*time.Millisecond, 1500*time.Millisecond
				}
				return all
			}
			b.stopLimit = 300 * time.Millisecond
			if c.stuck {
				b.kill = func(p *os.Process) error {
					mu.Lock()
					defer mu.Unlock()
					stubborn = append(stubborn, p)
					return errors.New("access is denied")
				}
			}
			began := time.Now()
			back := make(chan struct{})
			var r *Report
			var err error
			go func() { r, err = runTest(context.Background(), o, b); close(back) }()
			select {
			case <-back:
			case <-time.After(150 * time.Second):
				t.Errorf("%s %s: Run has not come back after 150 s", k.name, c.name)
				os.Remove(a.Touch)
				<-back
			}
			took := time.Since(began).Round(100 * time.Millisecond)
			os.Remove(a.Touch)
			for _, p := range stubborn {
				p.Kill()
			}
			if err != nil {
				t.Logf("%-20s %-28s %6v error: %v", k.name, c.name, took, err)
				continue
			}
			on, _ := Latest(o.Dir)
			v := Judge(r)
			t.Logf("%-20s %-28s %6v %s, nvidia %s, intel %s, notes %v, not known %v; on disk %s; left %q", k.name, c.name, took, r.State, v.Vendors[nvidia].Word, v.Vendors[intel].Word, v.Notes, r.NotKnown, on.State, filesIn(t, o.WorkDir))
		}
	}
}
