package hls

// Checks written by an independent reader of this package. They are skipped
// unless asked for by name with a film.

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

type rawFrame struct {
	tick int64
	hash string
}

// rawRun runs the very command with the encoder taken off, and returns every
// frame that would have reached it.
func rawRun(t *testing.T, ffmpeg string, a []string) ([]rawFrame, string) {
	t.Helper()
	at := slices.Index(a, "[v]")
	b := append([]string(nil), a[:at+1]...)
	if k := slices.Index(b, "-readrate"); k >= 0 {
		b = slices.Delete(b, k, k+4)
	}
	b = append(b, "-copyts", "-fps_mode", "vfr", "-f", "framemd5", "-")
	cmd := exec.Command(ffmpeg, b...)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		t.Errorf("ffmpeg: %v %.1500s\n%q", err, said.String(), b)
		return nil, said.String()
	}
	var fr []rawFrame
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		p := strings.Split(line, ",")
		if len(p) < 6 {
			continue
		}
		pts, _ := strconv.ParseInt(strings.TrimSpace(p[2]), 10, 64)
		fr = append(fr, rawFrame{pts, strings.TrimSpace(p[5])})
	}
	return fr, said.String()
}

func zzSetting() Setting {
	s := at1080
	if v, err := strconv.Atoi(os.Getenv("LM_LINES")); err == nil && v > 0 {
		s.Lines = v
	}
	s.HalveFast = os.Getenv("LM_HALVE") != ""
	return s
}

func TestZZLattice(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		name := film[strings.LastIndex(film, "/")+1:]
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Errorf("%s: facts: %v", name, err)
			continue
		}
		g, c, err := Prepare(facts, abilitiesHere(t), zzSetting())
		if err != nil {
			t.Errorf("%s: prepare: %v %+v", name, err, facts)
			continue
		}
		spec := Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}
		if os.Getenv("LM_QUIET") == "" {
			t.Logf("%s: facts %+v", name, facts)
			t.Logf("%s: convert rate %d/%d anchor %d container %d lead %d size %dx%d frame %dx%d deint %v colour %+v tone %d", name, c.Num, c.Den, c.AnchorMs, c.ContainerStartMs, c.LeadMs, c.W, c.H, c.FrameW, c.FrameH, c.Deinterlace, c.Colour, c.Tone)
			t.Logf("%s: cuts %v end %d", name, g.Cuts, g.EndMs)
		}
		whole, said := rawRun(t, ffmpeg, args(spec, 0, 8, 60))
		if said != "" {
			t.Logf("%s: ffmpeg says from the top: %.600s", name, said)
		}
		if len(whole) == 0 {
			t.Errorf("%s: no frames", name)
			continue
		}
		tick := func(ms int64) int64 { return divRound(ms*c.Num, c.Den*1000) }
		_, tick0 := anchor(facts.StartMs, c.Num, c.Den)
		last := divRound(facts.LastMs*c.Num, c.Den*1000)
		if whole[0].tick != tick0 || whole[len(whole)-1].tick != last {
			t.Errorf("%s: frames from tick %d to %d, want %d to %d", name, whole[0].tick, whole[len(whole)-1].tick, tick0, last)
		}
		for i := range whole {
			if i > 0 && whole[i].tick != whole[i-1].tick+1 {
				t.Errorf("%s: a hole in the ticks after %d: %d", name, whole[i-1].tick, whole[i].tick)
				break
			}
		}
		at := map[int64]string{}
		for _, f := range whole {
			at[f.tick] = f.hash
		}
		segs := []int{}
		for k := 1; k < len(g.Cuts); k++ {
			segs = append(segs, k)
		}
		if v := os.Getenv("LM_SEGS"); v != "" {
			segs = nil
			for _, x := range strings.Split(v, ",") {
				n, _ := strconv.Atoi(x)
				if n < len(g.Cuts) {
					segs = append(segs, n)
				}
			}
		}
		bad := 0
		for _, k := range segs {
			run, said := rawRun(t, ffmpeg, args(spec, k, 8, 60))
			if said != "" && bad == 0 {
				t.Logf("%s: ffmpeg says from chunk %d: %.400s", name, k, said)
			}
			from := tick(g.Cuts[k])
			var n, differ int
			first := int64(-1)
			seen := map[int64]bool{}
			for _, f := range run {
				if f.tick < from {
					continue
				}
				seen[f.tick] = true
				n++
				if at[f.tick] != f.hash {
					if differ++; first < 0 {
						first = f.tick
					}
				}
			}
			missing := 0
			for _, f := range whole {
				if f.tick >= from && !seen[f.tick] {
					missing++
				}
			}
			if differ > 0 || missing > 0 || n != int(whole[len(whole)-1].tick-from+1) || len(run) > 0 && run[0].tick >= from {
				bad++
				firstRun := int64(-1)
				if len(run) > 0 {
					firstRun = run[0].tick
				}
				t.Errorf("%s: a run for chunk %d (tick %d on, first frame of the run at tick %d): %d of %d frames differ from the ones played through, the first at tick %d (%.3f s); %d missing", name, k, from, firstRun, differ, n, first, float64(first)*float64(c.Den)/float64(c.Num), missing)
			}
		}
		// The truth: which of the film's own frames ought to be on each tick.
		a := args(spec, 0, 8, 60)
		x := slices.Index(a, "-filter_complex") + 1
		var steps []string
		for _, s := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(a[x], "[0:v:0]"), "[v]"), ",") {
			if !strings.HasPrefix(s, "fps=") && !strings.HasPrefix(s, "trim=") {
				steps = append(steps, s)
			}
		}
		b := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
		if c.FrameW > 0 {
			b = append(b, "-reinit_filter:v", "0")
		}
		b = append(b, "-copyts", "-i", film, "-filter_complex", "[0:v:0]"+strings.Join(steps, ",")+",settb=1/90000[v]", "-map", "[v]", "-copyts", "-fps_mode", "passthrough", "-enc_time_base", "1/90000", "-f", "framemd5", "-")
		cmd := exec.Command(ffmpeg, b...)
		var out, saidTruth bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &saidTruth
		if err := cmd.Run(); err != nil {
			t.Errorf("%s: truth: %v %.500s", name, err, saidTruth.String())
			continue
		}
		var own []rawFrame
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(line, "#") || line == "" {
				continue
			}
			p := strings.Split(line, ",")
			pts, _ := strconv.ParseInt(strings.TrimSpace(p[2]), 10, 64)
			own = append(own, rawFrame{pts, strings.TrimSpace(p[5])})
		}
		want := map[int64]string{}
		for _, f := range own {
			// 90 kHz to ticks, a half going away from zero, as the fps filter does
			n := divRound(f.tick*c.Num, c.Den*90000)
			want[n] = f.hash // the last of several on one tick wins, as in the fps filter
		}
		cur, wrong, firstWrong := "", 0, int64(0)
		for _, f := range whole {
			if h, ok := want[f.tick]; ok {
				cur = h
			}
			if f.hash != cur {
				if wrong == 0 {
					firstWrong = f.tick
				}
				wrong++
			}
		}
		if wrong > 0 {
			t.Errorf("%s: %d of %d frames are not the film's own at that moment, the first at tick %d", name, wrong, len(whole), firstWrong)
		}
		t.Logf("%s: %d frames out, %d of the film's own, %d jumps, %d bad; %d not the film's own", name, len(whole), len(own), len(segs), bad, wrong)
	}
}

// TestZZSpec prints the facts and one command line of a film.
func TestZZSpec(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	_, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Logf("FACTS %s: %v", film, err)
			continue
		}
		o, err := Foresee(facts, abilitiesHere(t), zzSetting())
		g, c, err2 := Prepare(facts, abilitiesHere(t), zzSetting())
		t.Logf("FILM %s\n facts %+v\n outcome %+v (%v)\n convert (%v) cuts %d %+v", film, facts, o, err, err2, len(g.Cuts), c.Colour)
		if err2 == nil {
			seg := 0
			if v, err := strconv.Atoi(os.Getenv("LM_SEG")); err == nil {
				seg = v
			}
			var q []string
			for _, x := range args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, seg, 8, 60) {
				if strings.ContainsAny(x, " ()[];|&$*?'\"") {
					x = "'" + strings.ReplaceAll(x, "'", `'\''`) + "'"
				}
				q = append(q, x)
			}
			fmt.Println("CMD " + strings.Join(q, " "))
		}
	}
}

// TestZZManager takes a film through the manager, every chunk both ways.
func TestZZManager(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		t.Run(film[strings.LastIndex(film, "/")+1:], func(t *testing.T) {
			facts, err := ProbePicture(context.Background(), ffprobe, film)
			if err != nil {
				t.Fatal(err)
			}
			g, c, err := Prepare(facts, abilitiesHere(t), zzSetting())
			if err != nil {
				t.Fatal(err)
			}
			spec := Spec{Path: film, Grid: g, AudioTrack: 0, Convert: &c}
			for _, sound := range strings.Split(os.Getenv("LM_SOUND"), ",") {
				spec.AudioCopy, spec.AudioCodec = sound != "", sound
				if sound == "none" {
					spec.AudioTrack, spec.AudioCopy, spec.AudioCodec = -1, false, ""
				}
				everyConvertedChunk(t, ffmpeg, ffprobe, spec, facts)
			}
		})
	}
}

// TestZZNewFrames is the twin of the old code's TestZZOldFrames.
func TestZZNewFrames(t *testing.T) {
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
		g, c, err := Prepare(facts, abilitiesHere(t), zzSetting())
		if err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		fr, said := rawRun(t, ffmpeg, args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, 0, 8, 60))
		if len(fr) == 0 {
			continue
		}
		t.Logf("NEW %s: %d frames, tick %d to %d, size %dx%d, facts start %d last %d end %d rate %d/%d deint %v colour %+v %.200s", name, len(fr), fr[0].tick, fr[len(fr)-1].tick, c.W, c.H, facts.StartMs, facts.LastMs, facts.EndMs, c.Num, c.Den, c.Deinterlace, c.Colour, said)
		if dir := os.Getenv("LM_OUT"); dir != "" {
			var s strings.Builder
			for i := range fr {
				fmt.Fprintln(&s, fr[i].tick, fr[i].hash)
			}
			os.WriteFile(dir+"/"+name+".new", []byte(s.String()), 0o600)
		}
	}
}

// TestZZConvert converts each film from its top and writes the result into LM_OUT.
func TestZZConvert(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		name := film[strings.LastIndex(film, "/")+1:]
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Errorf("%s: facts: %v", name, err)
			continue
		}
		g, c, err := Prepare(facts, abilitiesHere(t), zzSetting())
		if err != nil {
			t.Errorf("%s: %v %+v", name, err, facts)
			continue
		}
		if v := os.Getenv("LM_TONE"); v == "zscale" && c.Tone == ToneTonemapx {
			c.Tone = ToneZscale
		}
		cmd := exec.Command(ffmpeg, args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, 0, 8, 60)...)
		var out, said bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &said
		err = cmd.Run()
		os.WriteFile(os.Getenv("LM_OUT")+"/"+name+os.Getenv("LM_SUFFIX"), out.Bytes(), 0o600)
		t.Logf("CONV %s: %d bytes (%v) %dx%d tone %d %+v  %.300s", name, out.Len(), err, c.W, c.H, c.Tone, c.Colour, said.String())
	}
}

// TestZZRuns runs the real command of each film once and says what became of it.
func TestZZRuns(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	ffmpeg, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		name := film[strings.LastIndex(film, "/")+1:]
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Logf("RUN %-28s FACTS %v", name, err)
			continue
		}
		g, c, err := Prepare(facts, abilitiesHere(t), zzSetting())
		if err != nil {
			t.Logf("RUN %-28s PREPARE %v %+v", name, err, facts)
			continue
		}
		a := args(Spec{Path: film, Grid: g, AudioTrack: -1, Convert: &c}, 0, 8, 60)
		cmd := exec.Command(ffmpeg, a...)
		var out, said bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &said
		err = cmd.Run()
		word := "ok"
		if err != nil || out.Len() < 1500 || said.Len() > 0 {
			word = "BAD"
		}
		t.Logf("RUN %-28s %s (%v) %d bytes | %s %s/%s/%s/%s -> %+v %dx%d tone %d | %.300s", name, word, err, out.Len(), facts.Pixels, facts.Matrix, facts.Primaries, facts.Transfer, facts.Range, c.Colour, c.W, c.H, c.Tone, strings.ReplaceAll(said.String(), "\n", " / "))
	}
}

// TestZZLengths works out the longest command line there can be, for films of
// every length and rate, with a path as long as Windows takes.
func TestZZLengths(t *testing.T) {
	path := `C:\` + strings.Repeat("a", 259-len(`C:\.mkv`)) + ".mkv"
	most, what := 0, ""
	for _, rate := range [][2]int64{{24000, 1001}, {60000, 1001}, {240, 1}} {
		for _, start := range []int64{0, 95443 * 1000, 10000000 * 1000} {
			for _, h := range []int64{1, 40, 100, 130, 132, 133, 134, 135, 140, 200, 266, 267, 268, 400, 534, 800, 960, 1000, 1600, 2500, 4000} {
				length := h * 90 * 1000 // up to 100 hours
				g, conv := Lattice(start, 0, start+length, rate[0], rate[1])
				if !g.Valid() {
					continue
				}
				for _, col := range []Colour{{Light: HLG, Matrix: "bt2020nc", Primaries: "smpte170m", Full: true}, {Light: PQ, Matrix: "ycgco", Primaries: "smpte240m", Full: true}, {Matrix: "ycgco", Primaries: "smpte170m", Full: true}, {Light: PQ, Matrix: "bt2020nc", Primaries: "smpte240m", RGB: true}} {
					for _, tone := range []Tone{ToneTonemapx, ToneZscale} {
						conv.ContainerStartMs, conv.LeadMs, conv.W, conv.H, conv.Preset, conv.MaxRateK = start-21, 15000, 1920, 1080, SuperFast, 120000
						conv.FrameW, conv.FrameH, conv.Deinterlace, conv.Colour, conv.Tone = 38400, 21600, true, col, tone
						if col.Light == NormalLight {
							conv.Tone = NoTone
						}
						for _, seg := range []int{0, 1} {
							a := args(Spec{Path: path, Grid: g, AudioTrack: 11, AudioCodec: "", Convert: &conv}, seg, 8, 60)
							if n := len(strings.Join(a, `" "`)) + 2 + 60; n > most {
								most, what = n, fmt.Sprintf("%v start %d length %d s chunks %d %+v tone %d seg %d", rate, start, length/1000, len(g.Cuts), col, tone, seg)
							}
						}
					}
				}
			}
		}
	}
	t.Logf("LONGEST %d characters: %s", most, what)
}

// TestZZOldFacts takes facts as the version before knew them.
func TestZZOldFacts(t *testing.T) {
	src := os.Getenv("LM_FILM")
	if src == "" {
		t.Skip()
	}
	_, ffprobe := tools(t)
	for _, film := range strings.Split(src, ":") {
		f, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil {
			t.Fatal(err)
		}
		f.Codec, f.Pixels, f.CutLines, f.FieldOrder, f.Range, f.Matrix, f.Primaries, f.Transfer, f.DoVi, f.DoViBase = "", "", 0, "", "", "", "", "", 0, 0
		o, err := Foresee(f, abilitiesHere(t), zzSetting())
		_, c, err2 := Prepare(f, abilitiesHere(t), zzSetting())
		t.Logf("OLD FACTS %s: %+v (%v) -> tone %d colour %+v deinterlace %v (%v)", film[strings.LastIndex(film, "/")+1:], o, err, c.Tone, c.Colour, c.Deinterlace, err2)
	}
}
