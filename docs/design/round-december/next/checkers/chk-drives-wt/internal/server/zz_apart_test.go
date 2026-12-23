//go:build !windows

package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// While an "add" waits for another library folder's dead drive, can the owner at least take that folder out?
func TestZZTakingOutTheDeadFolderMeanwhile(t *testing.T) {
	script := os.Getenv("ZZ_HANGFS")
	if script == "" {
		t.Skip("needs the hanging mount")
	}
	e := newEnv(t)
	c := e.setup()
	dead, more := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dead, "Far Away (2001).mkv"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(more, "Paper Boats (2018).mkv"), []byte("y"), 0o644)
	e.must("add", e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": dead}))
	var id string
	for _, l := range e.folders(c).Libraries {
		if filepath.Base(l.Path) == filepath.Base(dead) {
			id = l.ID
		}
	}
	h := exec.Command("python3", script, dead, filepath.Join(t.TempDir(), "pid"), "killable")
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	began := time.Now()
	add, out := make(chan int, 1), make(chan int, 1)
	go func() { add <- e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": more}).Code }()
	time.Sleep(time.Second)
	go func() { out <- e.do("DELETE", "/api/libraries/"+id, remote, c, nil).Code }()
	for _, w := range []struct {
		what string
		c    chan int
	}{{"taking the dead folder out", out}, {"adding the other folder", add}} {
		select {
		case code := <-w.c:
			t.Logf("%s: %d after %.1f s", w.what, code, time.Since(began).Seconds())
		case <-time.After(40 * time.Second):
			t.Errorf("%s: no answer after %.0f s", w.what, time.Since(began).Seconds())
		}
	}
	h.Process.Kill()
	h.Wait()
	exec.Command("umount", "-l", dead).Run()
	t.Logf("the drive is back: the add answers %d", <-add)
}
