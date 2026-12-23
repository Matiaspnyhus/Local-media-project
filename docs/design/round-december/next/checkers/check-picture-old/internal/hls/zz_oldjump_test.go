package hls

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestZZOldJumps holds every jump of the version before against playing through.
func TestZZOldJumps(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
	run := func(a []string) (map[int64]string, int64) {
		at := slices.Index(a, "-vf")
		b := append([]string(nil), a[:at+2]...)
		if k := slices.Index(b, "-readrate"); k >= 0 {
			b = slices.Delete(b, k, k+4)
		}
		b = append(b, "-copyts", "-fps_mode", "vfr", "-f", "framemd5", "-")
		cmd := exec.Command(ffmpeg, b...)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Run()
		m, last := map[int64]string{}, int64(-1)
		for _, line := range strings.Split(out.String(), "\n") {
			p := strings.Split(line, ",")
			if strings.HasPrefix(line, "#") || len(p) < 6 {
				continue
			}
			pts, _ := strconv.ParseInt(strings.TrimSpace(p[2]), 10, 64)
			m[pts], last = strings.TrimSpace(p[5]), pts
		}
		return m, last
	}
	for _, film := range strings.Split(src, ":") {
		name := film[strings.LastIndex(film, "/")+1:]
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Logf("%s: facts: %v", name, err)
			continue
		}
		g, c := facts.Lattice()
		c.W, c.H = facts.Size(1080)
		c.Preset, c.MaxRateK = VeryFast, 10000
		spec := Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}
		whole, last := run(args(spec, 0, 8, 60))
		for k := 1; k < len(g.Cuts); k++ {
			from := divRound(g.Cuts[k]*c.Num, c.Den*1000)
			m, _ := run(args(spec, k, 8, 60))
			n, differ := 0, 0
			for i := from; i <= last; i++ {
				if n++; m[i] != whole[i] {
					differ++
				}
			}
			t.Logf("OLDJUMP %s: chunk %d from tick %d: %d of %d frames differ", name, k, from, differ, n)
		}
	}
}
