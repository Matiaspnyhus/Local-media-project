package hls

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// stepsOf returns the steps that a film's frames go through on the way to
// the encoder.
func stepsOf(t *testing.T, spec Spec) string {
	t.Helper()
	a := args(spec, 0)
	return a[slices.Index(a, "-filter_complex")+1]
}

// toEncoder returns the frames that the encoder is given, bare and one after
// the other.
func toEncoder(t *testing.T, ffmpeg string, spec Spec) []byte {
	t.Helper()
	return runFfmpeg(t, ffmpeg, nil, "-copyts", "-i", spec.Path, "-filter_complex", stepsOf(t, spec), "-map", "[v]", "-fps_mode", "passthrough", "-f", "rawvideo", "-")
}

// Television takes fifty half-pictures a second and stores two in each
// frame, the lines of one between the lines of the other. Converted, each
// frame is the picture that the first of its two halves was taken from,
// whichever half that is and wherever in the film it starts.
func TestHalfPicturesBecomeWholeOnes(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	// Four seconds in which everything moves: as fifty pictures a second,
	// which television makes its frames of, and every second one of those,
	// which is what is to come out.
	moving := func(from, to int) []string {
		return []string{"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=50:duration=4,scroll=horizontal=0.0125,trim=start_frame=" +
			fmt.Sprint(from) + ":end_frame=" + fmt.Sprint(to) + ",setpts=PTS-STARTPTS,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"}
	}
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	const second = "select=not(mod(n\\,2)),setpts=N/25/TB,format=yuv420p"
	runFfmpeg(t, ffmpeg, nil, append(moving(0, 200), "-vf", second, "-r", "25", "-c:v", "ffv1", in("moving.mkv"))...)

	// Lower lines first, as camcorders do it, in H.264.
	runFfmpeg(t, ffmpeg, nil, append(moving(0, 200), "-vf", "interlace=scan=bff:lowpass=0", "-c:v", "libx264", "-preset", "veryfast", "-x264-params", "bff=1:crf=12", "-pix_fmt", "yuv420p", in("lower.mkv"))...)
	// A recording that begins with a film, whose frames are whole, and goes
	// on with a match, upper lines first. All that a file can say about
	// itself it says about its beginning.
	mpeg2 := []string{"-c:v", "mpeg2video", "-g", "10", "-bf", "0", "-q:v", "2", "-pix_fmt", "yuv420p", "-f", "mpeg2video"}
	film := runFfmpeg(t, ffmpeg, nil, append(append(moving(0, 100), "-vf", second, "-r", "25"), append(mpeg2, "-")...)...)
	match := runFfmpeg(t, ffmpeg, nil, append(append(moving(100, 200), "-vf", "interlace=scan=tff:lowpass=0"), append(mpeg2, "-flags", "+ildct+ilme", "-")...)...)
	runFfmpeg(t, ffmpeg, append(film, match...), "-f", "mpegvideo", "-framerate", "25", "-i", "-", "-c", "copy", "-bsf:v", "setts=ts=N/(25*TB)", in("evening.ts"))

	able := abilitiesHere(t)
	without := able
	without.Bwdif = false
	for _, c := range []struct {
		name string
		says string // what the film says of itself
		from int    // the first frame made of two halves
	}{{"lower.mkv", "b", 0}, {"evening.ts", "progressive", 50}} {
		spec, facts := convertSpec(t, ffprobe, in(c.name))
		spec.AudioTrack = -1
		if !strings.HasPrefix(facts.FieldOrder, c.says) || !spec.Convert.Deinterlace {
			t.Errorf("%s: the frames are said to be %q, and half-pictures are made whole: %v", c.name, facts.FieldOrder, spec.Convert.Deinterlace)
		}
		whole, frames := convertedOnce(t, ffmpeg, spec), toEncoder(t, ffmpeg, spec)
		// Without the filter for it the film is converted all the same, and
		// it is said beforehand what it will look like.
		g, conv, err := Prepare(facts, without, at1080)
		o, errToo := Foresee(facts, without, at1080)
		if err != nil || errToo != nil || conv.Deinterlace || o.Combed != facts.Interlaced() {
			t.Fatalf("%s, without the filter for it: %v, %v; made whole: %v, said to be combed: %v", c.name, err, errToo, conv.Deinterlace, o.Combed)
		}
		spec.Grid, spec.Convert = g, &conv
		combed, untouched := convertedOnce(t, ffmpeg, spec), toEncoder(t, ffmpeg, spec)

		at := []int{c.from + 3, c.from + 20, c.from + 31, 96}
		good, bad := alike(t, ffmpeg, whole, in("moving.mkv"), at...), alike(t, ffmpeg, combed, in("moving.mkv"), at...)
		t.Logf("%s: frames %v are %.1f dB like the film as it was, and %.1f where nothing is done about the half-pictures", c.name, at, good, bad)
		for i := range at {
			if good[i] < 26 {
				t.Errorf("%s: frame %d still has something of a comb: %.1f dB like the film as it was", c.name, at[i], good[i])
			}
			if bad[i] > 23 {
				t.Errorf("%s: frame %d is no worse with its half-pictures left as they are (%.1f dB), so this proves nothing", c.name, at[i], bad[i])
			}
		}
		// One frame for each, and those that were whole already untouched.
		const size = 320 * 180 * 3 / 2
		if len(frames) != 100*size || len(untouched) != 100*size {
			t.Fatalf("%s: a film of 100 frames came out with %d, and with %d where nothing is done about the half-pictures", c.name, len(frames)/size, len(untouched)/size)
		}
		for n := range 100 {
			if same := bytes.Equal(frames[n*size:][:size], untouched[n*size:][:size]); same != (n < c.from) {
				t.Errorf("%s: frame %d comes out of the step as it went in: %v; half-pictures begin at frame %d", c.name, n, same, c.from)
				break
			}
		}
	}
}

// A cinema film on an American DVD, one that is not in step all through, and a
// series that is part film and part video, kept in Matroska files: every
// picture they have is shown, and those of the film stay equally long.
func TestNoPictureOfAnAmericanDVDIsLost(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	films := map[string]string{}
	for _, name := range []string{"dvdfilm", "dvdbroken", "dvdseries"} {
		films[name] = convertFilm(t, ffmpeg, name)
	}
	t.Parallel() // from here on: the films that several tests use are made one after the other
	for name, src := range films {
		spec, facts := convertSpec(t, ffprobe, src)
		spec.AudioTrack = -1
		out, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-count_packets", "-show_entries", "stream=nb_read_packets", "-of", "csv=p=0", src).Output()
		stored, _ := strconv.Atoi(strings.Trim(strings.TrimSpace(string(out)), ","))
		if err != nil || stored < 100 {
			t.Fatalf("%s: %q pictures (%v)", name, out, err)
		}
		// The rate it says it has, and every picture where that puts it.
		frames := func(spec Spec) (all, different int) {
			const size = 320 * 180 * 3 / 2
			b := toEncoder(t, ffmpeg, spec)
			for n := range len(b) / size {
				if n == 0 || !bytes.Equal(b[n*size:][:size], b[(n-1)*size:][:size]) {
					different++
				}
			}
			return len(b) / size, different
		}
		all, different := frames(spec)
		t.Logf("%s: of %d pictures %d are shown, in %d frames at %d/%d a second", name, stored, different, all, facts.RateNum, facts.RateDen)
		if different != stored {
			t.Errorf("%s: of %d pictures only %d are shown", name, stored, different)
		}
		if name == "dvdfilm" && all != stored {
			t.Errorf("%s: %d pictures are shown in %d frames, so they do not stay equally long", name, stored, all)
		}
		// Taken for what the file says it is, it does lose some.
		facts.RateNum, facts.RateDen, facts.HalfTicks = 30000, 1001, false
		g, conv, err := Prepare(facts, abilitiesHere(t), at1080)
		if err != nil {
			t.Fatal(err)
		}
		spec.Grid, spec.Convert = g, &conv
		if _, different := frames(spec); different >= stored {
			t.Errorf("%s: no picture is lost either way, so this proves nothing", name)
		}
	}
}

// Not even a film of a few pixels stops the converter, though one of its
// steps refuses pictures as small as that.
func TestAFilmOfAFewPixelsIsConverted(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	dir := t.TempDir()
	for _, size := range []string{"2x2", "4x4", "8x6", "14x16", "16x14", "16x16"} {
		film := filepath.Join(dir, size+".mkv")
		runFfmpeg(t, ffmpeg, nil, "-f", "lavfi", "-i", "color=gray:s="+size+":r=25:d=1,format=yuv420p", "-c:v", "rawvideo", film)
		spec, _ := convertSpec(t, ffprobe, film)
		spec.AudioTrack = -1
		if fmt.Sprintf("%dx%d", spec.Convert.W, spec.Convert.H) != size {
			t.Errorf("a film of %s is converted to %d by %d", size, spec.Convert.W, spec.Convert.H)
		}
		out, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-count_packets", "-show_entries", "stream=width,height,nb_read_packets", "-of", "csv=p=0:s=x", convertedOnce(t, ffmpeg, spec)).Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != size+"x25" {
			t.Errorf("a film of 25 frames of %s comes out as %q (%v)", size, got, err)
		}
	}
}

// A film whose frames are whole and whose colours are the usual ones goes
// through the steps meant for other films as if they were not there: what
// comes out is the same to the last byte as if it had only been made
// smaller.
func TestAnOrdinaryFilmIsOnlyMadeSmaller(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	src := convertFilm(t, ffmpeg, "film24")
	t.Parallel() // from here on: the films that several tests use are made one after the other
	spec, facts := convertSpec(t, ffprobe, src)
	spec.Convert.W, spec.Convert.H = 240, 134
	if c := spec.Convert; c.Deinterlace != abilitiesHere(t).Bwdif || c.Colour != (Colour{}) || c.Tone != NoTone {
		t.Errorf("%+v is converted as %+v, way %d, half-pictures made whole: %v", facts, c.Colour, c.Tone, c.Deinterlace)
	}
	for _, from := range []int{0, 2} {
		a := args(spec, from)
		got := runFfmpeg(t, ffmpeg, nil, a...)
		// The same command without all that is meant for others.
		at := slices.Index(a, "-filter_complex") + 1
		var plain []string
		for _, step := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(a[at], "[0:v:0]"), "[v]"), ",") {
			switch what, how, _ := strings.Cut(step, "="); what {
			case "fps", "trim", "scale", "setsar", "format":
				if how != "320:180:flags=bicubic:interl=-1" {
					plain = append(plain, step)
				}
			}
		}
		a[at] = "[0:v:0]" + strings.Join(plain, ",") + "[v]"
		if want := "[0:v:0]fps=24000/1001:start_time=0.000,scale=240:134:flags=bicubic,setsar=1,format=yuv420p[v]"; from == 0 && a[at] != want {
			t.Fatalf("only made smaller, the film goes through %s, want %s", a[at], want)
		}
		if at = slices.Index(a, "-reinit_filter:v"); at < 0 {
			t.Fatal("the steps may be built anew in mid-film")
		}
		a = slices.Delete(a, at, at+2)
		if want := runFfmpeg(t, ffmpeg, nil, a...); len(got) < 10000 || !bytes.Equal(got, want) {
			t.Errorf("begun at chunk %d: %d bytes, and %d if it is only made smaller, which are not the same", from, len(got), len(want))
		}
	}
}

// A phone held upright records a picture that lies on its side, and notes on
// the file how it is to be turned. Converted, the picture itself stands
// upright, at the size it had, and nothing tells the player to turn it once
// more.
func TestAClipThatIsToBeTurnedStandsUpright(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	const says = "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
	src := []string{"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=2"}
	runFfmpeg(t, ffmpeg, nil, append(src, "-vf", says, "-c:v", "libx264", "-preset", "veryfast", "-crf", "12", "-pix_fmt", "yuv420p", in("lying.mp4"))...)
	runFfmpeg(t, ffmpeg, nil, append(src, "-vf", "format=yuv420p10le,setparams=color_primaries=bt2020:color_trc=arib-std-b67:colorspace=bt2020nc:range=tv",
		"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "log-level=error:crf=12", "-tag:v", "hvc1", in("lying-hdr.mp4"))...)
	for _, c := range []struct {
		film, turn, by string // how far it is turned, against the clock, and the same as a step
		w, h           int
	}{
		{"lying", "-90", "transpose=clock", 180, 320}, {"lying", "90", "transpose=cclock", 180, 320}, {"lying", "180", "hflip,vflip", 320, 180},
		{"lying-hdr", "-90", "transpose=clock", 180, 320},
	} {
		what := c.film + " turned by " + c.turn
		film, upright := in(c.film+c.turn+".mp4"), in(c.film+c.turn+"-upright.mkv")
		runFfmpeg(t, ffmpeg, nil, "-display_rotation:v:0", c.turn, "-i", in(c.film+".mp4"), "-c", "copy", film)
		spec, facts := convertSpec(t, ffprobe, film)
		spec.AudioTrack = -1
		if facts.Rotation == 0 || spec.Convert.W != c.w || spec.Convert.H != c.h {
			t.Errorf("%s: read as turned by %d degrees, and converted to %d by %d, want %d by %d", what, facts.Rotation, spec.Convert.W, spec.Convert.H, c.w, c.h)
		}
		got := convertedOnce(t, ffmpeg, spec)
		// The film that says nothing about turning, turned first and then taken
		// through the same steps.
		runFfmpeg(t, ffmpeg, nil, "-i", in(c.film+".mp4"), "-vf", c.by+","+strings.TrimSuffix(strings.TrimPrefix(stepsOf(t, spec), "[0:v:0]"), "[v]"), "-c:v", "ffv1", upright)
		for i, v := range alike(t, ffmpeg, got, upright, 0, 20, 45) {
			if v < sameFrame {
				t.Errorf("%s: picture %d does not stand upright as it should (%.1f dB alike)", what, i, v)
			}
		}
		out, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height:stream_side_data=rotation:stream_tags=rotate", "-of", "csv=p=0", got).Output()
		if size := strings.TrimRight(strings.TrimSpace(string(out)), ","); err != nil || size != fmt.Sprintf("%d,%d", c.w, c.h) {
			t.Errorf("%s: what comes out is %q (%v), want %d by %d and nothing about turning", what, size, err, c.w, c.h)
		}
	}
}

// Some do away with black bars by a note in the file that the edges of its
// picture are not to be seen. An ffmpeg that goes by the note cuts them off,
// and an older one shows the bars. Converted, the film is what the ffmpeg here
// makes of it, and never what is left of the picture drawn out over the whole
// frame.
func TestAPictureWithoutItsBarsKeepsItsShape(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	runFfmpeg(t, ffmpeg, nil, "-f", "lavfi", "-i", "testsrc2=size=320x140:rate=25:duration=2", "-vf", "pad=320:180:0:20,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "12", "-pix_fmt", "yuv420p", in("bars.mkv"))
	// ffmpeg has no way to write that note, so it is put in the place of
	// those about the colours, which the picture has as well, with as much
	// nothing after it as is left over.
	film, err := os.ReadFile(in("bars.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	note := []byte{0x54, 0xBB, 0x81, 20, 0x54, 0xAA, 0x81, 20, 0xEC}
	at := bytes.Index(film, []byte{0x55, 0xB0})
	if at < 0 || at+3 > len(film) || int(film[at+2]&0x7f) < len(note) {
		t.Fatal("there is no room for the note where it was looked for")
	}
	left := int(film[at+2]&0x7f) + 3 - len(note) - 1
	copy(film[at:], append(append(note, 0x80|byte(left)), make([]byte, left)...))
	if err := os.WriteFile(in("noted.mkv"), film, 0o600); err != nil {
		t.Fatal(err)
	}
	size := func(p string) string {
		out, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0", "-show_entries", "frame=width,height", "-read_intervals", "%+#1", "-of", "csv=p=0:nk=1", p).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimRight(strings.TrimSpace(string(out)), ",")
	}
	// The film as this ffmpeg shows it.
	runFfmpeg(t, ffmpeg, nil, "-i", in("noted.mkv"), "-filter_complex", "[0:v:0]null[v]", "-map", "[v]", "-c:v", "ffv1", in("shown.mkv"))
	spec, facts := convertSpec(t, ffprobe, in("noted.mkv"))
	spec.AudioTrack = -1
	got := convertedOnce(t, ffmpeg, spec)
	want := size(in("shown.mkv"))
	t.Logf("this ffmpeg shows a picture of %s", want)
	if as := fmt.Sprintf("%d,%d", facts.Width, facts.Height); as != want || size(got) != want {
		t.Errorf("a picture of %s is taken for one of %s, and is one of %s once converted", want, as, size(got))
	}
	for i, v := range alike(t, ffmpeg, got, in("shown.mkv"), 0, 20, 45) {
		if v < sameFrame {
			t.Errorf("picture %d is another one once converted (%.1f dB alike)", i, v)
		}
	}
	if film, err := os.ReadFile(got); err != nil || bytes.Contains(film, []byte("clap")) || bytes.Contains(film, note[:3]) {
		t.Errorf("what is sent tells the player to cut off the edges once more (%v)", err)
	}
}
