package main

import (
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/update"
)

// A program that has just gone back from v1.1.0 to v1.0.0: does it put
// v1.1.0 in again by itself?
func TestJudgeGoneBack(t *testing.T) {
	for _, result := range []string{"undone", "failed"} {
		t.Run(result, func(t *testing.T) {
			q := startQuiet(t, func(install string, pkg []byte) {})
			_ = q
		})
	}
}

func TestJudgeUndone(t *testing.T) { judge(t, "undone") }
func TestJudgeFailed(t *testing.T) { judge(t, "failed") }

func judge(t *testing.T, result string) {
	var q *quiet
	q = startQuietWith(t, result)
	q.letDownloadFinish()
	select {
	case err := <-q.stopped:
		q.stopped <- err
		t.Logf("after %q: the program stopped by itself, next version lined up: %v, record %+v", result, q.app.next != nil, update.ReadState(q.data).Result)
	case <-time.After(6 * time.Second):
		t.Logf("after %q: still running after 6 s, status %+v", result, q.status())
	}
}
