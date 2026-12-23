package hwprobe

import (
	"fmt"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
)

// The test never opens a film of the owner's. It makes its own: five short
// ones that are converted in every way the card offers, and twelve tiny ones
// that only show which formats a card can decode.
//
// What they look like is chosen so that faults show (docs/design/M4-hardware.md,
// 3.3, has the whole reasoning):
//
//   - the noise makes every frame differ from the next. Its seed is fixed, so
//     the same pictures are drawn every time and two reports can be compared;
//   - the picture turns negative every 1.3 seconds. An encoder that adds key
//     frames of its own at changes of scene does so here, and a picture that is
//     one frame late is plainly another picture;
//   - the films' own key frames never fall where the program cuts.

// Every test film has the frame rate of cinema films.
const (
	rateNum, rateDen = 24000, 1001
	rate             = "24000/1001"
)

const (
	moving = "noise=alls=12:allf=t:all_seed=1,negate=enable='lt(mod(t,2.6),1.3)'"
	// calm keeps the HDR films inside what an ordinary screen can show. That is
	// where the ways of making HDR normal can be compared at all: beyond it each
	// has its own taste.
	calm = "lutyuv=y=64+(val-64)*0.62:u=512+(val-512)*0.35:v=512+(val-512)*0.35"
)

// light is how a film stores brightness.
type light int

const (
	ordinary light = iota
	pq             // the HDR of films
	hlg            // the HDR of television, and of what iPhones record
)

// film is one of the five, with everything the test has to know about it. The
// times are in milliseconds on the film's own clock.
type film struct {
	id, file      string
	width, height int // as it is stored
	seconds       int
	light         light
	encode        string   // the words it is stored with
	needs         []string // the encoder that takes

	// What a film made by these words looks like. Known beforehand, so that the
	// cuts are the same in every report, and looked at after the film was made.
	frames           int
	first, last, end int64
	clockStart       int64 // where the file's own clock starts, which jumps are counted from

	jump int   // the chunk the second run of every path begins with; 0 for no such run
	lead int64 // how long before that chunk the run starts reading

	w, h int // what it is converted to
	maxK int // and the most that may take, in thousands of bits a second

	// makeLimit is for making it behind everything else the PC does. If that is
	// not enough it is made once more, in its turn and in twice the time.
	makeLimit, runLimit time.Duration

	// Worked out from the above by the program's own arithmetic (see plan).
	cuts, targets []int64
	anchor        int64
}

// usualFilms is the table of 3.3.
func usualFilms() map[string]*film {
	const x265 = "-c:v libx265 -preset ultrafast -b:v %s -x265-params keyint=48:min-keyint=48:scenecut=0:bframes=2:%srepeat-headers=1:log-level=error -f matroska"
	return plan(
		&film{id: "sdr", file: "sdr.mkv", width: 1920, height: 1080, seconds: 10, needs: []string{"libx264"},
			encode: "-c:v libx264 -preset veryfast -b:v 8000k -maxrate 12000k -bufsize 16000k -profile:v high -g 50 -keyint_min 50 -sc_threshold 0 -bf 2 -f matroska",
			frames: 240, first: 0, last: 9968, end: 10010, jump: 2, lead: 2000, w: 1920, h: 1080, maxK: 10000,
			makeLimit: 45 * time.Second, runLimit: 45 * time.Second},
		&film{id: "hdr", file: "hdr.mkv", width: 3840, height: 2160, seconds: 6, light: pq, needs: []string{"libx265", "tonemapx"},
			encode: fmt.Sprintf(x265, "25000k", "hdr-opt=1:"),
			frames: 144, first: 0, last: 5964, end: 6006, jump: 1, lead: 2000, w: 1920, h: 1080, maxK: 10000,
			makeLimit: 90 * time.Second, runLimit: 60 * time.Second},
		&film{id: "hlg", file: "hlg.mkv", width: 1280, height: 720, seconds: 3, light: hlg, needs: []string{"libx265", "tonemapx"},
			encode: fmt.Sprintf(x265, "6000k", ""),
			frames: 72, first: 0, last: 2961, end: 3003, w: 1280, h: 720, maxK: 5000,
			makeLimit: 30 * time.Second, runLimit: 45 * time.Second},
		// Key frames five and a half seconds apart: a jump begins at the one before
		// the place it is for, and everything from there on has to be decoded first.
		&film{id: "far", file: "far.mkv", width: 1280, height: 720, seconds: 14, needs: []string{"libx264"},
			encode: "-c:v libx264 -preset veryfast -b:v 4000k -maxrate 6000k -bufsize 8000k -profile:v high -g 132 -keyint_min 132 -sc_threshold 0 -bf 2 -f matroska",
			frames: 336, first: 0, last: 13972, end: 14014, jump: 4, lead: 2000, w: 1280, h: 720, maxK: 5000,
			makeLimit: 30 * time.Second, runLimit: 45 * time.Second},
		// The same in a kind of file that has no list of its key frames, as
		// recordings from television: a jump has to start reading long before the
		// place. Such films are never decoded on the card (1.5), so this one is only
		// for the path where the card does nothing but encode.
		&film{id: "gaps", file: "gaps.ts", width: 1280, height: 720, seconds: 14, needs: []string{"libx264"},
			encode: "-c:v libx264 -preset veryfast -b:v 4000k -maxrate 6000k -bufsize 8000k -profile:v high -g 144 -keyint_min 144 -sc_threshold 0 -bf 2 -f mpegts",
			frames: 336, first: 1483, last: 15456, end: 15497, clockStart: 1483, jump: 3, lead: 6506, w: 1280, h: 720, maxK: 5000,
			makeLimit: 30 * time.Second, runLimit: 45 * time.Second},
	)
}

// plan has the program itself work out where each film is cut. This is the one
// thing the package takes from the rest of the program.
func plan(films ...*film) map[string]*film {
	all := map[string]*film{}
	for _, f := range films {
		g, c := hls.Lattice(f.first, f.last, f.end, rateNum, rateDen)
		f.cuts, f.targets, f.anchor = g.Cuts, c.Targets, c.AnchorMs
		all[f.id] = f
	}
	return all
}

// filmOrder is the order the films are made in, which is also the order they
// are listed in wherever all of them are.
var filmOrder = []string{"sdr", "hdr", "far", "gaps", "hlg"}

// inBT709 says of every frame that its colours are those of ordinary video. It
// is said of an ordinary film, and of every converted one.
const inBT709 = "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"

// colours are the words that say how a film's colours are meant. For HDR they
// have to be set where the film is drawn: as output options they do not reach
// the file. And they come first whenever a film is converted (see picture).
func (l light) colours() string {
	switch l {
	case pq:
		return "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv"
	case hlg:
		return "setparams=color_primaries=bt2020:color_trc=arib-std-b67:colorspace=bt2020nc:range=tv"
	}
	return inBT709
}

// source is what ffmpeg is told to draw.
func (f *film) source() string {
	s := fmt.Sprintf("testsrc2=size=%dx%d:rate=%s:duration=%d,%s", f.width, f.height, rate, f.seconds, moving)
	if f.light == ordinary {
		return s + ",format=yuv420p"
	}
	return s + ",format=yuv420p10le," + calm + "," + f.light.colours()
}

// sample is one of the tiny films for the decoding tables.
type sample struct {
	id, format string
	encode     string
	needs      string // the encoder that makes it
	interlaced bool   // each frame is two half-pictures, as in television
}

func (s sample) file() string { return "d-" + s.id + ".mkv" }

func (s sample) source() string {
	const noise = "noise=alls=12:allf=t:all_seed=1,"
	if s.interlaced {
		return "testsrc2=size=640x360:rate=48:duration=2," + noise + "interlace=scan=tff,format=" + s.format
	}
	return "testsrc2=size=640x360:rate=24:duration=2," + noise + "format=" + s.format
}

// samples are the formats a film may come in, as far as ffmpeg can make them.
// It cannot make VC-1, which is why the report always says "vc1" is not known.
var samples = []sample{
	{id: "h264-8", format: "yuv420p", encode: "-c:v libx264 -preset veryfast -b:v 1000k", needs: "libx264"},
	{id: "h264-10", format: "yuv420p10le", encode: "-c:v libx264 -preset veryfast -b:v 1000k", needs: "libx264"},
	{id: "h264-i", format: "yuv420p", encode: "-c:v libx264 -preset veryfast -b:v 1000k -flags +ilme+ildct -x264-params tff=1", needs: "libx264", interlaced: true},
	{id: "hevc-8", format: "yuv420p", encode: "-c:v libx265 -preset ultrafast -b:v 1000k -x265-params log-level=error", needs: "libx265"},
	{id: "hevc-10", format: "yuv420p10le", encode: "-c:v libx265 -preset ultrafast -b:v 1000k -x265-params log-level=error", needs: "libx265"},
	{id: "hevc-12", format: "yuv420p12le", encode: "-c:v libx265 -preset ultrafast -b:v 1000k -x265-params log-level=error", needs: "libx265"},
	{id: "vp9-8", format: "yuv420p", encode: "-c:v libvpx-vp9 -deadline realtime -cpu-used 8 -b:v 1000k", needs: "libvpx-vp9"},
	{id: "vp9-10", format: "yuv420p10le", encode: "-c:v libvpx-vp9 -deadline realtime -cpu-used 8 -b:v 1000k", needs: "libvpx-vp9"},
	{id: "av1-8", format: "yuv420p", encode: "-c:v libsvtav1 -preset 12 -b:v 1000k", needs: "libsvtav1"},
	{id: "av1-10", format: "yuv420p10le", encode: "-c:v libsvtav1 -preset 12 -b:v 1000k", needs: "libsvtav1"},
	{id: "mpeg2", format: "yuv420p", encode: "-c:v mpeg2video -b:v 2000k", needs: "mpeg2video"},
	{id: "mpeg4", format: "yuv420p", encode: "-c:v mpeg4 -b:v 1000k", needs: "mpeg4"},
}
