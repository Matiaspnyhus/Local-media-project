package hls

import (
	"context"
	"os/exec"
	"testing"
)

func TestChkShortLength(t *testing.T) {
	ff, _ := exec.LookPath("ffprobe")
	p := "/tmp/claude-0/s/468649698126/scratchpad/chk-store/media/clip8.mp4"
	for _, ms := range []int64{8000, 5000, 2000} {
		g, err := FindCuts(context.Background(), ff, p, ms)
		t.Logf("the library says %d ms: the player is offered %d ms (%v)", ms, g.EndMs-g.StartMs, err)
	}
}
