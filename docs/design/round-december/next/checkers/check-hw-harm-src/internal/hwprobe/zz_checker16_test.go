package hwprobe

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Something, such as a virus scanner, holds the converter's file while it is to
// be started. (Here another process has a lease on it: whoever wants to start
// the file waits until the lease is given back, for 45 seconds at most.)
func TestZZHeldStart(t *testing.T) {
	true_, err := exec.LookPath("true")
	if err != nil {
		t.Skip(err)
	}
	b, _ := os.ReadFile(true_)
	exe := filepath.Join(t.TempDir(), "converter")
	if err := os.WriteFile(exe, b, 0o700); err != nil {
		t.Fatal(err)
	}
	holder := exec.Command("python3", "-c", `
import fcntl, os, signal, sys, time
signal.signal(signal.SIGIO, signal.SIG_IGN)
fd = os.open(sys.argv[1], os.O_RDONLY)
fcntl.fcntl(fd, fcntl.F_SETLEASE, fcntl.F_WRLCK)
print("held", flush=True)
time.sleep(120)`, exe)
	out, _ := holder.StdoutPipe()
	holder.Stderr = os.Stderr
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { holder.Process.Kill(); holder.Wait() }()
	out.Read(make([]byte, 16))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	began := time.Now()
	e := quickBench().process(ctx, t.TempDir(), proc{exe: exe, whole: 3 * time.Second})
	t.Logf("its limit was 3 s, the test was cancelled after 5 s, and it came back after %v: %s", time.Since(began).Round(time.Millisecond), e.how)
}
