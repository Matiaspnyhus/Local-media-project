package hwprobe

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The disk is filled by something else while the card is at work.
func TestZZDiskFullWhileTheCardWorks(t *testing.T) {
	exe, _ := os.Executable()
	o, b := options(t, exe, exe), quickBench()
	here := filepath.Join(t.TempDir(), "here")
	standIn{How: "pretend", Rules: []answer{{Has: []string{"scale_cuda", "-i sdr.mkv", "level+verbose"}, Touch: here, WaitMs: 500, Work: true}}}.use(t)
	go func() {
		for range 4000 {
			if _, err := os.Stat(here); err == nil {
				os.Remove(filepath.Join(o.Dir, newName))
				os.Symlink("/dev/full", filepath.Join(o.Dir, newName))
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Run returned: state %s, %d runs", r.State, len(r.Runs))
	tell(t, r)
	on, _ := Latest(o.Dir)
	t.Logf("on the disk: state %s, in flight %+v", on.State, on.InFlight)
	os.Remove(filepath.Join(o.Dir, newName)) // there is room again
	if err := Recover(o.Dir); err != nil {
		t.Error(err)
	}
	on, _ = Latest(o.Dir)
	last := on.Runs[len(on.Runs)-1]
	t.Logf("after the next start: state %s, the last run is %s, which %q", on.State, last.ID, last.Ended)
	tell(t, on)
}

// Something else has the report open for longer than two seconds at the end.
func TestZZLastSaveFails(t *testing.T) {
	exe, _ := os.Executable()
	o, b := options(t, exe, exe), quickBench()
	standIn{How: "pretend"}.use(t)
	b.power = func() *Power { // asked at the very end
		os.Remove(filepath.Join(o.Dir, newName))
		os.Symlink("/dev/full", filepath.Join(o.Dir, newName))
		return nil
	}
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Run returned: state %s, %d runs", r.State, len(r.Runs))
	os.Remove(filepath.Join(o.Dir, newName))
	Recover(o.Dir)
	on, _ := Latest(o.Dir)
	t.Logf("after the next start: state %s", on.State)
}
