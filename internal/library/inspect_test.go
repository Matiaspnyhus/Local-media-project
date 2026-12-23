package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// clips makes a house with this many real films of a few seconds.
func clips(t *testing.T, n int) (h *house, ffprobe string) {
	t.Helper()
	ff := probe.Find()
	if ff == "" {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatal("ffprobe was not found, and LM_REQUIRE_FFMPEG says it must be")
		}
		t.Skip("ffprobe is not installed here")
	}
	h = newHouse(t, "Films")
	b, err := os.ReadFile(filepath.Join("..", "..", "e2e", "fixtures", "Test Clip.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		h.write(fmt.Sprintf("Films/Film %d (20%02d).mp4", i+1, i+1), b)
	}
	return h, ff
}

func (h *house) inspect(ffprobe, version string) ProbeResult {
	h.t.Helper()
	res, err := Inspect(context.Background(), h.d, ffprobe, version)
	if err != nil {
		h.t.Fatal(err)
	}
	return res
}

// pending is what the page is told: so many to do, so many that cannot be
// read.
func (h *house) pending() string {
	h.t.Helper()
	pending, failed, err := Pending(h.d)
	if err != nil {
		h.t.Fatal(err)
	}
	return fmt.Sprintf("%d to do, %d failed", pending, failed)
}

// A drive that is unplugged for a few seconds while a new library is being
// inspected says nothing about the films on it.
func TestADriveThatDropsOutWhileFilesAreInspected(t *testing.T) {
	h, ff := clips(t, 12)
	h.look()
	var mu sync.Mutex
	asked := map[string]bool{}
	faulty(t, func(p string) error {
		mu.Lock()
		defer mu.Unlock()
		if asked[p] = true; len(asked) > 4 {
			return errors.New("the device is not connected")
		}
		return nil
	})
	res := h.inspect(ff, "v1")
	if res.Failed != 0 || res.Broken != nil || res.Inspected == 0 || res.Inspected > 4 {
		t.Errorf("%+v, want a few inspected and none failed", res)
	}
	if got, want := h.pending(), fmt.Sprintf("%d to do, 0 failed", 12-res.Inspected); got != want {
		t.Errorf("%s, want %s", got, want)
	}
	touch = func(string) error { return nil }
	if again := h.inspect(ff, "v1"); again.Inspected != 12-res.Inspected || h.pending() != "0 to do, 0 failed" {
		t.Errorf("when it is back: %+v, %s", again, h.pending())
	}
}

// Another program has one file open, and does not let anybody read it.
func TestAFileThatCannotBeOpenedNow(t *testing.T) {
	h, ff := clips(t, 3)
	h.look()
	faulty(t, func(p string) error {
		if strings.HasSuffix(p, "Film 2 (2002).mp4") {
			return os.ErrPermission
		}
		return nil
	})
	if res := h.inspect(ff, "v1"); res.Inspected != 2 || res.Failed != 0 || res.PutOff != 1 || h.pending() != "0 to do, 0 failed" {
		t.Errorf("%+v, %s", res, h.pending())
	}
	if res := h.inspect(ff, "v1"); res != (ProbeResult{}) {
		t.Errorf("it is asked for again at once: %+v", res)
	}
	touch = func(string) error { return nil }
	h.later(2 * time.Minute)
	if res := h.inspect(ff, "v1"); res.Inspected != 1 || h.pending() != "0 to do, 0 failed" {
		t.Errorf("two minutes later: %+v, %s", res, h.pending())
	}
}

// later lets time pass for the files that are to be tried again.
func (h *house) later(by time.Duration) {
	h.t.Helper()
	if _, err := h.d.Exec(`UPDATE files SET retry_at=retry_at-? WHERE retry_at>0`, int64(by/time.Second)); err != nil {
		h.t.Fatal(err)
	}
}

// If ffprobe itself does not run (a virus scanner has locked it away, say)
// that is not the fault of a single film.
func TestAnInspectorThatDoesNotWork(t *testing.T) {
	h, ff := clips(t, 5)
	h.look()
	itself, err := os.Executable() // a program, but another one
	if err != nil {
		t.Fatal(err)
	}
	for name, program := range map[string]string{"it is not there": h.path("no such ffprobe"), "it is another program": itself} {
		res := h.inspect(program, "v1")
		if res.Broken == nil || res.Inspected+res.Failed+res.PutOff != 0 || h.pending() != "5 to do, 0 failed" {
			t.Errorf("%s: %+v, %s", name, res, h.pending())
		}
	}
	if res := h.inspect(ff, "v1"); res.Broken != nil || res.Inspected != 5 {
		t.Errorf("when it works again: %+v", res)
	}
}

// A file that really cannot be read is tried again after longer and longer
// times, and at once by another version of the program.
func TestAFileThatNothingCanBeMadeOf(t *testing.T) {
	h, ff := clips(t, 1)
	h.film("Films/Sub/Broken (2005).mkv", "this is not a film")
	h.film("Films/Old failure (2006).mkv", "this neither")
	h.look()
	// What v0.3.1 has stored about a file it could not read.
	h.d.Exec(`UPDATE files SET probed=2, probed_size=size, probed_mtime=mtime WHERE rel_path LIKE 'Old%'`)
	if h.pending() != "2 to do, 1 failed" {
		t.Errorf("at first: %s", h.pending())
	}
	if res := h.inspect(ff, "v1"); res.Inspected != 1 || res.Failed != 2 {
		t.Errorf("%+v, want the old failure tried again as well", res)
	}
	h.remove("Films/Old failure (2006).mkv")
	h.look()
	in := func() time.Duration {
		list, err := BadFiles(h.d, 10)
		if err != nil || len(list) != 1 || list[0].Folder != "Films" || list[0].Path != "Sub/Broken (2005).mkv" {
			t.Fatalf("the files that cannot be read: %+v %v", list, err)
		}
		return time.Until(time.Unix(list[0].Again, 0)).Round(time.Minute)
	}
	for _, want := range []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour, 72 * time.Hour, 168 * time.Hour, 720 * time.Hour, 720 * time.Hour} {
		if got := in(); got != want {
			t.Errorf("it is tried again in %v, want %v", got, want)
		}
		if res := h.inspect(ff, "v1"); res != (ProbeResult{}) {
			t.Errorf("before that time: %+v", res)
		}
		h.later(want + time.Minute)
		if res := h.inspect(ff, "v1"); res.Failed != 1 || res.Inspected != 0 {
			t.Errorf("after that time: %+v", res)
		}
	}
	if res := h.inspect(ff, "v2"); res.Failed != 1 {
		t.Errorf("by a new version: %+v", res)
	}
	if res := h.inspect(ff, "v2"); res != (ProbeResult{}) {
		t.Errorf("by the same version once more: %+v", res)
	}
	if h.pending() != "0 to do, 1 failed" {
		t.Error(h.pending())
	}
	// A good copy is put in its place.
	h.copy("Films/Film 1 (2001).mp4", "Films/Sub/Broken (2005).mkv", false)
	h.look()
	if res := h.inspect(ff, "v2"); res.Inspected != 1 || h.pending() != "0 to do, 0 failed" {
		t.Errorf("a good copy: %+v, %s", res, h.pending())
	}
	if list, err := BadFiles(h.d, 10); err != nil || len(list) != 0 || list == nil {
		t.Errorf("%v %v, want an empty list", list, err)
	}
	if n := count(t, h.d, `SELECT max(tries) FROM files WHERE missing=0`); n != 0 {
		t.Errorf("the failures are still counted: %d", n)
	}
}

// A drive that hangs in the middle of a file.
func TestADriveThatHangsWhileFilesAreInspected(t *testing.T) {
	h, ff := clips(t, 6)
	h.look()
	old := inspectPatience
	inspectPatience = 500 * time.Millisecond
	defer func() { inspectPatience = old }()
	released := make(chan struct{})
	faulty(t, func(p string) error {
		if strings.HasSuffix(p, "Film 3 (2003).mp4") {
			<-released
		}
		return nil
	})
	began := time.Now()
	res := h.inspect(ff, "v1")
	if res.Failed != 0 || res.Broken != nil || res.Inspected == 6 {
		t.Errorf("%+v", res)
	}
	if took := time.Since(began); took > 30*time.Second {
		t.Errorf("it took %v", took)
	}
	close(released)
	inspectPatience = old // on a busy machine a file takes longer than that
	for range 200 {
		touch = func(string) error { return nil }
		if h.inspect(ff, "v1"); h.pending() == "0 to do, 0 failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if h.pending() != "0 to do, 0 failed" {
		t.Errorf("when it has answered: %s", h.pending())
	}
}

// After the update that brought them, the fingerprints of all files are
// taken once more. A film that turns up meanwhile does not wait until that
// is over.
func TestTakingFingerprintsGivesWay(t *testing.T) {
	was := printRest
	printRest = 0
	defer func() { printRest = was }()
	h := newHouse(t, "Films")
	h.prints = false
	for i := range 250 {
		h.film(fmt.Sprintf("Films/Film %d (2001).mkv", i), fmt.Sprint("content ", i))
	}
	h.look()
	taken := func(enough func() bool) int {
		t.Helper()
		if err := PrintPending(context.Background(), h.d, enough); err != nil {
			t.Fatal(err)
		}
		return count(t, h.d, `SELECT count(*) FROM files WHERE print_size=size AND print_mtime=mtime AND fingerprint<>''`)
	}
	if n := taken(func() bool { return true }); n < 100 || n > 200 {
		t.Errorf("%d were taken before it gave way, want about 100", n)
	}
	if n := taken(never); n != 250 {
		t.Errorf("%d were taken in the end, want all 250", n)
	}
}
