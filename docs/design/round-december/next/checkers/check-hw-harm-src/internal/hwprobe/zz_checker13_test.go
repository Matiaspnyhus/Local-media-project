package hwprobe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The same as TestZZSmallDisk with many sizes: how often is a card named as the
// one that took the PC down, when it was only the disk that was full?
func TestZZSmallDiskSweep(t *testing.T) {
	disk := os.Getenv("LM_ZZ_SMALL")
	if disk == "" {
		t.Skip("needs a tiny disk")
	}
	exe, _ := os.Executable()
	count := map[string]int{}
	for size := 36; size <= 144; size += 4 {
		if out, err := exec.Command("mount", "-t", "tmpfs", "-o", fmt.Sprintf("size=%dk", size), "tmpfs", disk).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		func() {
			defer exec.Command("umount", disk).Run()
			o, b := options(t, exe, exe), quickBench()
			standIn{How: "pretend", Log: filepath.Join(t.TempDir(), "commands")}.use(t)
			o.Dir = filepath.Join(disk, "reports")
			r, err := runTest(context.Background(), o, b)
			if err != nil {
				t.Logf("%dk: %v", size, err)
				return
			}
			on, _ := Latest(o.Dir)
			before := on.State
			if out, err := exec.Command("mount", "-o", "remount,size=10m", disk).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			if err := Recover(o.Dir); err != nil {
				t.Error(err)
			}
			on, _ = Latest(o.Dir)
			v := Judge(on)
			last := on.Runs[len(on.Runs)-1]
			how := fmt.Sprintf("Run said %q, the disk %q, after the next start %q, down with %q", r.State, before, on.State, v.DownWith)
			count[how]++
			t.Logf("%dk: %s (last run %s: %s; nvidia %s, intel %s)", size, how, last.ID, last.Ended, v.Vendors[nvidia].Word, v.Vendors[intel].Word)
		}()
	}
	for h, n := range count {
		t.Logf("%3d  %s", n, h)
	}
}
