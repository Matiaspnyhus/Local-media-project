package hwprobe

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
)

// The processor's words in this package are a copy of the program's own, and
// the card's are made from them step for step. So the copy must not go stale:
// a card would be held against a picture that no play makes any more. Here the
// program itself is asked for a chunk of each test film, with this test program
// in the place of the converter, and what it asks for has to be what this
// package says.
func TestTheProgramsOwnWords(t *testing.T) {
	for _, id := range []string{"sdr", "gaps", "hdr"} {
		f := usualFilms()[id]
		want := jumpWords(software, f, way{})
		g, c := hls.Lattice(f.first, f.last, f.end, rateNum, rateDen)
		c.W, c.H, c.MaxRateK, c.LeadMs, c.ContainerStartMs = f.w, f.h, f.maxK, f.lead, f.clockStart

		// What the program does for HDR, for television and for recordings has not
		// landed on every branch this file is on. Until it has, the program has
		// older words for an ordinary picture and none for HDR. Then those are what
		// is asked for, so that this fails when anything else changes. (Once it has
		// landed everywhere, the fields can be set by their names, and this can go.)
		k := reflect.ValueOf(&c).Elem()
		if !k.FieldByName("FrameW").IsValid() {
			if f.light != ordinary {
				t.Logf("%s: the program here cannot convert HDR yet", id)
				continue
			}
			t.Logf("%s: the program here has its older words for the picture", id)
			compareWords(t, id, olderWords(want), asked(t, f, g, c))
			continue
		}
		k.FieldByName("FrameW").SetInt(int64(f.width))
		k.FieldByName("FrameH").SetInt(int64(f.height))
		k.FieldByName("Deinterlace").SetBool(f.light == ordinary)
		if f.light == ordinary {
			compareWords(t, id, want, asked(t, f, g, c))
			continue
		}
		// Which numbers stand for "PQ" and for "tonemapx" cannot be asked for by
		// name from here, so one of the few there are has to be it.
		colour, tone := k.FieldByName("Colour"), k.FieldByName("Tone")
		colour.FieldByName("Matrix").SetString("bt2020nc")
		colour.FieldByName("Primaries").SetString("bt2020")
		picture := want[slices.Index(want, "-filter_complex")+1]
		var got []string
		for i := int64(0); i < 16 && !slices.Contains(got, picture); i++ {
			colour.FieldByName("Light").SetInt(i / 4)
			tone.SetInt(i % 4)
			if words := asked(t, f, g, c); words != nil {
				got = words
			}
		}
		compareWords(t, id, want, got)
	}
}

// olderWords leaves out what the program did not do before it knew of colours,
// television and recordings.
func olderWords(words []string) []string {
	i := slices.Index(words, "-reinit_filter:v")
	words = slices.Delete(slices.Clone(words), i, i+2)
	i = slices.Index(words, "-filter_complex")
	steps := strings.Split(strings.TrimSuffix(strings.TrimPrefix(words[i+1], "[0:v:0]"), "[v]"), ",")
	steps = slices.DeleteFunc(steps, func(step string) bool {
		name, _, _ := strings.Cut(step, "=")
		return name == "setparams" || name == "bwdif" || name == "sidedata" || strings.HasSuffix(step, ":interl=-1")
	})
	return slices.Replace(words, i, i+4, "-map", "0:v:0", "-vf", strings.Join(steps, ","))
}

// compareWords holds two commands together, but for what is different on
// purpose, because it has to do with how a run is followed and not with what it
// makes: how much ffmpeg says, whether it reports each picture that is done, and
// the pace at which a play reads the film.
func compareWords(t *testing.T, id string, want, got []string) {
	t.Helper()
	same := func(words []string) []string {
		words = slices.DeleteFunc(slices.Clone(words), func(w string) bool { return w == "-nostats" })
		for _, w := range []string{"-loglevel", "-readrate", "-readrate_initial_burst", "-stats_enc_post:v", "-stats_enc_post_fmt:v"} {
			if i := slices.Index(words, w); i >= 0 {
				words = slices.Delete(words, i, i+2)
			}
		}
		return words
	}
	want, got = same(want), same(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s: the program says\n%s\nand this package\n%s", id, strings.Join(got, " "), strings.Join(want, " "))
		return
	}
	t.Logf("%s: all %d words are the same", id, len(got))
}

// asked is what the program asks its converter for when a viewer jumps into the
// middle of a film.
func asked(t *testing.T, f *film, g hls.Grid, c hls.Convert) []string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "asked")
	m, err := hls.New(standIn{How: "words", Log: log}.use(t), filepath.Join(dir, "chunks"))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	token := m.Open(hls.Spec{Path: f.file, Grid: g, VideoCodec: "h264", AudioTrack: -1, Convert: &c})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	m.Segment(ctx, token, f.jump) // it fails: nothing is converted here
	b, _ := os.ReadFile(log)
	var words []string
	for _, line := range strings.Split(string(b), "\n") {
		var one []string
		if json.Unmarshal([]byte(line), &one); slices.Contains(one, "-i") {
			words = one
		}
	}
	return asItsOwn(words, f.file)
}

// asItsOwn takes out the rule that ffmpeg may open this one film and nothing
// else. The program needs it, because films come from anywhere; those here are
// made by the test itself. It is no part of what the converter does with them.
func asItsOwn(words []string, file string) []string {
	rule := onefile.Film(file)
	for i := 0; i+len(rule) <= len(words); i++ {
		if slices.Equal(words[i:i+len(rule)], rule) {
			return slices.Concat(words[:i], []string{"-i", file}, words[i+len(rule):])
		}
	}
	return words
}
