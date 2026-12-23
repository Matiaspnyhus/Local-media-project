package hls

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type eyesJob struct {
	Src   string `json:"src"`
	Out   string `json:"out"`
	Lines int    `json:"lines"`
	Seg   int    `json:"seg"`
	Way   int    `json:"way"` // 0 as chosen, 1 tonemapx, 2 zscale
	Halve bool   `json:"halve"`
	Lat   bool   `json:"lat"` // run the lattice test on it
	Dry   bool   `json:"dry"`
	Raw   bool   `json:"raw"` // write what the encoder is given, as ffv1
	NoBw  bool   `json:"nobwdif"`
	Sound int    `json:"sound"` // 0 none, 1 converted, 2 passed through
}

type eyesAnswer struct {
	Job     eyesJob      `json:"job"`
	Facts   PictureFacts `json:"facts"`
	Conv    *Convert     `json:"conv,omitempty"`
	Grid    Grid         `json:"grid"`
	Outcome any          `json:"outcome,omitempty"`
	Args    []string     `json:"args,omitempty"`
	Err     string       `json:"err,omitempty"`
	Said    string       `json:"said,omitempty"`
	Took    float64      `json:"took"`
	Look    float64      `json:"look"`
	Bytes   int          `json:"bytes"`
}

func TestZZEyes(t *testing.T) {
	p := os.Getenv("EYES_JOBS")
	if p == "" {
		t.Skip("no jobs")
	}
	ffmpeg, ffprobe := tools(t)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var jobs []eyesJob
	if err := json.Unmarshal(b, &jobs); err != nil {
		t.Fatal(err)
	}
	var answers []eyesAnswer
	for _, j := range jobs {
		a := eyesAnswer{Job: j}
		t0 := time.Now()
		facts, err := ProbePicture(context.Background(), ffprobe, j.Src)
		a.Look = time.Since(t0).Seconds()
		a.Facts = facts
		if err != nil {
			a.Err = "look: " + err.Error()
			answers = append(answers, a)
			continue
		}
		if j.Lines == 0 {
			j.Lines = 1080
		}
		able := abilitiesHere(t)
		if j.NoBw {
			able.Bwdif = false
		}
		set := Setting{Lines: j.Lines, Preset: VeryFast, MaxRateK: 10000, HalveFast: j.Halve}
		o, errO := Foresee(facts, able, set)
		a.Outcome = o
		g, c, err := Prepare(facts, able, set)
		if err != nil {
			a.Err = fmt.Sprintf("prepare: %v (foresee: %v)", err, errO)
			answers = append(answers, a)
			continue
		}
		if j.Way != 0 && c.Tone != NoTone {
			c.Tone = Tone(j.Way)
		}
		a.Conv, a.Grid = &c, g
		spec := Spec{Path: j.Src, Grid: g, AudioTrack: -1, Convert: &c}
		if j.Sound > 0 {
			spec.AudioTrack = 0
			if j.Sound == 2 {
				spec.AudioCopy, spec.AudioCodec = true, "aac"
			}
		}
		a.Args = args(spec, j.Seg, 100, 1000)
		if j.Lat {
			t.Run(j.Src, func(t *testing.T) {
				spec := spec
				if c.SoundLasts&1 == 1 {
					spec.AudioTrack = 0
				}
				everyConvertedChunkEyes(t, ffmpeg, ffprobe, spec, facts)
			})
		}
		if !j.Dry && j.Out != "" {
			run := a.Args
			if j.Raw {
				k := 0
				for i, x := range run {
					if x == "-c:v" {
						k = i
						break
					}
				}
				run = append(append([]string{}, run[:k]...), "-fps_mode", "passthrough", "-c:v", "ffv1", "-y", j.Out)
			}
			cmd := exec.Command(ffmpeg, run...)
			var out, said bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &said
			t0 = time.Now()
			err = cmd.Run()
			a.Took = time.Since(t0).Seconds()
			a.Said = strings.TrimSpace(said.String())
			if len(a.Said) > 1500 {
				a.Said = a.Said[:1500]
			}
			if err != nil {
				a.Err = "run: " + err.Error()
			}
			a.Bytes = out.Len()
			if !j.Raw {
				if err := os.WriteFile(j.Out, out.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		answers = append(answers, a)
	}
	b, _ = json.MarshalIndent(answers, "", " ")
	if err := os.WriteFile(os.Getenv("EYES_ANSWERS"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func everyConvertedChunkEyes(t *testing.T, ffmpeg, ffprobe string, spec Spec, facts PictureFacts) {
	everyConvertedChunk(t, ffmpeg, ffprobe, spec, facts)
}

func TestZZDolby(t *testing.T) {
	in, out := os.Getenv("DOLBY_IN"), os.Getenv("DOLBY_OUT")
	if in == "" {
		t.Skip("no film")
	}
	ffmpeg, _ := tools(t)
	b, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	dolbyFilm(t, ffmpeg, out, true, "", b, "-f", "rawvideo", "-pix_fmt", "yuv420p10le", "-s", os.Getenv("DOLBY_SIZE"), "-r", "24", "-i", "-", "-vf", "loop=loop=11:size=1:start=0,setparams=range=pc")
}
