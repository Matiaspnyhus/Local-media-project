package server

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// Many looks and many changes at once: all must come to an end, and none is
// lost. After the last change the looks must be able to finish.
func TestLCManyLooksManyChanges(t *testing.T) {
	e, _ := showEnv(t)
	was := look
	t.Cleanup(func() { look = was })
	var begun, finished atomic.Int32
	look = func(ctx context.Context, d *sql.DB, id string) (library.ScanResult, error) {
		begun.Add(1)
		select {
		case <-ctx.Done():
			return library.ScanResult{}, ctx.Err()
		case <-time.After(400 * time.Millisecond):
			finished.Add(1)
			return library.ScanResult{}, nil
		}
	}
	var all sync.WaitGroup
	for range 5 {
		all.Add(1)
		go func() { defer all.Done(); e.s.ScanAll() }()
	}
	time.Sleep(50 * time.Millisecond)
	var longest atomic.Int64
	for i := range 12 {
		all.Add(1)
		go func() {
			defer all.Done()
			time.Sleep(time.Duration(i) * 130 * time.Millisecond)
			start := time.Now()
			if err := e.s.changing(func() {}); err != nil {
				t.Error(err)
			}
			if d := int64(time.Since(start)); d > longest.Load() {
				longest.Store(d)
			}
		}()
	}
	done := make(chan struct{})
	go func() { all.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(40 * time.Second):
		t.Fatal("it does not come to an end")
	}
	t.Logf("looks begun %d, finished %d; the longest wait for a change %v", begun.Load(), finished.Load(), time.Duration(longest.Load()))
	time.Sleep(200 * time.Millisecond)
	// Nobody is left who tells looks to give way.
	before := begun.Load()
	e.s.ScanAll()
	if n := begun.Load() - before; n != 1 {
		t.Errorf("a look after all that began %d times", n)
	}
}

// The program is closed while a change waits.
func TestLCClosingWhileAChangeWaits(t *testing.T) {
	e := newEnv(t)
	hold := make(chan struct{})
	started := make(chan struct{})
	go e.s.looking(func(ctx context.Context) error { close(started); <-hold; return nil }) // one that does not give way
	<-started
	res := make(chan error, 1)
	go func() { res <- e.s.changing(func() {}) }()
	select {
	case <-res:
		t.Fatal("it went through")
	case <-time.After(300 * time.Millisecond):
	}
	go e.s.Close()
	select {
	case err := <-res:
		t.Log("the change was told:", err)
	case <-time.After(5 * time.Second):
		t.Error("the change waits for ever")
	}
	close(hold)
}
