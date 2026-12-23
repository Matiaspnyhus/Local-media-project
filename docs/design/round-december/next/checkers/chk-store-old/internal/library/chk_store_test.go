package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

const media = "/tmp/claude-0/s/468649698126/scratchpad/chk-store/media/"

func TestChkRenumberedWhileInspected(t *testing.T) {
	ff := probe.Find()
	d := open(t)
	root := t.TempDir()
	id, err := Add(d, root)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"clip2.mp4", "clip5.mp4", "clip8.mp4"} {
		b, _ := os.ReadFile(media + n)
		p := filepath.Join(root, fmt.Sprintf("Show S01E0%d.mp4", i+1))
		os.WriteFile(p, b, 0o644)
		at := time.Now().Add(-time.Duration(100+i) * time.Hour)
		os.Chtimes(p, at, at)
	}
	Scan(d, id)
	// An inspector that is a little slower than usual: before it reads the
	// first file, the owner has renumbered the episodes.
	sh := filepath.Join(t.TempDir(), "ffprobe")
	os.WriteFile(sh, []byte(fmt.Sprintf(`#!/bin/sh
if mkdir %[1]s/once 2>/dev/null; then for i in 3 2 1; do mv "%[1]s/Show S01E0$i.mp4" "%[1]s/Show S01E0$((i+1)).mp4"; done; touch %[1]s/once/done; fi
while [ ! -e %[1]s/once/done ]; do sleep 0.05; done
exec %[2]s "$@"
`, root, ff)), 0o755)
	res, err := ProbePending(context.Background(), d, sh)
	t.Logf("%+v %v", res, err)
	for i := 0; i < 3; i++ {
		Scan(d, id)
		ProbePending(context.Background(), d, ff)
	}
	for i, want := range []int{0, 0, 2000, 5000, 8000} {
		if want == 0 {
			continue
		}
		var got, probed int
		d.QueryRow(`SELECT duration_ms, probed FROM files WHERE rel_path=?`, fmt.Sprintf("Show S01E0%d.mp4", i)).Scan(&got, &probed)
		t.Logf("episode %d: probed=%d %d ms, is %d", i, probed, got, want)
		if got/1000 != want/1000 {
			t.Errorf("episode %d is said to be %d ms long, and is %d", i, got, want)
		}
	}
}
