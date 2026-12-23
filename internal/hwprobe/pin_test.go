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

		// How a film says that it may be interlaced or is HDR has not landed on
		// every branch this file is on. Until it has, the program has older words
		// for an ordinary picture and none for HDR. Then those are what is asked
		// for, so that this fails when anything else changes. (Once it has landed
		// everywhere, the fields can be set by their names, and this can go.)
		k := reflect.ValueOf(&c).Elem()
		newer := k.FieldByName("Deinterlace").IsValid() && k.FieldByName("Colour").IsValid() && k.FieldByName("Tone").IsValid()
		switch {
		case !newer && f.light != ordinary:
			t.Logf("%s: the program here cannot convert HDR yet", id)
			continue
		case !newer:
			t.Logf("%s: the program here has its older words for the picture, before colours were kept", id)
			i := slices.Index(want, "-filter_complex")
			picture := strings.TrimSuffix(strings.TrimPrefix(want[i+1], "[0:v:0]bwdif=mode=send_frame:parity=auto:deint=interlaced,"), "[v]")
			for _, step := range []string{",sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA", ",sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL",
				",setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"} {
				picture = strings.Replace(picture, step, "", 1)
			}
			want = slices.Replace(want, i, i+4, "-map", "0:v:0", "-vf", picture)
			compareWords(t, id, want, asked(t, f, g, c))
		case f.light == ordinary:
			k.FieldByName("Deinterlace").SetBool(true)
			compareWords(t, id, want, asked(t, f, g, c))
		default:
			// Which numbers stand for "PQ" and for "tonemapx" cannot be asked for
			// by name from here, so one of the few there are has to be it.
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
}

// compareWords holds the words from the film's name on together, and what says
// where to begin. (In front of that stand the pace at which a play reads and
// how much ffmpeg says, which are different on purpose.)
func compareWords(t *testing.T, id string, want, got []string) {
	t.Helper()
	wi, gi := slices.Index(want, "-i"), slices.Index(got, "-i")
	if gi < 0 {
		t.Errorf("%s: the program asked for nothing", id)
		return
	}
	if !slices.Equal(got[gi:], want[wi:]) {
		t.Errorf("%s: the program says\n%s\nand this package\n%s", id, strings.Join(got[gi:], " "), strings.Join(want[wi:], " "))
	}
	ws, gs := slices.Index(want, "-ss"), slices.Index(got, "-ss")
	if gs < 0 || gs > gi || !slices.Equal(got[gs:gs+3], want[ws:ws+3]) {
		t.Errorf("%s: the program begins with %q and this package with %q", id, got[:gi], want[:wi])
	}
	t.Logf("%s: %d words are the same from the film's name on", id, len(got)-gi)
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
	return words
}
