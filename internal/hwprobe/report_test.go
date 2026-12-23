package hwprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func filesIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	all, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		names = append(names, f.Name())
	}
	return names
}

func TestFourReportsAreKept(t *testing.T) {
	dir := t.TempDir()
	if r, err := Latest(dir); r != nil || err != nil {
		t.Errorf("where there is no report: %v, %v", r, err)
	}
	if b, err := Bundle(dir); err != nil || strings.TrimSpace(string(b)) != "[]" {
		t.Errorf("the download without a report is %q, %v", b, err)
	}
	if err := Recover(dir); err != nil {
		t.Errorf("nothing to recover: %v", err)
	}
	for i := 1; i <= 6; i++ {
		r := &Report{Version: Version, State: stateRunning, App: fmt.Sprint(i)}
		if err := begin(dir, r); err != nil {
			t.Fatal(err)
		}
		r.State = stateFinished
		if err := write(dir, r); err != nil {
			t.Fatal(err)
		}
		if last, err := Latest(dir); err != nil || last.App != fmt.Sprint(i) || last.State != stateFinished {
			t.Errorf("after test %d the newest is %+v, %v", i, last, err)
		}
	}
	if got := filesIn(t, dir); !slices.Equal(got, []string{"hardware-report-1.json", "hardware-report-2.json", "hardware-report-3.json", "hardware-report.json"}) {
		t.Errorf("the folder holds %q", got)
	}
	b, err := Bundle(dir)
	var all []Report
	if err != nil || json.Unmarshal(b, &all) != nil {
		t.Fatalf("the download cannot be read: %v", err)
	}
	var apps []string
	for _, r := range all {
		apps = append(apps, r.App)
	}
	if !slices.Equal(apps, []string{"6", "5", "4", "3"}) {
		t.Errorf("the download has the tests %q", apps)
	}

	// One that cannot be read does not hide the others.
	os.WriteFile(filepath.Join(dir, reportNames[0]), []byte(`{"version": 1, "sta`), 0o600)
	if r, err := Latest(dir); err != nil || r == nil || r.App != "5" {
		t.Errorf("with a broken newest report: %v, %v", r, err)
	}
	if err := Recover(dir); err == nil {
		t.Error("nobody was told that the newest report cannot be read")
	}
	if err := begin(dir, &Report{App: "7"}); err != nil {
		t.Errorf("a broken report stands in the way of the next test: %v", err)
	}
}

// What the file holds is told to the owner in a sentence beside the download. A
// new name at the top means that the sentence may have to change: it is in the
// document, section 4.
func TestTopOfTheReport(t *testing.T) {
	var names []string
	for f := range reflect.TypeFor[Report]().Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		names = append(names, name)
	}
	want := []string{"version", "app", "state", "cause", "started", "tookMs", "sinceLastTestSec", "inFlight", "pc", "nvidiaSmi", "converter", "films", "runs", "comparisons",
		"decoding", "notTried", "notKnown", "privateWordsNotSearchable"}
	if !slices.Equal(names, want) {
		t.Errorf("the report holds %q: look at the sentence beside the download, then change this list", names)
	}
}

func TestReportStaysSmall(t *testing.T) {
	r := &Report{Version: Version, State: stateFinished}
	line := strings.Repeat("a driver with much to say ", 10)
	for i := range 80 {
		e := &Entry{ID: fmt.Sprintf("run-%d", i), Ended: endedOK}
		for n := range 12 {
			e.Said = append(e.Said, fmt.Sprint(n, line))
		}
		if i%2 == 0 {
			e.Ended = endedFailed
		}
		r.Runs = append(r.Runs, e)
	}
	b, err := r.encode()
	if err != nil || len(b) > maxReport {
		t.Fatalf("%d bytes, %v", len(b), err)
	}
	whole := len(b)
	for _, e := range r.Runs { // now far too much, the good runs alone more than all may take
		n := 200
		if e.Ended == endedFailed {
			n = 20
		}
		for len(e.Said) < n {
			e.Said = append(e.Said, fmt.Sprint(len(e.Said), line))
		}
	}
	b, err = r.encode()
	if err != nil || len(b) > maxReport || len(b) < whole/2 {
		t.Fatalf("%d bytes of far too much, %v", len(b), err)
	}
	var back Report
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	for i, e := range back.Runs {
		if e.Ended == endedFailed && len(e.Said) != 20 || e.Ended == endedOK && len(e.Said) != 0 {
			t.Errorf("of run %d, which ended as %s, %d lines are left", i, e.Ended, len(e.Said))
			break
		}
	}
	if len(r.Runs[1].Said) != 200 {
		t.Error("the report in memory was changed for the disk")
	}
	for _, e := range r.Runs { // and more than fits even without the good ones
		e.Ended = endedFailed
	}
	if b, err = r.encode(); err != nil || len(b) > maxReport {
		t.Errorf("%d bytes of failures alone, %v", len(b), err)
	}
}

// A report has to be on the disk while a card is being opened, with the name of
// the run in it. Here a program runs the test and is killed in the middle of
// one, as if the PC had gone down with it.
func TestProgramGoesDown(t *testing.T) {
	dir := t.TempDir()
	o := standIn{How: "victim", Dir: dir}
	exe := o.use(t)
	cmd := exec.Command(exe)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() { cmd.Wait(); close(gone) }()
	defer func() { cmd.Process.Kill(); <-gone }()

	reports := filepath.Join(dir, "reports")
	for began := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "in-flight")); err == nil {
			break
		}
		select {
		case <-gone:
			t.Fatal("the program ended by itself")
		default:
		}
		if time.Since(began) > time.Minute {
			t.Fatal("the run that never ends was not reached")
		}
	}
	cmd.Process.Kill()
	<-gone
	os.Remove(filepath.Join(dir, "in-flight")) // so that what it had started ends too

	before, err := Latest(reports)
	if err != nil || before == nil || before.State != stateRunning || before.InFlight == nil {
		t.Fatalf("what is left on the disk: %+v, %v", before, err)
	}
	if err := Recover(reports); err != nil {
		t.Fatal(err)
	}
	r, err := Latest(reports)
	if err != nil {
		t.Fatal(err)
	}
	last := r.Runs[len(r.Runs)-1]
	if r.State != stateWentDown || r.InFlight != nil || last.ID != "nvidia-full/sdr/whole" || last.Ended != wentDown || len(last.Args) == 0 || last.Started.IsZero() {
		t.Errorf("after the recovery: %s, last run %+v", r.State, last)
	}
	v := Judge(r)
	if v.DownWith != nvidia || v.Vendors[nvidia].Word != wordWentDown || v.Vendors[intel].Word == wordWentDown || v.State != stateWentDown {
		t.Errorf("the judgement: %+v", v)
	}
	// A second start changes nothing more.
	if err := Recover(reports); err != nil {
		t.Fatal(err)
	}
	if again, _ := Latest(reports); !reflect.DeepEqual(again, r) {
		t.Error("the second recovery changed the report")
	}
	// The films are still there, and the program's next start takes them away
	// without touching anything else.
	work := filepath.Join(dir, "work")
	os.WriteFile(filepath.Join(work, "not-ours.mkv"), []byte("x"), 0o600)
	if len(filesIn(t, work)) < 2 {
		t.Error("the program that was killed left no film; the test shows nothing")
	}
	Sweep(work)
	if got := filesIn(t, work); !slices.Equal(got, []string{"not-ours.mkv"}) {
		t.Errorf("after sweeping there is %q", got)
	}
}

// victim is the program that is killed. It runs the test with a converter that
// never comes back from the first run in which the card does everything.
func victim(s standIn) {
	exe, _ := os.Executable()
	mark := filepath.Join(s.Dir, "in-flight")
	b, _ := json.Marshal(standIn{How: "pretend", Rules: []answer{{Has: []string{"level+verbose", "scale_cuda", "-i sdr.mkv"}, Hang: true, Touch: mark}}})
	os.Setenv(standInVar, string(b))
	bench := quickBench()
	bench.look = func() (PC, []string) { return PC{}, nil }
	runTest(context.Background(), Options{FFmpeg: exe, FFprobe: exe, WorkDir: filepath.Join(s.Dir, "work"), Dir: filepath.Join(s.Dir, "reports"), App: "v0.0.0-test"}, bench)
}

// With nothing on a card at the moment the program goes down, nobody is blamed.
func TestProgramGoesDownBetweenRuns(t *testing.T) {
	dir := t.TempDir()
	r := &Report{Version: Version, State: stateRunning, Runs: []*Entry{{ID: "nvidia-encode/open", Ended: endedOK}}}
	if err := begin(dir, r); err != nil {
		t.Fatal(err)
	}
	if err := Recover(dir); err != nil {
		t.Fatal(err)
	}
	r, _ = Latest(dir)
	v := Judge(r)
	if r.State != stateWentDown || len(r.Runs) != 1 || v.DownWith != "" || v.Vendors[nvidia].Word != wordNotFinished {
		t.Errorf("%s, %d runs, %+v", r.State, len(r.Runs), v)
	}
}

// When the report cannot be written there is no use in a run that opens a card:
// what it finds out would be lost, and a crash could not be explained.
func TestReportCannotBeWritten(t *testing.T) {
	exe := standIn{How: "pretend"}.use(t)
	o := options(t, exe, exe)
	b := quickBench()
	// A folder in the place of the file: nothing can be put there. It comes after
	// the first report was written, and before the card is opened.
	b.look = func() (PC, []string) {
		os.Remove(filepath.Join(o.Dir, reportNames[0]))
		if err := os.MkdirAll(filepath.Join(o.Dir, reportNames[0], "in the way"), 0o700); err != nil {
			t.Error(err)
		}
		return PC{}, nil
	}
	began := time.Now()
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 30*time.Second {
		t.Errorf("it took %v to give up", took)
	}
	v := Judge(r)
	if r.State != stateUnwritten || len(r.Runs) != 0 || !slices.Contains(v.Notes, "could-not-write") || v.Vendors[nvidia].Word != wordNothingYet {
		t.Errorf("%s, %d runs, %+v", r.State, len(r.Runs), v)
	}
	for _, n := range r.NotTried {
		if n.Why != notWritten {
			t.Errorf("%s was not tried: %s", n.ID, n.Why)
		}
	}
	if left := filesIn(t, o.WorkDir); len(left) != 0 {
		t.Errorf("left behind: %q", left)
	}

	// And when not even the first can be written, there is no test.
	o = options(t, exe, exe)
	os.MkdirAll(filepath.Join(o.Dir, newName, "in the way"), 0o700)
	if r, err := runTest(context.Background(), o, quickBench()); r != nil || err == nil {
		t.Errorf("a report nobody can write: %v, %v", r, err)
	}
	o = options(t, exe, exe)
	os.MkdirAll(filepath.Dir(o.WorkDir), 0o700)
	os.WriteFile(o.WorkDir, nil, 0o600)
	if r, err := runTest(context.Background(), o, quickBench()); r != nil || err == nil {
		t.Errorf("a folder nobody can make: %v, %v", r, err)
	}
}
