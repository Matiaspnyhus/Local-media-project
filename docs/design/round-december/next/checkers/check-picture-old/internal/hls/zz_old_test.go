package hls

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestZZOldFrames prints, for each film, the frames the old command gives to
// the encoder from the top: how many, first and last tick, and one sum of all.
func TestZZOldFrames(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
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
		if err := c.fits(g); err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		a := args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, 0, 8, 60)
		at := slices.Index(a, "-vf")
		b := append([]string(nil), a[:at+2]...)
		if k := slices.Index(b, "-readrate"); k >= 0 {
			b = slices.Delete(b, k, k+4)
		}
		b = append(b, "-copyts", "-fps_mode", "vfr", "-f", "framemd5", "-")
		cmd := exec.Command(ffmpeg, b...)
		var out, said bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &said
		err = cmd.Run()
		var ticks []int64
		var hashes []string
		for _, line := range strings.Split(out.String(), "\n") {
			p := strings.Split(line, ",")
			if strings.HasPrefix(line, "#") || len(p) < 6 {
				continue
			}
			pts, _ := strconv.ParseInt(strings.TrimSpace(p[2]), 10, 64)
			ticks, hashes = append(ticks, pts), append(hashes, strings.TrimSpace(p[5]))
		}
		if len(ticks) == 0 {
			t.Logf("OLD %s: nothing (%v) %.300s", name, err, said.String())
			continue
		}
		t.Logf("OLD %s: %d frames, tick %d to %d, size %dx%d, facts start %d last %d end %d rate %d/%d (%v) %.200s", name, len(ticks), ticks[0], ticks[len(ticks)-1], c.W, c.H, facts.StartMs, facts.LastMs, facts.EndMs, c.Num, c.Den, err, said.String())
		if dir := os.Getenv("LM_OUT"); dir != "" {
			var s strings.Builder
			for i := range ticks {
				fmt.Fprintln(&s, ticks[i], hashes[i])
			}
			os.WriteFile(dir+"/"+name+".old", []byte(s.String()), 0o600)
		}
	}
}

func TestZZOldConvert(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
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
		cmd := exec.Command(ffmpeg, args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, 0, 8, 60)...)
		var out, said bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &said
		err = cmd.Run()
		os.WriteFile(os.Getenv("LM_OUT")+"/"+name+os.Getenv("LM_SUFFIX"), out.Bytes(), 0o600)
		t.Logf("OLDCONV %s: %d bytes (%v) %dx%d %.300s", name, out.Len(), err, c.W, c.H, said.String())
	}
}
