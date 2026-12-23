package subs

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
	"github.com/Matiaspnyhus/Local-media-project/internal/subs/substest"
)

// Most of these tests run the real ffmpeg on small films made for the
// purpose, with the converter under test:
//
//	styled: 6 seconds with one styled track and four attachments: a font
//	        that says it is one, a cover picture, a font that does not say
//	        what it is, and something that is neither.
//	five:   8 seconds with five tracks, one of every sort a film can
//	        carry: styled, plain text, and pictures as on Blu-ray discs
//	        (PGS), on DVDs (VobSub) and in TV broadcasts (DVB).
//	late:   64 seconds with three picture tracks whose first caption comes
//	        20 seconds in.
//	recording: the late film as a TV recording keeps it (MPEG-TS), with a
//	        clock that starts ten hours in.
//	phone:  6 seconds as MP4 with the kind of text track MP4 files have.
//	streamed: the same as phone, with the list of what the file holds at
//	        its beginning (as files made for playing over a network have
//	        it), so that it can still be opened when its end is missing.
//	pieces: the same again, cut into pieces of a second each, as films are
//	        that are sent over a network: such a file can only be read from
//	        one piece to the next.
//	live:   6 seconds with a styled track, as a program that records what
//	        is being broadcast writes it: the file does not say how large
//	        or how long it is.
//	silent: 6 seconds of picture without sound, and two text tracks in the
//	        two text formats MKV files mostly hold.
//	bare:   6 seconds with no subtitles at all.
//	fonts:  6 seconds with a font and no subtitles.
//	hollow: the first four tenths of a second of five: all its tracks, and
//	        not one caption in any of them.
//	tail:   5 seconds with a styled track whose script goes on after its
//	        captions (programs for writing such scripts keep notes of
//	        their own there) and does not end with the end of a line.
//
// The rest use a stand-in for ffmpeg and ffprobe: this test program itself,
// started again with stand-in set, which then behaves as told (see
// standIn). They run on a machine that has neither.

// TestMain is where the stand-in takes over when this program was started
// as one.
func TestMain(m *testing.M) {
	if how := os.Getenv(standInVar); how != "" {
		standIn(how)
		return
	}
	code := m.Run()
	if filmDir != "" {
		os.RemoveAll(filmDir) // this run's own temporary folder
	}
	os.Exit(code)
}

func tools(t *testing.T) Tools {
	t.Helper()
	ffmpeg, ffprobe := probe.FindFFmpeg(), probe.Find()
	if ffmpeg == "" || ffprobe == "" {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatal("ffmpeg and ffprobe were not found, and LM_REQUIRE_FFMPEG says they must be")
		}
		t.Skip("ffmpeg and ffprobe are not installed here")
	}
	return Tools{FFmpeg: ffmpeg, FFprobe: ffprobe}
}

// What the test films are made of.

// script is a styled track with what real ones have: a spoken line with an
// instruction in the middle and a comma in it, a sign pinned to a place, a
// drawing, and a line that is the maker's note.
const script = `[Script Info]
ScriptType: v4.00+
PlayResX: 384
PlayResY: 288

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Test Font,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1
Style: Sign,Test Font,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,8,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:02.50,Default,,0,0,0,,Hello, {\i1}world{\i0}
Comment: 0,0:00:02.00,0:00:03.00,Default,,0,0,0,,a note to myself
Dialogue: 0,0:00:03.00,0:00:04.00,Sign,,0,0,0,,{\an8\pos(100,50)}Bakery
Dialogue: 1,0:00:03.00,0:00:04.00,Sign,,0,0,0,,{\p1}m 0 0 l 100 0 100 100 0 100{\p0}
`

// scriptWithTail has a section after its captions, and no line end at its
// very end.
const scriptWithTail = `[Script Info]
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Test Font,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,One
Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Two

[Aegisub Extradata]
Data: 0,e,a note the program keeps for itself`

const plain = `1
00:00:00,500 --> 00:00:01,500
First plain line

2
00:00:04,000 --> 00:00:05,000
<i>Second</i> plain line
`

// plainAsWebVTT is what a text track made from plain comes out as.
const plainAsWebVTT = "WEBVTT\n" +
	"\n00:00:00.500 --> 00:00:01.500\nFirst plain line\n" +
	"\n00:00:04.000 --> 00:00:05.000\n<i>Second</i> plain line\n"

// Things a film can say about itself that must never reach a command line
// or become a file name.
const (
	hostileTitle = `Styled, "full"; rm -rf / [x] 'y' -vf movie=/etc/passwd`
	hostileName  = `../../Evil Name.ttf`
)

var (
	// Stand-ins for fonts: what a font file begins with, and filler. No
	// program is asked to draw with them.
	fontA  = append([]byte{0, 1, 0, 0}, bytes.Repeat([]byte("a font that says it is one. "), 40)...)
	fontB  = append([]byte("OTTO"), bytes.Repeat([]byte("a font that does not say what it is. "), 40)...)
	cover  = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte("a cover picture. "), 40)...)
	unsure = bytes.Repeat([]byte("neither a font nor anything else. "), 40)
)

// The picture tracks. Two captions on a Blu-ray's size of picture, and ten
// on a DVD's that begin late.
var (
	twoCaptions = []substest.Caption{
		{StartMs: 2000, EndMs: 3500, X: 200, Y: 800, W: 600, H: 100, Colour: color.NRGBA{255, 0, 0, 255}},
		{StartMs: 4000, EndMs: 5000, X: 1000, Y: 100, W: 400, H: 200, Colour: color.NRGBA{0, 200, 50, 255}},
	}
	lateCaptions = func() (list []substest.Caption) {
		for i := int64(0); i < 10; i++ {
			list = append(list, substest.Caption{StartMs: 20000 + i*4000, EndMs: 22000 + i*4000, X: 40 + 10*int(i), Y: 400, W: 200, H: 60, Colour: color.NRGBA{255, 255, 0, 255}})
		}
		return list
	}()
)

var films = map[string]string{}
var filmDir string

// madeFilm returns the path of a test film, making it the first time.
func madeFilm(t *testing.T, tl Tools, name string) string {
	t.Helper()
	if p := films[name]; p != "" {
		return p
	}
	if filmDir == "" {
		dir, err := os.MkdirTemp("", "lm-subs-src-")
		if err != nil {
			t.Fatal(err)
		}
		filmDir = dir
		for file, content := range map[string][]byte{
			"a.ass": []byte(script), "b.srt": []byte(plain), "tail.ass": []byte(scriptWithTail),
			"font-a": fontA, "font-b": fontB, "cover": cover, "unsure": unsure,
			"two.sup": pgs(t, 1920, 1080, twoCaptions), "late.sup": pgs(t, 720, 576, lateCaptions),
		} {
			if err := os.WriteFile(filepath.Join(dir, file), content, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	in := func(file string) string { return filepath.Join(filmDir, file) }
	picture := func(seconds string) []string {
		return []string{"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=" + seconds}
	}
	sound := func(seconds string) []string {
		return []string{"-f", "lavfi", "-i", "sine=frequency=440:duration=" + seconds}
	}
	both := func(seconds string) []string { return append(picture(seconds), sound(seconds)...) }
	h264 := []string{"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p"}
	join := func(parts ...[]string) (all []string) {
		for _, p := range parts {
			all = append(all, p...)
		}
		return all
	}
	// The picture tracks are read with "-copyts", so that their captions
	// keep the times they were made with; and a track that is turned into
	// another sort of picture is read with "-fix_sub_duration", because a
	// disc's captions do not say how long they stay and the other sorts
	// have to.
	p := in(name + ".mkv")
	var recipe []string
	switch name {
	case "styled":
		recipe = join(both("6"), []string{"-i", in("a.ass"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264,
			[]string{"-c:a", "aac", "-b:a", "64k", "-c:s", "ass",
				"-metadata:s:s:0", "language=eng", "-metadata:s:s:0", "title=" + hostileTitle, "-disposition:s:0", "default",
				"-attach", in("font-a"), "-metadata:s:t:0", "mimetype=font/ttf", "-metadata:s:t:0", "filename=" + hostileName,
				"-attach", in("cover"), "-metadata:s:t:1", "mimetype=image/jpeg", "-metadata:s:t:1", "filename=cover.jpg",
				"-attach", in("font-b"), "-metadata:s:t:2", "mimetype=application/octet-stream", "-metadata:s:t:2", "filename=second",
				"-attach", in("unsure"), "-metadata:s:t:3", "mimetype=application/octet-stream", "-metadata:s:t:3", "filename=third",
				p})
	case "five":
		recipe = join([]string{"-copyts"}, both("8"),
			[]string{"-i", in("a.ass"), "-i", in("b.srt"), "-i", in("two.sup"), "-fix_sub_duration", "-i", in("two.sup"), "-fix_sub_duration", "-i", in("two.sup"),
				"-map", "0:v", "-map", "1:a", "-map", "2:s", "-map", "3:s", "-map", "4:s", "-map", "5:s", "-map", "6:s"}, h264,
			[]string{"-c:a", "aac", "-b:a", "64k", "-c:s:0", "ass", "-c:s:1", "subrip", "-c:s:2", "copy", "-c:s:3", "dvdsub", "-c:s:4", "dvbsub",
				"-metadata:s:s:0", "language=eng", "-metadata:s:s:0", "title=Full", "-disposition:s:0", "default",
				"-metadata:s:s:1", "language=nor", "-disposition:s:1", "forced",
				"-metadata:s:s:2", "language=eng", "-metadata:s:s:3", "language=ger", "-metadata:s:s:4", "language=und", p})
	case "late":
		recipe = join([]string{"-copyts"}, both("64"),
			[]string{"-i", in("late.sup"), "-fix_sub_duration", "-i", in("late.sup"), "-fix_sub_duration", "-i", in("late.sup"),
				"-map", "0:v", "-map", "1:a", "-map", "2:s", "-map", "3:s", "-map", "4:s"}, h264,
			[]string{"-c:a", "ac3", "-b:a", "96k", "-c:s:0", "copy", "-c:s:1", "dvdsub", "-c:s:2", "dvbsub", p})
	case "recording":
		p = in(name + ".ts")
		recipe = join([]string{"-copyts"}, both("64"),
			[]string{"-fix_sub_duration", "-i", in("late.sup"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264,
			[]string{"-c:a", "mp2", "-c:s", "dvbsub", "-output_ts_offset", "36000", "-f", "mpegts", p})
	case "phone":
		p = in(name + ".mp4")
		recipe = join(both("6"), []string{"-i", in("b.srt"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264,
			[]string{"-c:a", "aac", "-b:a", "64k", "-c:s", "mov_text", "-metadata:s:s:0", "language=fra", p})
	case "streamed":
		// An MP4 made to be played while it is still arriving: the list of
		// what it holds is at its beginning, so half of it can be opened.
		p = in(name + ".mp4")
		recipe = join(both("6"), []string{"-i", in("b.srt"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264,
			[]string{"-c:a", "aac", "-b:a", "64k", "-c:s", "mov_text", "-movflags", "+faststart", p})
	case "pieces":
		p = in(name + ".mp4")
		recipe = join(both("6"), []string{"-i", in("b.srt"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264,
			[]string{"-c:a", "aac", "-b:a", "64k", "-c:s", "mov_text", "-movflags", "+frag_keyframe+empty_moov", "-g", "24", p})
	case "live":
		// ffmpeg cannot go back in what it hands over piece by piece, so
		// the places where an MKV file says how large and how long it is
		// stay empty.
		recipe = join(both("6"), []string{"-i", in("a.ass"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264,
			[]string{"-c:a", "aac", "-b:a", "64k", "-c:s", "ass", "-f", "matroska", "pipe:1"})
	case "silent":
		recipe = join(picture("6"), []string{"-i", in("b.srt"), "-map", "0:v", "-map", "1:s", "-map", "1:s"}, h264, []string{"-c:s:0", "subrip", "-c:s:1", "webvtt", p})
	case "bare":
		recipe = join(both("6"), h264, []string{"-c:a", "aac", "-b:a", "64k", p})
	case "fonts":
		recipe = join(both("6"), h264, []string{"-c:a", "aac", "-b:a", "64k",
			"-attach", in("font-a"), "-metadata:s:t:0", "mimetype=font/ttf", "-metadata:s:t:0", "filename=Only.ttf", p})
	case "tail":
		recipe = join(both("5"), []string{"-i", in("tail.ass"), "-map", "0:v", "-map", "1:a", "-map", "2:s"}, h264, []string{"-c:a", "aac", "-b:a", "64k", "-c:s", "copy", p})
	case "hollow":
		recipe = []string{"-i", madeFilm(t, tl, "five"), "-map", "0", "-c", "copy", "-t", "0.4", p}
	default:
		t.Fatalf("no recipe for a film called %q", name)
	}
	cmd := exec.Command(tl.FFmpeg, append([]string{"-hide_banner", "-loglevel", "error", "-y"}, recipe...)...)
	var said bytes.Buffer
	cmd.Stderr = &said
	if recipe[len(recipe)-1] == "pipe:1" {
		// The film is handed over as it is made, and kept as it arrives.
		file, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		cmd.Stdout = file
	}
	if err := cmd.Run(); err != nil {
		t.Fatalf("could not make the test film %q: %v\n%s", name, err, said.String())
	}
	films[name] = p
	return p
}

func pgs(t *testing.T, w, h int, captions []substest.Caption) []byte {
	t.Helper()
	b, err := substest.PGS(w, h, captions)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// asked runs ffprobe and returns the lines of its answer. (For some files
// it ends a line with a comma, for a field it has nothing to put in; that
// comma is dropped.)
func asked(t *testing.T, tl Tools, args ...string) []string {
	t.Helper()
	out, err := exec.Command(tl.FFprobe, append([]string{"-v", "error"}, args...)...).Output()
	if err != nil {
		t.Fatalf("ffprobe %v: %v", args, err)
	}
	lines := strings.Fields(strings.ReplaceAll(string(out), "\r", ""))
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, ",")
	}
	return lines
}

// extracted runs Extract on a film into a fresh folder and returns the
// folder, the result and every percentage that was reported.
func extracted(t *testing.T, tl Tools, path string) (dir string, res Result, percents []int) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "subs")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := Extract(ctx, tl, path, dir, func(p int) { percents = append(percents, p) })
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	return dir, res, percents
}

// rising says what is wrong with a row of percentages, or "". They must
// rise, stay within 0 to 100, and say 100 last and only last.
func rising(percents []int) string {
	if len(percents) == 0 || percents[len(percents)-1] != 100 {
		return fmt.Sprintf("the last report should be 100: %v", percents)
	}
	for i, p := range percents {
		if p < 0 || p > 100 || i > 0 && p <= percents[i-1] {
			return fmt.Sprintf("report %d is %d after %v", i, p, percents[:i])
		}
	}
	return ""
}

// supPieces takes a ".sup" file apart into its pieces, leaving out the
// field that says when each is to be decoded: ffmpeg fills that in when it
// writes such a file, where the generator leaves it empty.
func supPieces(t *testing.T, b []byte) (pieces [][]byte) {
	t.Helper()
	for len(b) > 0 {
		if len(b) < 13 || b[0] != 'P' || b[1] != 'G' {
			t.Fatalf("not a .sup file: %d bytes left that are not a piece", len(b))
		}
		n := 13 + int(binary.BigEndian.Uint16(b[11:13]))
		if len(b) < n {
			t.Fatalf("a piece of %d bytes in the %d that are left", n, len(b))
		}
		pieces = append(pieces, append(append([]byte{}, b[:6]...), b[10:n]...))
		b = b[n:]
	}
	return pieces
}

// The stand-in. A test that wants one sets standInVar to how it should
// behave and gives Extract this program as both tools.

const (
	standInVar = "LM_SUBS_STANDIN"
	// What the stand-in for ffprobe says a file holds, if not standInFilm.
	standInFilmVar = "LM_SUBS_STANDIN_FILM"
	// A file to which the stand-in for ffmpeg adds a line each time it is
	// run: the names of the files it was asked to write.
	standInLogVar = "LM_SUBS_STANDIN_LOG"
	// A file that grows for as long as a stand-in that hangs is there.
	standInAliveVar = "LM_SUBS_STANDIN_ALIVE"
	// What the stand-in for ffmpeg says on its clock, in thousandths of a
	// second with spaces between them, if not the usual. It then also says
	// that it has met something in the film that it cannot make out.
	standInClockVar = "LM_SUBS_STANDIN_CLOCK"
)

func standInTools(t *testing.T, how string) Tools {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(standInVar, how)
	// A Go program looks once a second at how many processors it may use,
	// which is reading, and one that hangs is to do none.
	t.Setenv("GODEBUG", "updatemaxprocs=0")
	// And under the race detector it waits a second before it ends.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	return Tools{FFmpeg: self, FFprobe: self}
}

// standInRuns has the stand-in for ffmpeg keep a list of its runs, and
// returns a function that reads the list: for each run, the files it was
// asked to write.
func standInRuns(t *testing.T) func() []string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "runs")
	t.Setenv(standInLogVar, log)
	return func() []string {
		b, _ := os.ReadFile(log)
		return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
}

// letGo ends the program that a stand-in left behind ("hang-held"), by a
// file next to the one that says a stand-in is alive. It takes that file
// away as it goes. (On Windows, where a program that is running cannot be
// deleted, "go test" would fail in clearing up if this were still there.)
func letGo(t *testing.T, alive string) {
	t.Helper()
	if err := os.WriteFile(alive+letGoEnding, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for began := time.Now(); time.Since(began) < time.Minute; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(alive + letGoEnding); errors.Is(err, fs.ErrNotExist) {
			return
		}
	}
	t.Error("the program that was left behind is still there")
}

const letGoEnding = ".end"

// standInFilm is what the stand-in for ffprobe says every file holds: 100
// seconds of sound, a styled track, a text track, a disc's picture track
// and a font.
const standInFilm = `{"format": {"start_time": "0.000000", "duration": "100.000000"}, "streams": [
 {"codec_type": "audio", "codec_name": "ac3", "duration": "100.000000"},
 {"codec_type": "subtitle", "codec_name": "ass", "tags": {"language": "eng"}},
 {"codec_type": "subtitle", "codec_name": "subrip"},
 {"codec_type": "subtitle", "codec_name": "hdmv_pgs_subtitle"},
 {"codec_type": "attachment", "tags": {"filename": "Some.ttf", "mimetype": "font/ttf"}}]}`

// A file the stand-in may be asked to write, as this package names them.
var standInOutput = regexp.MustCompile(`^(s[0-9]+\.mks|t[0-9]+\.(mks|raw|txt)|p[0-9]+\.mks|fonts/f[0-9]+)$`)

// standIn behaves as ffprobe when it is asked to describe a file, and
// otherwise as ffmpeg: it writes every file it is asked for into the
// folder it was started in (for standInFilm those are s0.mks, t1.mks and
// p2.mks, the three tracks as ffmpeg copies them out, and fonts/f0), says
// on its clock that it has read 0, 10, 50, 99.9 and 100.5 seconds, and
// ends. how changes one thing about that:
//
//	ok           nothing
//	fail         it complains about the film by its full path and ends badly
//	cut:FILES    those files (with commas between them) are cut short, and
//	             it ends well
//	cut-once:FILES
//	             the same in its first run only, and not in later ones (it
//	             needs the list of runs to count them by)
//	gone:FILES   those files are not written, and it ends well
//	empty:FILES  those files are written and have nothing in them, and it
//	             ends well
//	odd-txt      what it writes for the text track is whole but not text,
//	             and it ends well
//	short:WORDS  it says WORDS as ffmpeg says what troubles it, stops
//	             reading at 50 seconds, and ends well
//	whole:WORDS  it says WORDS, reads to the end, and ends well
//	bad:FILES    whenever it is asked for one of FILES it ends as ffmpeg
//	             does over damaged data, half-way
//	bad-N:FILES  the same, but it ends with status N
//	mute:MAPS    it will not begin when it is told to follow one of the
//	             tracks in MAPS (by the names it is given them by, with
//	             commas between them)
//	statuses:N,N its first run ends with the first status, its second with
//	             the second, and so on; the last goes for all later runs
//	             (it needs the list of runs to count them by)
//	hang         after the first two times on the clock it never ends
//	hang-probe   the same as ffprobe: it never says anything
//	hang-held:MS after the first two times on the clock it hangs, and leaves
//	             behind a program that keeps its output open for so long, or
//	             until letGo is called
//	busy:MS      after the first two times on the clock it says nothing for
//	             so long, but keeps reading (its own program file)
//	round        it says the first two times on its clock over and over
//
// Those that never end do so after five minutes, if nobody has ended them:
// a test that goes wrong is not to leave programs behind for good.
func standIn(how string) {
	how, words, _ := strings.Cut(how, ":")
	badStatus := 183 // "invalid data found"
	if n, ok := strings.CutPrefix(how, "bad-"); ok {
		how = "bad"
		badStatus, _ = strconv.Atoi(n)
	}
	args := os.Args[1:]
	alive := os.Getenv(standInAliveVar)
	forEver := time.Now().Add(5 * time.Minute)
	if how == "held" {
		ms, _ := strconv.Atoi(words)
		for began := time.Now(); time.Since(began) < time.Duration(ms)*time.Millisecond; time.Sleep(10 * time.Millisecond) {
			if os.Remove(alive+letGoEnding) == nil {
				break
			}
		}
		os.Exit(0)
	}
	hang := func() {
		for ; time.Now().Before(forEver); time.Sleep(10 * time.Millisecond) {
			if alive == "" {
				continue
			}
			if f, err := os.OpenFile(alive, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				f.WriteString(".")
				f.Close()
			}
		}
		fmt.Fprintln(os.Stderr, "nobody has ended this stand-in")
		os.Exit(2)
	}
	for _, a := range args {
		if a == "-print_format" {
			if how == "hang-probe" {
				hang()
			}
			film := os.Getenv(standInFilmVar)
			if film == "" {
				film = standInFilm
			}
			fmt.Println(film)
			os.Exit(0)
		}
	}
	var filmPath, mapped, followed string
	var asked []string
	for i, a := range args {
		if a == "-i" && i+1 < len(args) {
			filmPath = args[i+1]
		}
		if a == "-map" && i+1 < len(args) {
			mapped = args[i+1]
		}
		if a == "pipe:1" {
			followed = mapped
		}
		if standInOutput.MatchString(a) {
			asked = append(asked, a)
		}
	}
	run := 0 // how many runs came before this one
	if log := os.Getenv(standInLogVar); log != "" {
		before, _ := os.ReadFile(log)
		run = bytes.Count(before, []byte("\n"))
		if err := os.WriteFile(log, append(before, strings.Join(asked, " ")+"\n"...), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if how == "mute" && slices.Contains(strings.Split(words, ","), followed) {
		fmt.Fprintln(os.Stderr, "[mkvtimestamp_v2 @ 0x1] sample rate not set\n[out#0/mkvtimestamp_v2 @ 0x1] Could not write header (incorrect codec parameters ?): Invalid argument")
		os.Exit(234)
	}
	sup, err := substest.PGS(1920, 1080, twoCaptions)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	files := map[string][]byte{}
	for _, name := range asked {
		switch {
		case strings.HasPrefix(name, "fonts/"):
			files[name] = fontA
		case strings.HasPrefix(name, "s"):
			files[name] = copyOfScript(script)
		case strings.HasPrefix(name, "p"):
			files[name] = copyOfDisc(sup)
		case strings.HasSuffix(name, ".raw"):
			files[name] = []byte("\x00\x10First plain line")
		case strings.HasSuffix(name, ".txt"):
			files[name] = []byte("#tb 0: 1/1000\n0, 500, 500, 1000, 18, 0x0\n")
		default:
			files[name] = textMKS("S_TEXT/UTF8", textCaption{500, 1000, "First plain line"})
		}
	}
	for _, name := range strings.Split(words, ",") {
		b, there := files[name]
		switch {
		case !there:
		case how == "cut", how == "cut-once" && run == 0:
			files[name] = b[:len(b)-5]
		case how == "empty":
			files[name] = nil
		case how == "gone":
			delete(files, name)
		}
	}
	if how == "odd-txt" {
		files["t1.mks"] = textMKS("S_HDMV/PGS", textCaption{500, 1000, "PG and what follows it on a disc"})
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.FromSlash(name), content, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	times := strings.Fields(os.Getenv(standInClockVar))
	tell := func(clock any) {
		if followed != "" && len(times) == 0 {
			fmt.Println(clock)
		}
	}
	if len(times) > 0 {
		fmt.Fprintln(os.Stderr, "[in#0/matroska,webm @ 0x1] 0x00 at pos 5 (0x5) invalid as first byte of an EBML number")
		if followed != "" {
			fmt.Println(strings.Join(times, "\n"))
		}
	}
	tell("# timecode format v2")
	tell(0)
	tell(10000)
	self, _ := os.Executable()
	switch how {
	case "hang":
		hang()
	case "hang-held":
		held := exec.Command(self)
		held.Env = append(os.Environ(), standInVar+"=held:"+words)
		held.Stdout = os.Stdout
		if err := held.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		hang()
	case "busy":
		ms, _ := strconv.Atoi(words)
		for began := time.Now(); time.Since(began) < time.Duration(ms)*time.Millisecond; time.Sleep(5 * time.Millisecond) {
			if f, err := os.Open(self); err == nil {
				f.Read(make([]byte, 4096))
				f.Close()
			}
		}
	case "round":
		for ; time.Now().Before(forEver); time.Sleep(time.Millisecond) {
			tell(0)
			tell(10000)
		}
	case "fail":
		fmt.Fprintf(os.Stderr, "Error opening input file %s.\nError opening input files: Invalid data found when processing input\n", filmPath)
		os.Exit(3)
	}
	tell(50000)
	switch how {
	case "bad":
		for _, name := range asked {
			if slices.Contains(strings.Split(words, ","), name) {
				// What the converter that ships says of a disc's track
				// with a piece that is not whole.
				fmt.Fprintln(os.Stderr, "[sup @ 0x561c1ae74480] Not enough data, skipping 1262 bytes\n[out#2/sup @ 0x561c1aeb1740] Error muxing a packet")
				os.Exit(badStatus)
			}
		}
	case "statuses":
		list := strings.Split(words, ",")
		if status, _ := strconv.Atoi(list[min(run, len(list)-1)]); status != 0 {
			fmt.Fprintln(os.Stderr, "[out#0 @ 0x1] Something went wrong")
			os.Exit(status)
		}
	case "short", "whole":
		if words != "" {
			fmt.Fprintln(os.Stderr, words)
		}
		if how == "short" {
			os.Exit(0)
		}
	}
	tell(99900)
	// The last piece of sound often ends a little after the film is said
	// to: that is still not "finished".
	tell(100500)
	os.Exit(0)
}

// A track as ffmpeg copies it out of a film: a small Matroska file with one
// track, whose captions each have a time, a length and their words (or
// whatever else such a track's captions are). Written by hand here, so that
// tests can put into one what ffmpeg would not write on purpose.

type textCaption struct {
	startMs, lengthMs int64
	words             string
}

// element writes one element of a Matroska file: its name, the length of
// what is in it (the long way, in eight bytes), and that.
func element(id uint32, content ...[]byte) []byte {
	var out []byte
	for shift := 24; shift >= 0; shift -= 8 {
		if b := byte(id >> shift); b != 0 || len(out) > 0 {
			out = append(out, b)
		}
	}
	body := bytes.Join(content, nil)
	out = append(out, 0x01, 0, 0, 0)
	out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
	return append(out, body...)
}

func number(v int64) []byte { return binary.BigEndian.AppendUint64(nil, uint64(v)) }

// textMKS writes the file for a track in the given format ("S_TEXT/UTF8"
// for the commonest), with one cluster for each caption.
func textMKS(codec string, captions ...textCaption) []byte { return copyMKS(codec, "", captions...) }

// copyMKS is the same for a track with a heading, which says things that go
// for the whole of it.
func copyMKS(codec, heading string, captions ...textCaption) []byte {
	about := [][]byte{element(0xD7, []byte{1}), element(0x83, []byte{0x11}), element(idCodecID, []byte(codec))}
	if heading != "" {
		about = append(about, element(idCodecPrivate, []byte(heading)))
	}
	parts := [][]byte{
		element(idInfo, element(idTimeScale, number(1000000))),
		element(idTracks, element(idTrackEntry, about...)),
	}
	for _, c := range captions {
		// A block: track 1, no time of its own beyond its cluster's, no
		// marks, and the words.
		block := append([]byte{0x81, 0, 0, 0}, c.words...)
		group := [][]byte{element(idBlock, block)}
		if c.lengthMs > 0 {
			group = append(group, element(idBlockLength, number(c.lengthMs)))
		}
		parts = append(parts, element(idCluster, element(idClusterTime, number(c.startMs)), element(idBlockGroup, group...)))
	}
	return append(element(idEBML, element(0x4282, []byte("matroska"))), element(idSegment, parts...)...)
}

// copyOfScript takes a script apart as a film does: what goes for all of it
// is the track's heading, and each line is a caption, with its place in the
// script and without its times.
func copyOfScript(script string) []byte {
	var heading strings.Builder
	var captions []textCaption
	for _, line := range strings.SplitAfter(script, "\n") {
		value, ok := strings.CutPrefix(line, "Dialogue: ")
		if !ok {
			heading.WriteString(line)
			continue
		}
		f := strings.SplitN(strings.TrimRight(value, "\r\n"), ",", 4)
		start, _ := assTime(f[1])
		end, _ := assTime(f[2])
		captions = append(captions, textCaption{start, end - start, fmt.Sprintf("%d,%s,%s", len(captions), f[0], f[3])})
	}
	return copyMKS("S_TEXT/ASS", heading.String(), captions...)
}

// copyOfDisc puts the pieces of a ".sup" file into the form a film has them
// in: those that are shown at the same moment in one caption, without the
// letters and the times in front of each.
func copyOfDisc(sup []byte) []byte {
	var captions []textCaption
	for len(sup) >= 13 {
		ms := int64(binary.BigEndian.Uint32(sup[2:6])) / 90
		n := 13 + int(binary.BigEndian.Uint16(sup[11:13]))
		if len(captions) == 0 || captions[len(captions)-1].startMs != ms {
			captions = append(captions, textCaption{startMs: ms})
		}
		captions[len(captions)-1].words += string(sup[10:n])
		sup = sup[n:]
	}
	return copyMKS("S_HDMV/PGS", "", captions...)
}
