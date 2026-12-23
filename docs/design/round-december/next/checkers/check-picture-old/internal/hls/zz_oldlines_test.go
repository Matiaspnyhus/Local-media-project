package hls

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// TestZZOldConvertLines is TestZZOldConvert at LM_LINES lines.
func TestZZOldConvertLines(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	lines, _ := strconv.Atoi(os.Getenv("LM_LINES"))
	ffmpeg, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		name := film[strings.LastIndex(film, "/")+1:]
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Logf("%s: facts: %v", name, err)
			continue
		}
		g, c := facts.Lattice()
		c.W, c.H = facts.Size(lines)
		c.Preset, c.MaxRateK = VeryFast, 10000
		cmd := exec.Command(ffmpeg, args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, 0, 8, 60)...)
		var out, said bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &said
		err = cmd.Run()
		os.WriteFile(os.Getenv("LM_OUT")+"/"+name+os.Getenv("LM_SUFFIX"), out.Bytes(), 0o600)
		t.Logf("OLDCONV %s: %d bytes (%v) %dx%d %.300s", name, out.Len(), err, c.W, c.H, said.String())
	}
}
