package subs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Matiaspnyhus/Local-media-project/internal/subs/substest"
)

// The package comment says how a later step puts a track into the film's
// picture. These tests do it just so, with what Extract left and nothing
// else, and look at where in the picture the captions are, and when.

// burnt has the converter put track n into the picture of a film, w by h
// pixels, from a moment of the film on, the way the package comment says. It
// returns count pictures, two for each second, the first a quarter of a
// second after that moment, so that none is within a few pictures of the
// moment a caption comes or goes. The film's own picture is painted grey.
func burnt(t *testing.T, tl Tools, film, dir string, res Result, n int, fromMs int64, w, h, count int) (pictures [][]byte) {
	t.Helper()
	clock := func(ms int64) string { return fmt.Sprintf("%d.%03d", ms/1000, ms%1000) }
	track, ok := res.Track(n)
	if !ok || !track.Done {
		t.Fatalf("there is no track %d to put into the picture: %+v", n, track)
	}
	a := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
	if at := fromMs - 2000 - res.StartMs; at > 0 {
		a = append(a, "-ss", clock(at), "-noaccurate_seek")
	}
	a = append(a, "-i", film)
	picture := fmt.Sprintf("fps=24:start_time=%s,trim=start=%s,scale=%d:%d:flags=bicubic,setsar=1,drawbox=c=gray:t=fill", clock(fromMs+250), clock(fromMs+200), w, h)
	const some = `,select=not(mod(n\,12))`
	switch track.Kind {
	case Styled:
		a = append(a, "-map", "0:v:0", "-vf", picture+",subtitles=f="+track.File+":fontsdir=fonts,format=yuv420p"+some)
	case Picture:
		a = append(a, "-canvas_size", fmt.Sprintf("%dx%d", track.Width, track.Height))
		if at := fromMs - 120000 - track.JumpBaseMs(); at > 0 {
			a = append(a, "-ss", clock(at))
		}
		size := fmt.Sprintf("scale=%d:%d", w, h)
		if strings.HasSuffix(track.File, ".sup") {
			size += ":force_original_aspect_ratio=decrease"
		}
		a = append(a, "-i", track.File, "-filter_complex",
			"[0:v:0]"+picture+"[v];[1:s:0]"+size+"[s];[v][s]overlay=(W-w)/2:(H-h)/2:eof_action=pass,format=yuv420p"+some+"[o]", "-map", "[o]")
	}
	cmd := exec.Command(tl.FFmpeg, append(a, "-copyts", "-fps_mode", "passthrough", "-frames:v", strconv.Itoa(count), "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")...)
	cmd.Dir = dir
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil || len(out) != count*w*h*3 {
		t.Fatalf("putting track %d into the picture: %v, %d bytes for %d pictures\n%s", n, err, len(out), count, said.String())
	}
	for ; len(out) > 0; out = out[w*h*3:] {
		pictures = append(pictures, out[:w*h*3])
	}
	return pictures
}

// drawn is the part of a grey picture in which there is something else, and
// the colour in its middle.
func drawn(picture []byte, w int) (where image.Rectangle, c color.NRGBA) {
	for i := 0; i < len(picture); i += 3 {
		if far(picture[i], 128) || far(picture[i+1], 128) || far(picture[i+2], 128) {
			x, y := i/3%w, i/3/w
			where = where.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	at := ((where.Min.Y+where.Max.Y)/2*w + (where.Min.X+where.Max.X)/2) * 3
	return where, color.NRGBA{picture[at], picture[at+1], picture[at+2], 255}
}

func far(a, b byte) bool { return max(a, b)-min(a, b) > 40 }

// placed says whether a caption is where it is wanted, give or take the
// pixels that bringing it to another size costs.
func placed(got, want image.Rectangle) bool {
	near := func(a, b int) bool { return max(a, b)-min(a, b) <= 3 }
	return got.Empty() == want.Empty() && near(got.Min.X, want.Min.X) && near(got.Min.Y, want.Min.Y) && near(got.Max.X, want.Max.X) && near(got.Max.Y, want.Max.Y)
}

// checkBurnt compares the pictures that burnt returns with what they are to
// show: captions made for a picture of canvas pixels, which fills the
// film's picture if stretched is set, and otherwise keeps its shape and is
// as large as fits.
func checkBurnt(t *testing.T, what string, pictures [][]byte, fromMs int64, w, h int, captions []substest.Caption, canvas image.Point, stretched, colours bool) {
	t.Helper()
	sx, sy := float64(w)/float64(canvas.X), float64(h)/float64(canvas.Y)
	if !stretched {
		sx = min(sx, sy)
		sy = sx
	}
	left, top := (float64(w)-sx*float64(canvas.X))/2, (float64(h)-sy*float64(canvas.Y))/2
	seen := 0
	for i, p := range pictures {
		at := fromMs + 250 + int64(i)*500
		var want image.Rectangle
		var c color.NRGBA
		for _, caption := range captions {
			if at > caption.StartMs && at < caption.EndMs {
				place := func(v int, scale, off float64) int { return int(math.Round(off + scale*float64(v))) }
				want = image.Rect(place(caption.X, sx, left), place(caption.Y, sy, top), place(caption.X+caption.W, sx, left), place(caption.Y+caption.H, sy, top))
				c = caption.Colour
				seen++
			}
		}
		got, is := drawn(p, w)
		if !placed(got, want) {
			t.Errorf("%s, %d ms into the film: something is drawn at %v, want %v", what, at, got, want)
		} else if colours && !want.Empty() && (far(is.R, c.R) || far(is.G, c.G) || far(is.B, c.B)) {
			t.Errorf("%s, %d ms into the film: the caption is %v, want %v", what, at, is, c)
		}
	}
	if seen == 0 || seen == len(pictures) {
		t.Errorf("%s: this tests nothing: %d of %d pictures are to have a caption", what, seen, len(pictures))
	}
}

// manyCaptions are captions for a picture of w by h pixels, in four places
// and three colours by turns: one every four seconds from one moment to
// another, each up for two and a half.
func manyCaptions(w, h int, fromMs, toMs int64) (list []substest.Caption) {
	for start := fromMs; start <= toMs; start += 4000 {
		i := len(list)
		list = append(list, substest.Caption{StartMs: start, EndMs: start + 2500, X: w/10 + i%2*w/2, Y: h*8/10 - i/2%2*h*6/10, W: w / 4, H: h / 10,
			Colour: []color.NRGBA{{255, 255, 0, 255}, {255, 255, 255, 255}, {0, 0, 0, 255}}[i%3]})
	}
	return list
}

// madeBurnFilm makes a film for these tests out of picture options and
// picture tracks. Each track is a disc's, given as what it is turned into
// ("copy", "dvdsub", "dvbsub") and the captions.
func madeBurnFilm(t *testing.T, tl Tools, name string, picture []string, encode []string, seconds int, tracks ...func() (codec string, sup []byte)) string {
	t.Helper()
	dir := t.TempDir()
	a := append([]string{"-hide_banner", "-loglevel", "error", "-y", "-copyts"}, picture...)
	maps, codecs := []string{"-map", "0:v"}, []string{}
	for i, track := range tracks {
		codec, sup := track()
		if codec != "copy" {
			a = append(a, "-fix_sub_duration")
		}
		a = append(a, "-i", written(t, fmt.Sprintf("in%d.sup", i), sup))
		maps = append(maps, "-map", strconv.Itoa(i+1)+":s")
		codecs = append(codecs, "-c:s:"+strconv.Itoa(i), codec)
	}
	path := filepath.Join(dir, name)
	a = append(append(append(append(a, maps...), encode...), codecs...), "-t", strconv.Itoa(seconds), path)
	made(t, tl, a...)
	return path
}

// A jump to the last minutes of a film, into a moment at which a caption is
// up already: it is there from the first picture on, and it and those after
// it are in their places, for each sort of picture track, also when the
// track's first caption comes late (ffmpeg counts from there in one of the
// sorts). The disc's track was made for a larger picture of another shape
// than the film's, as when a film has lost the black bars its disc had, and
// keeps its shape; the DVD's and the broadcast's were made for a picture
// that is stored narrower than it is shown, and are stretched as that is.
func TestPictureTracksArePutIntoThePictureAfterAJump(t *testing.T) {
	tl := tools(t)
	const seconds = 600
	disc, dvd := manyCaptions(1920, 1080, 200000, seconds*1000-6000), manyCaptions(720, 576, 200000, seconds*1000-6000)
	film := madeBurnFilm(t, tl, "long.mkv", []string{"-f", "lavfi", "-i", "color=c=green:size=480x200:rate=2:duration=" + strconv.Itoa(seconds)},
		[]string{"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-g", "8"}, seconds,
		func() (string, []byte) { return "copy", pgs(t, 1920, 1080, disc) },
		func() (string, []byte) { return "dvdsub", pgs(t, 720, 576, dvd) },
		func() (string, []byte) { return "dvbsub", pgs(t, 720, 576, dvd) })
	dir, res, _ := extracted(t, tl, film)
	if len(res.Tracks) != 3 || res.Tracks[0].File != "p0.sup" || res.Tracks[1].File != "p1.mks" || res.Tracks[2].File != "p2.mks" {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	const w, h = 480, 200
	for _, from := range []int64{197000, 201000, 581000} { // the last two are a second into a caption's time
		for n, track := range res.Tracks {
			captions, canvas := disc, image.Pt(1920, 1080)
			if n > 0 {
				captions, canvas = dvd, image.Pt(720, 576)
			}
			if track.Width != canvas.X || track.Height != canvas.Y {
				t.Errorf("track %d is said to be made for %d by %d", n, track.Width, track.Height)
			}
			// The last of these go past the end of the track, to that of the film.
			checkBurnt(t, fmt.Sprintf("%s from %d ms", track.File, from), burnt(t, tl, film, dir, res, n, from, w, h, 36), from, w, h, captions, canvas, n > 0, true)
		}
	}
}

// A DVD's track as it is in a file from the disc: nothing in it says what
// size of picture it was made for, and its captions are out of place, or
// out of shape, if that is not worked out from the film's picture and told
// to the converter. Here that is a wide film from an American disc.
func TestADVDTrackIsPutWhereItBelongs(t *testing.T) {
	tl := tools(t)
	captions := manyCaptions(720, 480, 6000, 14000)
	film := madeBurnFilm(t, tl, "disc.vob", []string{"-f", "lavfi", "-i", "color=c=green:size=720x480:rate=30000/1001:duration=18"},
		[]string{"-c:v", "mpeg2video", "-aspect", "16:9", "-g", "15"}, 18, func() (string, []byte) { return "dvdsub", pgs(t, 720, 480, captions) })
	dir, res, _ := extracted(t, tl, film)
	if len(res.Tracks) != 1 || res.Tracks[0].File != "p0.mks" || res.Tracks[0].Width != 720 || res.Tracks[0].Height != 480 {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	// Such a file has the picture's first moment a little after zero, and
	// everything else with it.
	shift := res.Tracks[0].FirstMs - captions[0].StartMs
	for i := range captions {
		captions[i].StartMs += shift
		captions[i].EndMs += shift
	}
	from := captions[0].StartMs + 1000
	// (Its colours are kept elsewhere on the disc. The converter guesses.)
	checkBurnt(t, "a DVD's track", burnt(t, tl, film, dir, res, 0, from, 640, 360, 16), from, 640, 360, captions, image.Pt(720, 480), true, false)
}

// A TV recording's clock starts hours in, and its captions are drawn for the
// size of its picture.
func TestABroadcastsTrackIsPutWhereItBelongs(t *testing.T) {
	tl := tools(t)
	captions := manyCaptions(1920, 1080, 6000, 14000)
	film := madeBurnFilm(t, tl, "recording.ts", []string{"-f", "lavfi", "-i", "color=c=green:size=640x360:rate=25:duration=18"},
		[]string{"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-g", "25", "-output_ts_offset", "36000", "-f", "mpegts"}, 18, func() (string, []byte) { return "dvbsub", pgs(t, 1920, 1080, captions) })
	dir, res, _ := extracted(t, tl, film)
	if len(res.Tracks) != 1 || res.Tracks[0].File != "p0.mks" || res.Tracks[0].Width != 1920 || res.Tracks[0].Height != 1080 || res.StartMs < 36000000 {
		t.Fatalf("starting at %d ms, tracks: %+v", res.StartMs, res.Tracks)
	}
	shift := res.Tracks[0].FirstMs - captions[0].StartMs
	for i := range captions {
		captions[i].StartMs += shift
		captions[i].EndMs += shift
	}
	from := captions[0].StartMs + 1000
	checkBurnt(t, "a broadcast's track", burnt(t, tl, film, dir, res, 0, from, 640, 360, 16), from, 640, 360, captions, image.Pt(1920, 1080), true, true)
}

// boxFont is a font of one letter, "X", which is a square as high and wide
// as the font's size: with it, how large something is drawn and where does
// not depend on the machine, and whether it was drawn with it is easy to
// see.
func boxFont(family string) []byte {
	be := func(values ...any) []byte {
		var b bytes.Buffer
		for _, v := range values {
			// Most of a font's numbers are two bytes long.
			switch n := v.(type) {
			case int:
				v = int16(n)
			case rune:
				v = int16(n)
			}
			binary.Write(&b, binary.BigEndian, v)
		}
		return b.Bytes()
	}
	var names, words []byte
	for _, name := range []struct {
		id   int
		text string
	}{{1, family}, {2, "Regular"}, {4, family}, {6, strings.ReplaceAll(family, " ", "")}} {
		text := be(utf16.Encode([]rune(name.text)))
		names = append(names, be(3, 1, 0x409, name.id, len(text), len(words))...)
		words = append(words, text...)
	}
	// The square: one outline of four points.
	square := be(1, 0, 0, 1000, 1000, 3, 0, uint32(0x01010101), 0, 1000, 0, -1000, 0, 0, 1000, 0)
	tables := []struct {
		tag  string
		body []byte
	}{
		{"OS/2", be(0, 1000, 400, 5, 0, make([]byte, 20), 50, 250, 0, make([]byte, 26), []byte("TEST"), 0x40, 'X', 'X', 1000, 0, 0, 1000, 0)},
		{"cmap", be(0, 1, 3, 1, uint32(12), 4, 32, 0, 4, 4, 1, 0, 'X', -1, 0, 'X', -1, 1-'X', 1, 0, 0)},
		{"glyf", square},
		{"head", be(1, 0, 1, 0, uint32(0), uint32(0x5F0F3CF5), 0, 1000, uint64(0), uint64(0), 0, 0, 1000, 1000, 0, 8, 2, 0, 0)},
		{"hhea", be(1, 0, 1000, 0, 0, 1000, 0, 0, 1000, 1, 0, 0, 0, 0, 0, 0, 0, 1)},
		{"hmtx", be(1000, 0, 0)},
		{"loca", be(0, 0, len(square)/2)},
		{"maxp", be(1, 0, 2, 4, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0)},
		{"name", append(be(0, 4, 6+len(names)), append(names, words...)...)},
		{"post", be(3, 0, uint32(0), -100, 50, uint32(0), uint32(0), uint32(0), uint32(0), uint32(0))},
	}
	head := be(1, 0, len(tables), 128, 3, 16*len(tables)-128)
	var bodies []byte
	for _, table := range tables {
		for len(table.body)%4 != 0 {
			table.body = append(table.body, 0)
		}
		var sum uint32
		for i := 0; i < len(table.body); i += 4 {
			sum += binary.BigEndian.Uint32(table.body[i:])
		}
		head = append(head, be([]byte(table.tag), sum, uint32(12+16*len(tables)+len(bodies)), uint32(len(table.body)))...)
		bodies = append(bodies, table.body...)
	}
	return append(head, bodies...)
}

// A styled track is drawn into the picture at the time the film has it, in
// its place, and with the font the film brings along for it, after a jump
// too.
func TestAStyledTrackIsDrawnWithTheFilmsFont(t *testing.T) {
	tl := tools(t)
	canDraw(t, tl)
	dir := t.TempDir()
	for name, content := range map[string][]byte{
		"box": boxFont("Film Test Box"),
		"in.ass": append([]byte("[Script Info]\nScriptType: v4.00+\nPlayResX: 320\nPlayResY: 180\n\n[V4+ Styles]\n"+
			"Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n"+
			"Style: Default,Film Test Box,40,&H00FFFFFF,&H00FFFFFF,&H00FFFFFF,&H00FFFFFF,0,0,0,0,100,100,0,0,1,0,0,7,0,0,0,1\n"+linesBegin),
			lines(`Dialogue: 0,0:00:02.00,0:00:04.50,Default,,0,0,0,,{\pos(100,60)}XXX`, `Dialogue: 0,0:00:06.00,0:00:08.50,Default,,0,0,0,,{\pos(20,20)}X`)...),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	film := filepath.Join(dir, "styled.mkv")
	made(t, tl, "-f", "lavfi", "-i", "color=c=green:size=320x180:rate=24:duration=11", "-i", filepath.Join(dir, "in.ass"), "-map", "0:v", "-map", "1:s",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:s", "ass",
		"-attach", filepath.Join(dir, "box"), "-metadata:s:t:0", "mimetype=font/ttf", "-metadata:s:t:0", "filename=Box.ttf", film)
	out, res, _ := extracted(t, tl, film)
	if len(res.Fonts) != 1 || res.Fonts[0].File != "fonts/f0" || len(res.Tracks) != 1 || res.Tracks[0].File != "s0.ass" {
		t.Fatalf("fonts %+v, tracks %+v", res.Fonts, res.Tracks)
	}
	for _, from := range []int64{0, 3000} {
		pictures := burnt(t, tl, film, out, res, 0, from, 640, 360, 14)
		// Twice as large as in the script, like the picture.
		checkBurnt(t, fmt.Sprintf("a styled track from %d ms", from), pictures, from, 640, 360, []substest.Caption{
			{StartMs: 2000, EndMs: 4500, X: 100, Y: 60, W: 120, H: 40, Colour: color.NRGBA{255, 255, 255, 255}},
			{StartMs: 6000, EndMs: 8500, X: 20, Y: 20, W: 40, H: 40, Colour: color.NRGBA{255, 255, 255, 255}},
		}, image.Pt(320, 180), true, true)
		// The letters are squares, with nothing left out of them.
		p := pictures[(3250-from)/500]
		for y := 124; y < 196; y++ {
			for x := 204; x < 436; x++ {
				if far(p[(y*640+x)*3], 255) {
					t.Fatalf("from %d ms: the letters are not drawn with the film's font: there is a gap at %d,%d", from, x, y)
				}
			}
		}
	}
}
