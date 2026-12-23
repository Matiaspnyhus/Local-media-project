package hwprobe

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestZZLiveVictim runs the real test, with nothing changed about it.
func TestZZLiveVictim(t *testing.T) {
	dir := os.Getenv("LM_ZZ_LIVE")
	if dir == "" {
		t.Skip("only for being frozen")
	}
	ffmpeg, ffprobe := tools(t)
	r, err := Run(context.Background(), Options{FFmpeg: ffmpeg, FFprobe: ffprobe, WorkDir: filepath.Join(dir, "work"), Dir: filepath.Join(dir, "reports"), App: "v0", Progress: func(p Progress) {
		t.Logf("%s step %d of %d", p.Stage, p.Step, p.Steps)
	}})
	if err != nil {
		t.Fatal(err)
	}
	short(t, r)
	b, _ := json.Marshal(r.NotKnown)
	t.Logf("not known: %s, took %d ms", b, r.TookMs)
}

// TestZZFrozen stops the whole program and its converter for a minute in the
// middle of a command, as a PC does that sleeps. Go's clock goes on meanwhile,
// as it does on Windows.
func TestZZFrozen(t *testing.T) {
	want := os.Getenv("LM_ZZ_FREEZE") // a part of the command
	if want == "" {
		t.Skip("takes minutes")
	}
	long, _ := time.ParseDuration(os.Getenv("LM_ZZ_FOR"))
	exe, _ := os.Executable()
	dir := t.TempDir()
	cmd := exec.Command(exe, "-test.run=TestZZLiveVictim$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), "LM_ZZ_LIVE="+dir)
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	over := make(chan error, 1)
	go func() { over <- cmd.Wait() }()
	frozen := false
	for !frozen {
		select {
		case <-over:
			t.Fatalf("it ended before:\n%s", out.String())
		case <-time.After(50 * time.Millisecond):
		}
		for _, p := range inFolder(filepath.Join(dir, "work")) {
			b, _ := os.ReadFile("/proc/" + p + "/cmdline")
			if strings.Contains(strings.ReplaceAll(string(b), "\x00", " "), want) {
				time.Sleep(500 * time.Millisecond)
				n, _ := strconv.Atoi(p)
				syscall.Kill(cmd.Process.Pid, syscall.SIGSTOP)
				if syscall.Kill(n, syscall.SIGSTOP) != nil {
					syscall.Kill(cmd.Process.Pid, syscall.SIGCONT)
					t.Log("it was gone already; waiting for the next")
					break
				}
				t.Logf("asleep in the middle of: %s", strings.ReplaceAll(string(b), "\x00", " ")[:120])
				time.Sleep(long)
				syscall.Kill(n, syscall.SIGCONT)
				syscall.Kill(cmd.Process.Pid, syscall.SIGCONT)
				frozen = true
				break
			}
		}
	}
	if err := <-over; err != nil {
		t.Error(err)
	}
	t.Logf("\n%s", out.String())
}
