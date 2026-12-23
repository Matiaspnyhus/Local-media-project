package hwprobe

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// A disk that fills up in the middle of the test, at one place after the other.
// It is a real one, made in memory, which only an administrator can do: where that
// is not allowed the test is passed over, and those in report_test.go have to do.
//
// (The report grows from run to run. So every size of disk is full somewhere
// else: before a card is opened, while one works, or at the very end.)
func TestSmallDisk(t *testing.T) {
	exe := standIn{How: "pretend"}.use(t)
	where := map[string]int{}
	for size := 40; size <= 160; size += 20 {
		o, b := options(t, exe, exe), quickBench()
		disk := filepath.Join(filepath.Dir(o.Dir), "disk")
		if err := os.Mkdir(disk, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mount("tmpfs", disk, "tmpfs", 0, fmt.Sprintf("size=%dk", size)); err != nil {
			t.Skipf("no disk can be made here: %v", err)
		}
		func() {
			defer func() {
				if err := syscall.Unmount(disk, 0); err != nil {
					t.Error(err)
				}
			}()
			o.Dir = filepath.Join(disk, "reports")
			r, err := runTest(context.Background(), o, b)
			if err != nil {
				t.Fatalf("%d KB: %v", size, err)
			}
			before, err := Latest(o.Dir)
			if err != nil {
				t.Fatalf("%d KB: %v", size, err)
			}
			if err := syscall.Mount("tmpfs", disk, "tmpfs", syscall.MS_REMOUNT, "size=10m"); err != nil {
				t.Fatal(err)
			}
			if err := Recover(o.Dir); err != nil {
				t.Errorf("%d KB: %v", size, err)
			}
			after, err := Latest(o.Dir)
			if err != nil {
				t.Fatalf("%d KB: %v", size, err)
			}
			v, n := Judge(after), len(after.Runs)
			t.Logf("%d KB: Run says %q after %d runs, the disk %q after %d, and after the next start %q; NVIDIA %s, Intel %s",
				size, r.State, len(r.Runs), before.State, n, after.State, v.Vendors[nvidia].Word, v.Vendors[intel].Word)
			if r.State != stateUnwritten || before.State != stateUnwritten || after.State != stateUnwritten || v.DownWith != "" || n == 0 || after.Runs[n-1].Ended == wentDown {
				t.Errorf("%d KB: a full disk is taken for something else", size)
			}
			for _, name := range []string{newName, runningName} {
				if _, err := os.Stat(filepath.Join(o.Dir, name)); err == nil {
					t.Errorf("%d KB: %s was left behind", size, name)
				}
			}
			where[fmt.Sprint(n)]++
		}()
	}
	if len(where) < 4 {
		t.Errorf("the disk was full at only %d different places", len(where))
	}
}

// The films that are converted are kept by this program itself, not by ffmpeg.
// /dev/full is a disk that is always full.
func TestNoRoomForWhatWasConverted(t *testing.T) {
	for stage, name := range map[string]string{stageProcessorOrdinary: "software-sdr-whole.mp4", stageNvidiaOrdinary: "nvidia-encode-sdr-whole.mp4"} {
		r, _ := tested(t, context.Background(), standIn{}, func(o *Options, b *bench) {
			at(stage, func() {
				if err := os.Symlink("/dev/full", filepath.Join(o.WorkDir, name)); err != nil {
					t.Error(err)
				}
			})(o, b)
		})
		last, v := r.Runs[len(r.Runs)-1], Judge(r)
		if r.State != stateUnwritten || fileOf(last.ID) != name || last.Ended != endedOK || last.Unread != notWritten {
			t.Errorf("%s: %s, and the last run is %+v", stage, r.State, last)
		}
		if v.Vendors[nvidia].Word != wordNotFinished || v.Vendors[intel].Word != wordNotFinished || !slices.Equal(v.Notes, []string{"could-not-write"}) {
			t.Errorf("%s: %+v", stage, v)
		}
	}
}
