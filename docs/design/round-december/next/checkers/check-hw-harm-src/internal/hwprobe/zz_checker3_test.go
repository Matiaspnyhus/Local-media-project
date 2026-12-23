package hwprobe

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The report's own disk becomes full in the middle of the test, as disks do: the
// report grows and at some moment there is no room for it any more. Then the
// owner makes room and starts the program again.
func TestZZSmallDisk(t *testing.T) {
	disk := os.Getenv("LM_ZZ_SMALL")
	if disk == "" {
		t.Skip("needs a tiny disk")
	}
	for _, size := range []string{"48k", "80k", "120k", "160k", "200k"} {
		t.Run(size, func(t *testing.T) {
			if out, err := exec.Command("mount", "-t", "tmpfs", "-o", "size="+size, "tmpfs", disk).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			defer exec.Command("umount", disk).Run()
			exe, _ := os.Executable()
			o, b := options(t, exe, exe), quickBench()
			standIn{How: "pretend", Log: filepath.Join(t.TempDir(), "commands")}.use(t)
			o.Dir = filepath.Join(disk, "reports")
			r, err := runTest(context.Background(), o, b)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("Run returned: state %s, %d runs, %v", r.State, len(r.Runs), whyNot(r))
			tell(t, r)
			on, err := Latest(o.Dir)
			if on == nil {
				t.Fatal("nothing on the disk", err)
			}
			t.Logf("on the disk: state %s, %d runs, in flight %+v, files %q", on.State, len(on.Runs), on.InFlight, filesIn(t, o.Dir))
			if out, err := exec.Command("mount", "-o", "remount,size=10m", disk).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			if err := Recover(o.Dir); err != nil {
				t.Error(err)
			}
			on, _ = Latest(o.Dir)
			last := on.Runs[len(on.Runs)-1]
			t.Logf("after there was room again and the program started: state %s, the last run is %s, which %q", on.State, last.ID, last.Ended)
			tell(t, on)
		})
	}
}
