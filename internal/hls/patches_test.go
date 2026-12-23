package hls

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This file proves the colours. A film is made of flat patches, eight in a
// row, each of one known colour, written the way one kind of film stores
// colours. It is converted by the very command that is used for real, and
// what a player shows of the result is held against what it shows of the film
// itself. The arithmetic between a colour and the numbers that stand for it
// is done here, by the book, and not left to ffmpeg, which is what is being
// tested.

// rgb is a colour: red, green and blue.
type rgb [3]float64

// space is a way of storing colours.
type space struct {
	kr, kb    float64       // the matrix: what red and blue count for in brightness
	primaries [3][2]float64 // where red, green and blue lie
	bits      int
	full      bool // full range
}

var (
	xy709  = [3][2]float64{{0.640, 0.330}, {0.300, 0.600}, {0.150, 0.060}}
	xyPAL  = [3][2]float64{{0.640, 0.330}, {0.290, 0.600}, {0.150, 0.060}}
	xyNTSC = [3][2]float64{{0.630, 0.340}, {0.310, 0.595}, {0.155, 0.070}}
	xy2020 = [3][2]float64{{0.708, 0.292}, {0.170, 0.797}, {0.131, 0.046}}
	xyP3   = [3][2]float64{{0.680, 0.320}, {0.265, 0.690}, {0.150, 0.060}}

	in709  = space{kr: 0.2126, kb: 0.0722, primaries: xy709, bits: 8}
	inPAL  = space{kr: 0.299, kb: 0.114, primaries: xyPAL, bits: 8}
	inNTSC = space{kr: 0.299, kb: 0.114, primaries: xyNTSC, bits: 8}
	in2020 = space{kr: 0.2627, kb: 0.0593, primaries: xy2020, bits: 10}
)

func (s space) with(change func(*space)) space { change(&s); return s }

type mat [3]rgb // rows

func (m mat) of(v rgb) (r rgb) {
	for i := range m {
		r[i] = m[i][0]*v[0] + m[i][1]*v[1] + m[i][2]*v[2]
	}
	return r
}

func (m mat) inverse() (r mat) {
	det := 0.0
	for i := range 3 {
		det += m[0][i] * (m[1][(i+1)%3]*m[2][(i+2)%3] - m[1][(i+2)%3]*m[2][(i+1)%3])
	}
	for i := range 3 {
		for j := range 3 {
			r[j][i] = (m[(i+1)%3][(j+1)%3]*m[(i+2)%3][(j+2)%3] - m[(i+1)%3][(j+2)%3]*m[(i+2)%3][(j+1)%3]) / det
		}
	}
	return r
}

// light is the matrix from amounts of red, green and blue light to the
// numbers colours are measured in, for primaries that lie at p and make
// daylight white together.
func light(p [3][2]float64) (m mat) {
	for i := range 3 {
		m[0][i], m[1][i], m[2][i] = p[i][0]/p[i][1], 1, (1-p[i][0]-p[i][1])/p[i][1]
	}
	amounts := m.inverse().of(rgb{0.3127 / 0.3290, 1, (1 - 0.3127 - 0.3290) / 0.3290})
	for i := range 3 {
		for j := range 3 {
			m[i][j] *= amounts[j]
		}
	}
	return m
}

// between turns amounts of light of one set of primaries into amounts of
// another's.
func between(from, to [3][2]float64) func(rgb) rgb {
	in, out := light(from), light(to).inverse()
	return func(v rgb) rgb { return out.of(in.of(v)) }
}

func each(v rgb, f func(float64) float64) rgb { return rgb{f(v[0]), f(v[1]), f(v[2])} }

// The curve ordinary video is shown with, and its opposite.
func toLight(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func fromLight(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

const patchesInARow = 8

// codes are the numbers that stand for a colour in this kind of film:
// brightness and the two colour differences. The colour is given the way the
// film has it, each of the three from 0 to 1.
func (s space) codes(t *testing.T, c rgb) (code [3]uint16) {
	t.Helper()
	for _, v := range c {
		if v < -1e-9 || v > 1+1e-9 {
			t.Fatalf("the colour %.3f cannot be stored in this kind of film", c)
		}
	}
	y := s.kr*c[0] + (1-s.kr-s.kb)*c[1] + s.kb*c[2]
	cb, cr := (c[2]-y)/(2-2*s.kb), (c[0]-y)/(2-2*s.kr)
	unit, most := float64(int(1)<<(s.bits-8)), float64(int(1)<<s.bits-1)
	exact := rgb{(16 + 219*y) * unit, (128 + 224*cb) * unit, (128 + 224*cr) * unit}
	if s.full {
		exact = rgb{most * y, 128*unit + most*cb, 128*unit + most*cr}
	}
	for i, v := range exact {
		code[i] = uint16(math.Round(min(v, most)))
	}
	return code
}

// paint writes one frame of patches in 4:2:0: a plane of brightness and two
// of colour differences, half as wide and high. Numbers of more than eight
// bits take two bytes, the lower one first.
func paint(w, h, bits int, codes [][3]uint16) (frame []byte) {
	rows := (len(codes) + patchesInARow - 1) / patchesInARow
	for plane := range 3 {
		pw, ph := w, h
		if plane > 0 {
			pw, ph = w/2, h/2
		}
		for y := range ph {
			for x := range pw {
				v := codes[min(y*rows/ph*patchesInARow+x*patchesInARow/pw, len(codes)-1)][plane]
				if frame = append(frame, byte(v)); bits > 8 {
					frame = append(frame, byte(v>>8))
				}
			}
		}
	}
	return frame
}

// Ways to store a film in which every number stays as it is. The first
// cannot say that a picture is in full range; ffmpeg then makes it limited.
var (
	asFFV1 = []string{"-c:v", "ffv1"}
	asH264 = []string{"-c:v", "libx264", "-qp", "0", "-preset", "ultrafast"}
	asHEVC = []string{"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "log-level=error:lossless=1", "-tag:v", "hvc1"}
)

// patchFilm makes a film of ten frames, all of them this one, and says
// nothing in it about its colours but what is in tags.
func patchFilm(t *testing.T, ffmpeg, pixels string, w, h int, frame []byte, tags, name string, codec []string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	steps := "loop=loop=9:size=1:start=0"
	if tags != "" {
		steps += "," + tags
	}
	runFfmpeg(t, ffmpeg, frame, append(append([]string{"-f", "rawvideo", "-pix_fmt", pixels, "-s", fmt.Sprintf("%dx%d", w, h), "-r", "25", "-i", "-", "-vf", steps}, codec...), p)...)
	return p
}

// convertedOnce runs the command that converts a film from its top, and
// returns what it wrote, as a file.
func convertedOnce(t *testing.T, ffmpeg string, spec Spec) string {
	t.Helper()
	return joined(t, runFfmpeg(t, ffmpeg, nil, args(spec, 0)...))
}

// shown converts a film of n patches and returns the colour a player shows
// of each, from 0 to 255: BT.709 in limited range, which is what the
// converted picture has to say it is.
func shown(t *testing.T, ffmpeg, ffprobe string, spec Spec, n int) (colours []rgb) {
	t.Helper()
	p := convertedOnce(t, ffmpeg, spec)
	said, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-show_entries",
		"stream=codec_name,width,height,sample_aspect_ratio,pix_fmt,color_range,color_space,color_transfer,color_primaries,field_order", "-of", "default=noprint_wrappers=1", p).Output()
	said = []byte(strings.ReplaceAll(string(said), "\r\n", "\n")) // as Windows' ffprobe ends its lines
	w, h := spec.Convert.W, spec.Convert.H
	for _, want := range []string{"codec_name=h264", fmt.Sprintf("width=%d", w), fmt.Sprintf("height=%d", h), "sample_aspect_ratio=1:1", "pix_fmt=yuv420p",
		"color_range=tv", "color_space=bt709", "color_transfer=bt709", "color_primaries=bt709", "field_order=progressive"} {
		if err != nil || !strings.Contains(string(said), want+"\n") {
			t.Errorf("the converted picture does not say %s: %q (%v)", want, said, err)
		}
	}
	// No note that belongs to HDR is left in the header.
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	header, _, _ := strings.Cut(string(b), "moof")
	for _, box := range []string{"mdcv", "clli", "amve", "dvcC", "dvvC"} {
		if strings.Contains(header, box) {
			t.Errorf("the converted picture's header has a %q in it", box)
		}
	}
	return patchesOf(t, ffmpeg, p, w, h, n)
}

// patchesOf reads the first frame of a film as a player does that takes it
// for BT.709 in limited range, and returns the colour in the middle of each
// patch.
func patchesOf(t *testing.T, ffmpeg, p string, w, h, n int) (colours []rgb) {
	t.Helper()
	frame := runFfmpeg(t, ffmpeg, nil, "-i", p, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-")
	if len(frame) != w*h*3/2 {
		t.Fatalf("a frame of %d by %d is %d bytes", w, h, len(frame))
	}
	middle := func(plane []byte, pw, ph, n, rows int) (sum float64) {
		x0, y0 := (2*(n%patchesInARow)+1)*pw/(2*patchesInARow), (2*(n/patchesInARow)+1)*ph/(2*rows)
		for y := y0 - 2; y < y0+2; y++ {
			for x := x0 - 2; x < x0+2; x++ {
				sum += float64(plane[y*pw+x]) / 16
			}
		}
		return sum
	}
	rows := (n + patchesInARow - 1) / patchesInARow
	for i := range n {
		y := (middle(frame, w, h, i, rows) - 16) / 219
		cb, cr := (middle(frame[w*h:], w/2, h/2, i, rows)-128)/224, (middle(frame[w*h*5/4:], w/2, h/2, i, rows)-128)/224
		r, b := y+cr*(2-2*in709.kr), y+cb*(2-2*in709.kb)
		g := (y - in709.kr*r - in709.kb*b) / (1 - in709.kr - in709.kb)
		colours = append(colours, each(rgb{r, g, b}, func(v float64) float64 { return 255 * min(1, max(0, v)) }))
	}
	return colours
}

// furthest returns the largest difference between two rows of colours, in
// any of red, green and blue, and the patch it is in.
func furthest(a, b []rgb) (worst float64, at int) {
	for i := range a {
		for j := range 3 {
			if d := math.Abs(a[i][j] - b[i][j]); d > worst {
				worst, at = d, i
			}
		}
	}
	return worst, at
}

// visible are colours that every kind of film can store, as a browser shows
// them: greys, and colours of things.
var visible = []rgb{
	{0, 0, 0}, {16, 16, 16}, {40, 40, 40}, {90, 90, 90}, {128, 128, 128}, {180, 180, 180}, {235, 235, 235}, {255, 255, 255},
	{194, 152, 132}, {87, 62, 50}, {92, 122, 157}, {90, 108, 65}, {130, 128, 176}, {120, 188, 170}, {200, 120, 55}, {75, 90, 165},
	{190, 85, 95}, {95, 60, 105}, {158, 185, 70}, {222, 162, 60}, {55, 62, 145}, {75, 145, 75}, {170, 55, 60}, {228, 196, 40},
}

// A film in normal colour looks the same converted as it does unconverted,
// whichever way it stores its colours and whatever it says about that.
func TestAConvertedFilmHasTheColoursOfTheFilm(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	const p = "setparams=color_primaries="
	full := func(s *space) { s.full = true }
	for _, c := range []struct {
		name   string
		w, h   int
		as     space
		pixels string
		tags   string
		codec  []string
	}{
		{"HD that says so", 320, 180, in709, "yuv420p", p + "bt709:color_trc=bt709:colorspace=bt709:range=tv", asFFV1},
		{"HD that says nothing", 1280, 720, in709, "yuv420p", "", asFFV1},
		{"a small film that says nothing", 640, 360, inNTSC, "yuv420p", "", asFFV1},
		{"European television", 360, 288, inPAL, "yuv420p", p + "bt470bg:color_trc=bt470bg:colorspace=bt470bg:range=tv", asFFV1},
		{"American television", 360, 240, inNTSC, "yuv420p", p + "smpte170m:color_trc=smpte170m:colorspace=smpte170m:range=tv", asFFV1},
		{"HD that was given the matrix of a DVD", 1280, 720, inPAL.with(func(s *space) { s.primaries = xy709 }), "yuv420p", "setparams=colorspace=smpte170m", asFFV1},
		{"full range", 320, 180, in709.with(full), "yuv420p", p + "bt709:color_trc=bt709:colorspace=bt709:range=pc", asH264},
		{"what a camera stores as single pictures", 1280, 720, inPAL.with(full).with(func(s *space) { s.primaries = xy709 }), "yuvj420p", "", []string{"-c:v", "mjpeg", "-q:v", "1", "-strict", "-1"}},
		{"a small clip from an old camera", 640, 480, inNTSC.with(full), "yuvj420p", "", []string{"-c:v", "mjpeg", "-q:v", "1", "-strict", "-1"}},
		{"wide colours without HDR", 320, 180, in2020, "yuv420p10le", p + "bt2020:color_trc=bt2020-10:colorspace=bt2020nc:range=tv", asFFV1},
		{"a phone's P3", 320, 180, in709.with(func(s *space) { s.primaries = xyP3 }), "yuv420p", p + "smpte432:color_trc=bt709:colorspace=bt709:range=tv", asFFV1},
		{"ten bits, with twice the colour", 320, 180, in709.with(func(s *space) { s.bits = 10 }), "yuv420p10le", "format=yuv422p10le," + p + "bt709:color_trc=bt709:colorspace=bt709:range=tv", asFFV1},
		{"a recording of a computer's screen", 320, 180, in709, "rgb24", "", []string{"-c:v", "libx264rgb", "-qp", "0"}},
		{"an old clip with a palette", 320, 180, in709, "pal8", "", []string{"-c:v", "png"}},
		{"HD that says it is stored as RGB, and is not", 1280, 720, in709, "yuv420p", "", append([]string{"-bsf:v", "h264_metadata=matrix_coefficients=0"}, asH264...)},
		{"HD in VP8, of which ffmpeg says BT.601 whatever it is", 1280, 720, in709, "yuv420p", "", []string{"-c:v", "libvpx", "-crf", "4", "-qmin", "0", "-qmax", "4", "-b:v", "40M", "-deadline", "realtime", "-cpu-used", "8"}},
		{"a small film in VP8", 640, 360, inNTSC, "yuv420p", "", []string{"-c:v", "libvpx", "-crf", "4", "-qmin", "0", "-qmax", "4", "-b:v", "40M", "-deadline", "realtime", "-cpu-used", "8"}},
	} {
		isRGB := c.pixels == "rgb24" || c.pixels == "pal8"
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// The colours as this kind of film has them.
			var stored []rgb
			turn := between(xy709, c.as.primaries)
			for _, v := range visible {
				stored = append(stored, each(turn(each(v, func(x float64) float64 { return toLight(x / 255) })), func(x float64) float64 { return min(1, max(0, fromLight(x))) }))
			}
			var frame []byte
			switch c.pixels {
			case "pal8":
				// The number of the patch for each pixel, and then the list of
				// 256 colours, each as blue, green, red and nothing.
				for y := range c.h {
					for x := range c.w {
						frame = append(frame, byte(y*3/c.h*patchesInARow+x*patchesInARow/c.w))
					}
				}
				list := make([]byte, 256*4)
				for n, v := range stored {
					for i := range 3 {
						list[4*n+i] = byte(math.Round(255 * v[2-i]))
					}
					list[4*n+3] = 255
				}
				frame = append(frame, list...)
			case "rgb24":
				for y := range c.h {
					for x := range c.w {
						for _, v := range stored[y*3/c.h*patchesInARow+x*patchesInARow/c.w] {
							frame = append(frame, byte(math.Round(255*v)))
						}
					}
				}
			default:
				var codes [][3]uint16
				for _, v := range stored {
					codes = append(codes, c.as.codes(t, v))
				}
				frame = paint(c.w, c.h, c.as.bits, codes)
			}
			spec, facts := convertSpec(t, ffprobe, patchFilm(t, ffmpeg, c.pixels, c.w, c.h, frame, c.tags, "patches.mkv", c.codec))
			spec.AudioTrack = -1
			if spec.Convert.Colour.Full != c.as.full || spec.Convert.Colour.RGB != isRGB {
				t.Errorf("the film is taken for %+v, by %+v", spec.Convert.Colour, facts)
			}
			got := shown(t, ffmpeg, ffprobe, spec, len(visible))
			worst, at := furthest(got, visible)
			t.Logf("furthest off: %.1f of 255, patch %d: %.0f shown as %.1f; taken for %+v", worst, at, visible[at], got[at], spec.Convert.Colour)
			if worst > 4 {
				t.Errorf("a patch of %.0f is shown as %.1f once the film is converted\nthe film: %+v", visible[at], got[at], facts)
			}
		})
	}
}

// Some films in black and white have nothing stored but how bright each point
// is. Their greys come out as they are: neither washed out nor with a tint,
// in however many bits they are stored, made smaller or not, and in HDR.
func TestAFilmInNothingButGreyKeepsItsGreys(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	const p = "setparams=color_primaries="
	ten := func(s *space) { s.bits = 10 }
	for _, c := range []struct {
		name   string
		as     space
		pixels string
		tags   string
		codec  []string
	}{
		{"in 8 bits", in709, "gray", p + "bt709:color_trc=bt709:colorspace=bt709:range=tv", asHEVC},
		{"in 10 bits", in709.with(ten), "gray10le", "setparams=range=tv", asHEVC},
		{"in 10 bits and no format of today", in709.with(ten), "gray10le", "setparams=range=tv", asFFV1},
		{"in full range", in709.with(func(s *space) { s.full = true }), "gray", "", []string{"-c:v", "png"}},
		{"in HDR10", in2020, "gray10le", p + "bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv", asHEVC},
	} {
		// What is stored, and what it is to be shown as.
		light, ways, off := NormalLight, []Tone{NoTone}, 2.0
		var codes [][3]uint16
		var want []rgb
		if c.as.primaries == xy2020 {
			// (On the way there the newer scaler adds up to four to the 1,023
			// of a number in 10 bits.)
			light, ways, off = PQ, toneWays(t, PQ), 3
			for _, g := range greys {
				v := pq(g.nits)
				codes, want = append(codes, c.as.codes(t, rgb{v, v, v})), append(want, rgb{g.shown, g.shown, g.shown})
			}
		} else {
			for _, v := range visible[:8] {
				codes, want = append(codes, c.as.codes(t, each(v, func(x float64) float64 { return x / 255 }))), append(want, v)
			}
		}
		const w, h = 640, 360
		frame := paint(w, h, c.as.bits, codes)[:w*h*((c.as.bits+7)/8)] // the brightness, and no more
		spec, facts := convertSpec(t, ffprobe, patchFilm(t, ffmpeg, c.pixels, w, h, frame, c.tags, "grey.mkv", c.codec))
		spec.AudioTrack = -1
		if k := spec.Convert.Colour; facts.Pixels != c.pixels || !k.Grey || k.RGB || k.Full != c.as.full || k.Light != light {
			t.Errorf("%s: taken for %+v, by %+v", c.name, k, facts)
		}
		for _, way := range ways {
			for _, lines := range []int{h, h / 2} {
				conv := *spec.Convert
				conv.Tone, conv.W, conv.H, spec.Convert = way, w*lines/h, lines, &conv
				got := shown(t, ffmpeg, ffprobe, spec, len(want))
				worst, at := furthest(got, want)
				t.Logf("%s, way %d, at %d lines: furthest off by %.1f of 255: %.0f shown as %.1f", c.name, way, lines, worst, want[at][0], got[at])
				if worst > off {
					t.Errorf("%s, way %d, at %d lines: a grey of %.0f is shown as %.1f\nthe film: %+v", c.name, way, lines, want[at][0], got[at], facts)
				}
			}
		}
	}
}

// pq is how much of the highest number HDR10 stores for so many nits.
func pq(nits float64) float64 {
	const m1, m2, c1, c2, c3 = 2610.0 / 16384, 2523.0 / 32, 3424.0 / 4096, 2413.0 / 128, 2392.0 / 128
	y := math.Pow(max(nits, 0)/10000, m1)
	return math.Pow((c1+c2*y)/(1+c3*y), m2)
}

// hlgScene is the light in front of the camera that HLG shows as light of so
// many nits on a screen of 1,000: the screen raises the brightness to the
// power of 1.2, and the three colours with it.
func hlgScene(nits rgb) rgb {
	bright := in2020.kr*nits[0] + (1-in2020.kr-in2020.kb)*nits[1] + in2020.kb*nits[2]
	return each(nits, func(x float64) float64 {
		if x <= 0 {
			return 0
		}
		return x / 1000 * math.Pow(bright/1000, 1/1.2-1)
	})
}

// hlg is how much of the highest number HLG stores for it.
func hlg(nits rgb) rgb {
	return each(hlgScene(nits), func(scene float64) float64 {
		if scene <= 1.0/12 {
			return math.Sqrt(3 * scene)
		}
		const a, b, c = 0.17883277, 0.28466892, 0.55991073
		return min(1, a*math.Log(12*scene-b)+c)
	})
}

// greys are how bright HDR is at so many nits, and what a grey of that
// brightness is to come out as, of 255 (see "How HDR is brought down").
var greys = []struct{ nits, shown float64 }{
	{0, 0}, {1, 28}, {5, 55}, {10, 73}, {20, 97}, {50, 142}, {100, 183}, {150, 201},
	{203, 213}, {300, 225}, {400, 232}, {600, 240}, {1000, 246}, {2000, 251}, {4000, 254}, {10000, 255},
}

// Every way of making HDR normal that the ffmpeg here has.
func toneWays(t *testing.T, l Light) (ways []Tone) {
	t.Helper()
	a := abilitiesHere(t)
	if a.Tonemapx {
		ways = append(ways, ToneTonemapx)
	}
	if a.Zscale && a.Tonemap && l != DolbyVision {
		ways = append(ways, ToneZscale)
	}
	if len(ways) == 0 {
		t.Fatal("this ffmpeg cannot make HDR normal")
	}
	return ways
}

// Made normal, HDR has greys that are grey, get lighter as the film does and
// never darker, up to the brightest there can be; and the colours of things
// are the colours of things.
func TestHDRIsShownAsNormalColour(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	to2020, back := between(xy709, xy2020), between(xy2020, xy709)
	for _, c := range []struct {
		name  string
		light Light
		as    space
		trc   string
		file  string
		codec []string
	}{
		{"HDR10", PQ, in2020, "smpte2084", "hdr10.mkv", asFFV1},
		{"HDR10 in full range", PQ, in2020.with(func(s *space) { s.full = true }), "smpte2084", "full.mkv", asHEVC},
		{"HLG", HLG, in2020, "arib-std-b67", "hlg.mkv", asFFV1},
		// The same in Dolby Vision 8.4: HLG with notes for those who know them.
		{"what an iPhone records", HLG, in2020, "arib-std-b67", "iphone.mp4", asHEVC},
	} {
		// The greys, and then the colours of things under a light that makes
		// white paper 203 nits, as films have it.
		var nits []rgb
		for _, g := range greys {
			nits = append(nits, rgb{g.nits, g.nits, g.nits})
		}
		for _, v := range visible[8:] {
			nits = append(nits, to2020(each(v, func(x float64) float64 { return 203 * toLight(x/255) })))
		}
		var codes [][3]uint16
		for i, v := range nits {
			if c.light == HLG {
				nits[i] = each(v, func(x float64) float64 { return min(x, 1000) }) // there is no more in it
				codes = append(codes, c.as.codes(t, hlg(nits[i])))
			} else {
				codes = append(codes, c.as.codes(t, each(v, pq)))
			}
		}
		film := patchFilm(t, ffmpeg, "yuv420p10le", 320, 180, paint(320, 180, 10, codes),
			"setparams=color_primaries=bt2020:color_trc="+c.trc+":colorspace=bt2020nc:range="+map[bool]string{false: "tv", true: "pc"}[c.as.full], c.file, c.codec)
		if strings.HasSuffix(c.file, "mp4") {
			sayDolby(t, film, 8, 4)
		}
		spec, facts := convertSpec(t, ffprobe, film)
		spec.AudioTrack = -1
		if spec.Convert.Colour.Light != c.light || spec.Convert.Colour.Full != c.as.full || (facts.DoVi == 8 && facts.DoViBase == 4) != strings.HasSuffix(c.file, "mp4") {
			t.Errorf("%s: taken for %+v, by %+v", c.name, spec.Convert.Colour, facts)
		}
		for _, way := range toneWays(t, c.light) {
			// What each is to be shown as, and how far off it may be: a few
			// steps, except that tonemapx has a curve of its own for HLG (see
			// hlgTonemapx).
			offGrey, offColour := 2.0, 4.0
			if c.light == HLG && way == ToneTonemapx {
				offGrey, offColour = 14, 18
			}
			var want []rgb
			for _, v := range nits {
				if c.light == HLG && way == ToneZscale {
					// The screen's part in HLG goes by how bright a colour is.
					// zscale takes a short cut and has it go by red, green and
					// blue, each for itself: strong colours get a little stronger.
					v = each(hlgScene(v), func(x float64) float64 { return 1000 * math.Pow(x, 1.2) })
				}
				want = append(want, normalOf(v, back))
			}
			conv := *spec.Convert
			conv.Tone, spec.Convert = way, &conv
			got := shown(t, ffmpeg, ffprobe, spec, len(nits))
			n := len(greys)
			for i, g := range greys {
				if d := want[i][1] - g.shown; g.nits <= 1000 && math.Abs(d) > 1 {
					t.Errorf("the curve has %.0f nits come out as %.1f, and it is said to be %.0f", g.nits, want[i][1], g.shown)
				}
				if v := got[i]; max(v[0], v[1], v[2])-min(v[0], v[1], v[2]) > 2 {
					t.Errorf("%s, way %d: a grey of %.0f nits is shown with a tint: %.1f", c.name, way, g.nits, v)
				}
				if i > 0 && got[i][1] < got[i-1][1]-0.5 {
					t.Errorf("%s, way %d: %.0f nits are shown darker (%.1f) than %.0f nits (%.1f)", c.name, way, g.nits, got[i][1], greys[i-1].nits, got[i-1][1])
				}
			}
			worst, at := furthest(got[:n], want[:n])
			worstColour, atColour := furthest(got[n:], want[n:])
			t.Logf("%s, way %d: the grey furthest off is that of %.0f nits, by %.1f; the colour, %.0f shown as %.0f, by %.1f", c.name, way, greys[at].nits, worst, want[n+atColour], got[n+atColour], worstColour)
			if worst > offGrey || worstColour > offColour {
				t.Errorf("%s, way %d: a grey of %.0f nits is shown as %.1f, want %.0f give or take %.0f; a colour that should be shown as %.0f, as %.1f, which is to be no further off than %.0f",
					c.name, way, greys[at].nits, got[at], want[at], offGrey, want[n+atColour], got[n+atColour], offColour)
			}
		}
	}
}

// normalOf is what light of so many nits, in BT.2020's colours, is to be
// shown as on an ordinary screen: the curve of "How HDR is brought down",
// written out. The strongest of the three colours is brought down by it, and
// the other two by as much.
func normalOf(nits rgb, to709 func(rgb) rgb) rgb {
	const knee, most = 0.3, 10000.0 / 203
	v := each(nits, func(x float64) float64 { return max(x, 0) / 203 })
	if top := max(v[0], v[1], v[2]); top > knee {
		a := -knee * knee * (most - 1) / (knee*knee - 2*knee + most)
		b := (knee*knee - 2*knee*most + most) / (most - 1)
		down := (b*b + 2*b*knee + knee*knee) / (b - a) * (top + a) / (top + b) / top
		v = each(v, func(x float64) float64 { return x * down })
	}
	return each(to709(v), func(x float64) float64 { return 255 * math.Pow(min(1, max(0, x)), 1/2.4) })
}
