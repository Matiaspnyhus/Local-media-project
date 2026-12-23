package hwprobe

import (
	"context"
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestZZQuitter is a program that is closed in the ordinary way in the middle of
// a test: it cancels the test with ErrClosing, and either waits for Run to come
// back or does not.
func TestZZQuitter(t *testing.T) {
	dir := os.Getenv("LM_ZZ_QUIT")
	if dir == "" {
		t.Skip("only for being closed")
	}
	exe, _ := os.Executable()
	after, _ := strconv.Atoi(os.Getenv("LM_ZZ_AFTER"))
	set, _ := json.Marshal(standIn{How: "pretend", Log: filepath.Join(dir, "commands")})
	os.Setenv(standInVar, string(set))
	ctx, cancel := context.WithCancelCause(context.Background())
	back := make(chan bool)
	go func() {
		runTest(ctx, Options{FFmpeg: exe, FFprobe: exe, WorkDir: filepath.Join(dir, "work"), Dir: filepath.Join(dir, "reports"), App: "v0"}, quickBench())
		close(back)
	}()
	time.Sleep(time.Duration(after) * time.Millisecond)
	cancel(ErrClosing)
	if os.Getenv("LM_ZZ_WAIT") != "" {
		<-back
	}
	os.Exit(0)
}

func TestZZClosedInTheOrdinaryWay(t *testing.T) {
	exe, _ := os.Executable()
	for _, wait := range []string{"", "yes"} {
		said := map[string]int{}
		for i := 0; i < 12; i++ {
			dir := t.TempDir()
			cmd := exec.Command(exe, "-test.run=TestZZQuitter$", "-test.count=1")
			cmd.Env = append(os.Environ(), "LM_ZZ_QUIT="+dir, "LM_ZZ_WAIT="+wait, "LM_ZZ_AFTER="+strconv.Itoa(900+rand.Intn(3500)))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			if err := Recover(filepath.Join(dir, "reports")); err != nil {
				t.Error(err)
			}
			r, err := Latest(filepath.Join(dir, "reports"))
			if r == nil {
				said["no report"]++
				t.Log(err)
				continue
			}
			v := Judge(r)
			said["state "+r.State+", cause \""+r.Cause+"\", down with \""+v.DownWith+"\""]++
		}
		t.Logf("waited for Run: %q", wait)
		for s, n := range said {
			t.Logf("   %2d  %s", n, s)
		}
	}
}
