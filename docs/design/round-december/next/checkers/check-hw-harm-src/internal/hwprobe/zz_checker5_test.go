package hwprobe

import (
	"context"
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestZZVictim is a program that runs a test, for being killed.
func TestZZVictim(t *testing.T) {
	dir := os.Getenv("LM_ZZ_VICTIM")
	if dir == "" {
		t.Skip("only for being killed")
	}
	exe, _ := os.Executable()
	b := quickBench()
	o := Options{FFmpeg: exe, FFprobe: exe, WorkDir: filepath.Join(dir, "work"), Dir: filepath.Join(dir, "reports"), App: "v0"}
	s := standIn{How: "pretend", Log: filepath.Join(dir, "commands"), Reports: o.Dir}
	if real := os.Getenv("LM_ZZ_REAL"); real != "" {
		b = twinBench()
		o.FFprobe = os.Getenv("LM_ZZ_PROBE")
		s.How, s.Real = "twin", real
	}
	set, _ := json.Marshal(s)
	os.Setenv(standInVar, string(set))
	if _, err := runTest(context.Background(), o, b); err != nil {
		t.Fatal(err)
	}
}

// inFolder lists the processes that run in a folder.
func inFolder(dir string) (pids []string) {
	all, _ := os.ReadDir("/proc")
	for _, p := range all {
		if _, err := strconv.Atoi(p.Name()); err != nil {
			continue
		}
		if at, err := os.Readlink("/proc/" + p.Name() + "/cwd"); err == nil && strings.HasPrefix(at, dir) {
			b, _ := os.ReadFile("/proc/" + p.Name() + "/stat")
			if i := strings.LastIndex(string(b), ")"); i > 0 && !strings.HasPrefix(string(b[i:]), ") Z") {
				pids = append(pids, p.Name())
			}
		}
	}
	return pids
}

func TestZZKilledAnywhere(t *testing.T) {
	exe, _ := os.Executable()
	most, long := 60*time.Second, 6500
	env := []string{}
	if os.Getenv("LM_ZZ_REAL") != "" {
		most, long = 150*time.Second, 60000
	}
	ends, worst := map[string]int{}, time.Duration(0)
	n := 0
	for began := time.Now(); time.Since(began) < most; {
		n++
		dir := t.TempDir()
		cmd := exec.Command(exe, "-test.run=TestZZVictim$", "-test.count=1")
		cmd.Env = append(append(os.Environ(), env...), "LM_ZZ_VICTIM="+dir)
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		at := time.Duration(rand.Intn(long)) * time.Millisecond
		over := make(chan error, 1)
		go func() { over <- cmd.Wait() }()
		select {
		case <-over:
			ends["done before"]++
			continue
		case <-time.After(at):
		}
		cmd.Process.Kill()
		killed := time.Now()
		<-over
		// Which of its processes are still there, and for how long?
		left := inFolder(filepath.Join(dir, "work"))
		for len(inFolder(filepath.Join(dir, "work"))) > 0 && time.Since(killed) < 100*time.Second {
			time.Sleep(20 * time.Millisecond)
		}
		if gone := time.Since(killed); gone > worst {
			worst = gone
		}
		if p := inFolder(filepath.Join(dir, "work")); len(p) > 0 {
			t.Errorf("killed after %v: still running after 100 s: %v", at, p)
		}
		log, _ := os.ReadFile(filepath.Join(dir, "commands"))
		lines := strings.Split(strings.TrimSpace(string(log)), "\n")
		last := lines[len(lines)-1]
		before, err := Latest(filepath.Join(dir, "reports"))
		if err != nil {
			t.Errorf("killed after %v: %v", at, err)
			continue
		}
		if before == nil {
			ends["no report yet"]++
			continue
		}
		// A card's command that was running has to be named.
		marker := "nothing in flight"
		if before.InFlight != nil {
			marker = "in flight"
		}
		if _, said, on := strings.Cut(last, inFlight); on && len(left) > 0 {
			if before.InFlight == nil || before.InFlight.ID != said {
				t.Errorf("killed after %v: the last command was for %s, and the report says %+v", at, said, before.InFlight)
			}
		}
		if err := Recover(filepath.Join(dir, "reports")); err != nil {
			t.Errorf("killed after %v: Recover: %v", at, err)
		}
		Sweep(filepath.Join(dir, "work"))
		if f := filesIn(t, filepath.Join(dir, "work")); len(f) > 0 {
			t.Errorf("killed after %v: files are left: %q", at, f)
		}
		after, err := Latest(filepath.Join(dir, "reports"))
		if err != nil || after.State != stateWentDown || after.InFlight != nil {
			t.Errorf("killed after %v: after Recover: %+v %v", at, after, err)
			continue
		}
		v := Judge(after)
		if before.InFlight != nil && (v.DownWith != before.InFlight.Vendor) {
			t.Errorf("killed after %v: in flight %+v, and Judge says %q", at, before.InFlight, v.DownWith)
		}
		ends[marker+": nvidia "+v.Vendors[nvidia].Word+", intel "+v.Vendors[intel].Word+", down with "+v.DownWith]++
		if len(left) > 0 {
			ends["had a process running"]++
		}
	}
	t.Logf("%d times killed; the longest a process of it was there afterwards: %v", n, worst)
	for w, k := range ends {
		t.Logf("  %3d  %s", k, w)
	}
}
