package hls

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// What a program uses of the PC is read on each system in a way of its own.
// Here this test program is asked about itself.
func TestWhatAProgramUses(t *testing.T) {
	before, err := used(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if before.memory < 1<<20 || before.memory > 8<<30 {
		t.Errorf("this program is said to take up %d bytes of memory", before.memory)
	}
	const mb = 1 << 20
	held := make([]byte, 64*mb)
	for i := range held {
		held[i] = byte(i) // memory that is only asked for is not taken up everywhere
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, held[:16*mb], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(file); err != nil {
		t.Fatal(err)
	}
	var now usage
	sum := 0
	if !eventually(func() bool {
		for i := 0; i < 20*mb; i++ {
			sum += rand.Int()
		}
		now, err = used(os.Getpid())
		return err == nil && now.processor >= before.processor+300*time.Millisecond
	}) {
		t.Errorf("the processor was at work for this program for %v, and for %v before it had worked (%v)", now.processor, before.processor, err)
	}
	if more := now.memory - before.memory; more < 32*mb || more > 1024*mb {
		t.Errorf("with 64 MB more in use, this program is said to take up %d MB more", more/mb)
	}
	if more := now.read - before.read; before.read != -1 && (more < 16*mb || more > 1024*mb) {
		t.Errorf("having read 16 MB, this program is said to have read %d bytes", more)
	}
	if held[len(held)-1] == 1 && sum == 1 {
		t.Log("what was made is used")
	}
	// One that is not there: its number is above any that a system gives.
	if u, err := used(1<<31 - 4); err == nil {
		t.Errorf("a program that is not there is said to use %+v", u)
	}
}
