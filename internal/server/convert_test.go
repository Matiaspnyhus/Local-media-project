package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/playback"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// These tests cover a film whose picture has to be converted, from the
// Play button to the chunks: the decision (package playback), the facts
// and the cuts (package hls) and the answer the page gets.

// oldFilm puts a film in the library whose picture no browser plays:
// MPEG-4 Part 2 (the format of DivX and Xvid) in an MKV, with Dolby sound.
// rate is how many pictures a second it has.
func oldFilm(t *testing.T, e *env, name, rate string) {
	t.Helper()
	makeFilm(t, filepath.Join(e.media, name), "320x180", rate, 14, "ac3")
}

// makeFilm makes such a film at path, of a given size and length, with its
// sound in the given format.
func makeFilm(t *testing.T, path, size, rate string, seconds int, sound string) {
	t.Helper()
	length := strconv.Itoa(seconds)
	made(t, "make "+filepath.Base(path), "-f", "lavfi", "-i", "testsrc2=size="+size+":rate="+rate+":duration="+length,
		"-f", "lavfi", "-i", "sine=frequency=440:duration="+length, "-c:v", "mpeg4", "-q:v", "6", "-g", "100", "-c:a", sound, path)
}

// made runs ffmpeg to make something a test needs. A machine whose ffmpeg
// cannot do it skips the test, unless LM_REQUIRE_FFMPEG says it must.
func made(t *testing.T, what string, args ...string) {
	t.Helper()
	out, err := exec.Command(probe.FindFFmpeg(), append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...).CombinedOutput()
	if err != nil {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatalf("ffmpeg could not %s: %v %s", what, err, out)
		}
		t.Skipf("this ffmpeg cannot %s: %v %s", what, err, out)
	}
}

// convertedAnswer is the part of a Play answer these tests look at.
type convertedAnswer struct {
	URL     string
	HLS     string
	Explain string
	Plan    struct {
		Playable, Method string
		Reasons, Lost    []string
		AudioCopy        bool
		HasAudio         *bool
		PCCannot         bool
		Video            playback.Video
		Picture          playback.PictureKind
	}
}

// streamOf fetches a film's header and its chunks from, to and puts them
// together as one file a video tool can read.
func streamOf(t *testing.T, e *env, listURL string, chunks ...string) string {
	t.Helper()
	base := strings.TrimSuffix(listURL, "index.m3u8")
	var stream bytes.Buffer
	for _, name := range append([]string{"init.mp4"}, chunks...) {
		w := e.do("GET", base+name, remote, nil, nil)
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
		stream.Write(w.Body.Bytes())
	}
	joined := filepath.Join(t.TempDir(), "joined.mp4")
	if err := os.WriteFile(joined, stream.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return joined
}

// chunksOf is how many seconds each chunk of a film's list is said to last.
func chunksOf(t *testing.T, e *env, listURL string) (chunks []float64) {
	t.Helper()
	list := e.do("GET", listURL, remote, nil, nil).Body.String()
	for _, m := range regexp.MustCompile(`#EXTINF:([0-9.]+)`).FindAllStringSubmatch(list, -1) {
		long, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Error(err)
		}
		chunks = append(chunks, long)
	}
	return chunks
}

func chunkName(n int) string { return fmt.Sprintf("seg-%d.m4s", n) }

// until waits for something to become true, for as long as a slow machine
// may need.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Minute); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited two minutes for %s", what)
		}
	}
}

// settled has every file of the library inspected, and waits until nothing
// is writing about them any more. Setting up a library starts an inspection
// in the background, which runs beside the one a test asks for. On a slow
// machine it is still writing afterwards: over what a test changes by hand,
// or about a file that a test has replaced.
func settled(t *testing.T, e *env) {
	t.Helper()
	e.s.InspectNow()
	until(t, "the library's own inspection to end", func() bool { return !e.s.inspecting.Load() })
}

// converterAnswered waits until ffmpeg has said what it can do. The server
// itself waits only a moment for that (see abilities), and a test that is
// about converting must not depend on how fast this machine starts ffmpeg.
func converterAnswered(t *testing.T, e *env) {
	t.Helper()
	until(t, "ffmpeg to say what it can do", func() bool {
		_, state := e.s.abilities()
		return state == "" || state == playback.ConverterLacks
	})
}

// listed is what the list of films says about one of them.
func listed(t *testing.T, e *env, c *http.Cookie, id string) itemView {
	t.Helper()
	var movies struct{ Items []itemView }
	w := e.do("GET", "/api/movies", remote, c, nil)
	if w.Code != 200 {
		t.Fatalf("the list of films: %d %s", w.Code, w.Body)
	}
	decode(t, w, &movies)
	for _, it := range movies.Items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("film %s is not in the list", id)
	return itemView{}
}

// convertsPictures is what the settings page is told about whether this PC
// converts pictures.
func convertsPictures(t *testing.T, e *env, c *http.Cookie) string {
	t.Helper()
	var d struct{ ConvertsPictures string }
	decode(t, e.do("GET", "/api/diagnostics", remote, c, nil), &d)
	return d.ConvertsPictures
}

// described asks ffprobe for some facts about each track of a file, one
// track to a line.
func described(t *testing.T, file, entries string) []string {
	t.Helper()
	out, err := exec.Command(probe.Find(), "-v", "error", "-show_entries", "stream="+entries, "-of", "csv=p=0", file).Output()
	if err != nil {
		t.Fatalf("ffprobe could not read the stream: %v", err)
	}
	lines := strings.Fields(string(out))
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], ",") // ffprobe ends some lines with a comma
	}
	return lines
}

// A film in a format no browser plays is converted when Play is pressed:
// the answer says so and why, the list of chunks is cut every three
// seconds, and what arrives is H.264 with the sound converted too, at the
// film's own size.
func TestAFilmNoBrowserPlaysIsConverted(t *testing.T) {
	e := newConvertEnv(t)
	oldFilm(t, e, "Old Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Old Film")
	if w := e.do("POST", "/api/capabilities", remote, c, chromeLike); w.Code != 200 {
		t.Fatal(w.Body)
	}
	// The list no longer calls it unplayable.
	if it := listed(t, e, c, film); it.Playable != "yes" || it.Method != "convert" || it.PCCannot {
		t.Errorf("the list says %s/%s (the PC cannot: %v) for a film that will be converted", it.Playable, it.Method, it.PCCannot)
	}
	if got := convertsPictures(t, e, c); got != "yes" {
		t.Errorf("the settings page is told %q about whether this PC converts pictures", got)
	}

	var p convertedAnswer
	w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	decode(t, w, &p)
	if p.Plan.Playable != "yes" || p.Plan.Method != "convert" || p.HLS == "" || p.Plan.Video.Rung != 1 || p.Plan.Video.Encoder != "x264" {
		t.Fatalf("play: %s", w.Body)
	}
	if p.Plan.AudioCopy || p.Plan.HasAudio == nil || !*p.Plan.HasAudio {
		t.Errorf("the sound is Dolby, which this device does not play, so it is converted: %s", w.Body)
	}
	if why := strings.Join(p.Plan.Reasons, " "); !strings.Contains(why, "MPEG-4") || strings.Contains(why, "later version") {
		t.Errorf("the reasons should name the picture's format and promise nothing: %q", p.Plan.Reasons)
	}
	if p.Plan.Picture.Codec != "h264" || p.Plan.Picture.BitDepth != 8 {
		t.Errorf("the device is sent %+v", p.Plan.Picture)
	}
	list := e.do("GET", p.URL, remote, nil, nil)
	if n := strings.Count(list.Body.String(), "#EXTINF"); list.Code != 200 || n != 5 {
		t.Fatalf("14 seconds cut every 3 should be 5 chunks, got %d: %s", n, list.Body)
	}
	if n := e.s.hls.Converting(""); n != 0 {
		t.Errorf("%d conversions run before a chunk was asked for", n)
	}
	joined := streamOf(t, e, p.URL, "seg-0.m4s", "seg-1.m4s")
	if got := described(t, joined, "codec_name,width,height"); len(got) != 2 || got[0] != "h264,320,180" || got[1] != "aac" {
		t.Errorf("the stream holds %q, want H.264 at the film's own size and AAC sound", got)
	}
	// (That it counts as work the PC is doing while it runs is held by
	// TestAFilmBeingConvertedCountsForOtherViewersOnly, with a film long
	// enough to be running still when it is asked. This one can be at its
	// end within a moment of its second chunk.)
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)

	// A device that plays Dolby gets the film's own sound beside the new
	// picture.
	withDolby := map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true}, "video": map[string]bool{"h264": true},
		"audio": map[string]bool{"aac": true, "ac3": true}, "hls": true}
	e.do("POST", "/api/capabilities", remote, c, withDolby)
	p = convertedAnswer{}
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &p)
	if p.Plan.Method != "convert" || !p.Plan.AudioCopy {
		t.Fatalf("play on a device with Dolby: %+v", p.Plan)
	}
	if got := described(t, streamOf(t, e, p.URL, "seg-0.m4s"), "codec_name"); len(got) != 2 || got[0] != "h264" || got[1] != "ac3" {
		t.Errorf("the stream holds %q, want H.264 and the untouched Dolby sound", got)
	}
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
}

// A viewer can ask for a lighter picture. At the setting that leaves out
// every second picture of a fast film, the film really arrives at half its
// rate, and the answer says what is lost.
func TestALighterPictureLeavesOutEverySecondPictureOfAFastFilm(t *testing.T) {
	e := newConvertEnv(t)
	oldFilm(t, e, "Fast Film (2001).mkv", "50")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Fast Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)

	var p convertedAnswer
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, map[string]any{"lower": 4}), &p)
	if p.Plan.Method != "convert" || p.Plan.Video.Rung != 4 || !strings.Contains(strings.Join(p.Plan.Lost, " "), "second picture") {
		t.Fatalf("play with a lighter picture asked for: %+v", p.Plan)
	}
	got := described(t, streamOf(t, e, p.URL, "seg-0.m4s", "seg-1.m4s"), "codec_name,r_frame_rate")
	if len(got) != 2 || got[0] != "h264,25/1" {
		t.Errorf("the stream holds %q, want the picture at 25 a second", got)
	}
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)

	// A wish that makes no sense is ignored.
	for _, lower := range []int{-3, 99} {
		p = convertedAnswer{}
		decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, map[string]any{"lower": lower}), &p)
		if p.Plan.Method != "convert" || p.Plan.Video.Rung != 1 {
			t.Errorf("lower=%d: %+v", lower, p.Plan)
		}
		e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
	}
}

// Where the converter on this PC cannot convert pictures (a build without
// the encoder), the film is refused as before, and the answer says it is
// the PC that cannot.
//
// The fault: it said "Converting the picture arrives in a later version",
// which has arrived, and did not name the PC, so the page went on to
// suggest another browser.
func TestAConverterThatCannotConvertPictures(t *testing.T) {
	e := newConvertEnv(t)
	oldFilm(t, e, "Old Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Old Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	e.s.helpers.convert.mu.Lock()
	e.s.helpers.convert.can = hls.Abilities{} // in place of what it said at the start
	e.s.helpers.convert.mu.Unlock()

	var p convertedAnswer
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &p)
	if p.Plan.Playable != "no" || p.Plan.Method != "none" || p.HLS != "" {
		t.Fatalf("play: %+v", p)
	}
	if n := e.s.hls.Sessions(); n != 0 {
		t.Errorf("%d conversions were opened", n)
	}
	it := listed(t, e, c, film)
	for what, reasons := range map[string][]string{"Play": p.Plan.Reasons, "the list": it.Reasons} {
		why := strings.Join(reasons, " ")
		if !strings.Contains(why, "MPEG-4") || !strings.Contains(why, "This PC's converter cannot convert pictures") || strings.Contains(why, "later version") {
			t.Errorf("%s gives the reasons %q", what, reasons)
		}
	}
	if !p.Plan.PCCannot || !strings.Contains(p.Explain, "this PC cannot convert it") {
		t.Errorf("Play does not say that it is the PC that cannot: %v, %q", p.Plan.PCCannot, p.Explain)
	}
	if it.Playable != "no" || it.Method != "none" || !it.PCCannot {
		t.Errorf("the list says %s/%s (the PC cannot: %v)", it.Playable, it.Method, it.PCCannot)
	}
	if got := convertsPictures(t, e, c); got != "no" {
		t.Errorf("the settings page is told %q about whether this PC converts pictures", got)
	}
}

// However many devices press Play on a film at once, its picture is looked
// at once, and the answer is kept for the next Play.
func TestOneLookAtAFilmsPictureServesEveryPlay(t *testing.T) {
	e := newConvertEnv(t)
	oldFilm(t, e, "First Old Film (1998).mkv", "25")
	oldFilm(t, e, "Second Old Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	first, second := e.firstItem(c, "First Old Film"), e.firstItem(c, "Second Old Film")
	ffprobe := newCounted(t, `'`+e.s.ffprobe+`' "$@"`)
	e.s.ffprobe = ffprobe.Path

	play := func(item string) *httptest.ResponseRecorder {
		w := e.do("POST", "/api/items/"+item+"/play", remote, c, nil)
		var p convertedAnswer
		decode(t, w, &p)
		if w.Code != 200 || p.Plan.Method != "convert" || p.HLS == "" {
			t.Errorf("play: %d %s", w.Code, w.Body)
		}
		return w
	}
	// How many times one look runs ffprobe is the converter's business; it
	// is measured on the first film.
	play(first)
	one := ffprobe.runs()
	if one == 0 {
		t.Fatal("converting a film for the first time did not run ffprobe at all, so this test proves nothing")
	}
	together(10, func(int) *httptest.ResponseRecorder { return play(second) })
	if n := ffprobe.runs() - one; n != one {
		t.Errorf("10 Play calls for one film ran ffprobe %d times; one look takes %d", n, one)
	}
	play(second)
	play(first)
	if n := ffprobe.runs(); n != 2*one {
		t.Errorf("ffprobe ran %d times in all, want %d: what a look finds is kept", n, 2*one)
	}
}

// A film whose picture cannot be made sense of is refused in plain words,
// with nothing left open. That is remembered for a while: a look that is
// bound to fail must not be made again on every Play, with the films of
// other viewers waiting for their turn behind it.
func TestAFilmWhosePictureCannotBeReadIsNotConverted(t *testing.T) {
	e := newConvertEnv(t)
	oldFilm(t, e, "Old Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Old Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	ffprobe := newCounted(t, "exit 1")
	e.s.ffprobe = ffprobe.Path

	refused := func(when string) {
		t.Helper()
		var p convertedAnswer
		decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &p)
		if p.Plan.Playable != "no" || p.Plan.Method != "none" || p.HLS != "" || !p.Plan.PCCannot ||
			!strings.Contains(strings.Join(p.Plan.Reasons, " "), "could not work out how to convert") {
			t.Fatalf("play %s: %+v", when, p)
		}
		// The sentence above the reasons is about the refusal, not about
		// the conversion that was planned before the look failed.
		if !strings.Contains(p.Explain, "this PC cannot convert it") {
			t.Errorf("play %s is explained as %q", when, p.Explain)
		}
		if n := e.s.hls.Sessions(); n != 0 {
			t.Errorf("%d conversions were opened for a film that cannot be converted", n)
		}
	}
	refused("the first time")
	one := ffprobe.runs()
	if one == 0 {
		t.Fatal("ffprobe was not run at all, so this test proves nothing")
	}
	refused("again")
	if n := ffprobe.runs(); n != one {
		t.Errorf("pressing Play again ran ffprobe %d more times", n-one)
	}
	// It is remembered for the file as it was. One that has changed since is
	// looked at afresh, and so is any file once the while is over. (A changed
	// file is inspected as well, which is one more run, and fails here too.)
	path := filepath.Join(e.media, "Old Film (1999).mkv")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte{0})
	f.Close()
	refused("after the file changed")
	const inspected = 1
	if n := ffprobe.runs(); n != 2*one+inspected {
		t.Errorf("after the file changed ffprobe had run %d times in all, want %d", n, 2*one+inspected)
	}
	pictures := e.s.helpers.pictures
	pictures.mu.Lock()
	for id, fail := range pictures.fails {
		fail.at = fail.at.Add(-5 * time.Minute) // the test moves the mark, not the clock
		pictures.fails[id] = fail
	}
	pictures.mu.Unlock()
	refused("five minutes later")
	if n := ffprobe.runs(); n != 3*one+inspected {
		t.Errorf("five minutes later ffprobe had run %d times in all, want %d", n, 3*one+inspected)
	}
}

// The settings a play is converted at come from the rung the decision
// picked and the film's own shape and rate.
func TestTheSettingsOfAConversion(t *testing.T) {
	film := hls.PictureFacts{StartMs: 0, LastMs: 59960, EndMs: 60000, RateNum: 25, RateDen: 1, Width: 1920, Height: 1080, SarNum: 1, SarDen: 1, Format: "matroska,webm"}
	for _, tc := range []struct {
		name          string
		facts         func(hls.PictureFacts) hls.PictureFacts
		rung          int
		w, h          int
		num, den      int64
		preset        hls.Preset
		rateK, chunks int
	}{
		{"full HD at the best setting", nil, 1, 1920, 1080, 25, 1, hls.VeryFast, 10000, 20},
		{"the second setting spends less effort and may spend more bits", nil, 2, 1920, 1080, 25, 1, hls.SuperFast, 12000, 20},
		{"720p", nil, 3, 1280, 720, 25, 1, hls.VeryFast, 5000, 20},
		{"480p", nil, 5, 854, 480, 25, 1, hls.UltraFast, 2500, 20},
		{"a small film is never enlarged", func(f hls.PictureFacts) hls.PictureFacts { f.Width, f.Height = 640, 360; return f }, 1, 640, 360, 25, 1, hls.VeryFast, 10000, 20},
		{"a slow film keeps its rate at the setting that halves fast ones", nil, 4, 1280, 720, 25, 1, hls.SuperFast, 5000, 20},
		{"and so does one of 30 a second, which is not fast yet", func(f hls.PictureFacts) hls.PictureFacts { f.RateNum = 30; return f }, 4, 1280, 720, 30, 1, hls.SuperFast, 5000, 20},
		{"50 a second is halved there", func(f hls.PictureFacts) hls.PictureFacts { f.RateNum = 50; return f }, 4, 1280, 720, 25, 1, hls.SuperFast, 5000, 20},
		{"and so is 59.94", func(f hls.PictureFacts) hls.PictureFacts { f.RateNum, f.RateDen = 60000, 1001; return f }, 4, 1280, 720, 30000, 1001, hls.SuperFast, 5000, 20},
		{"but not at any other setting", func(f hls.PictureFacts) hls.PictureFacts { f.RateNum = 50; return f }, 3, 1280, 720, 50, 1, hls.VeryFast, 5000, 20},
		// 1088 lines is how some files store 1080p.
		{"1088 lines stay as they are at 1080p", func(f hls.PictureFacts) hls.PictureFacts { f.Height = 1088; return f }, 1, 1920, 1088, 25, 1, hls.VeryFast, 10000, 20},
		{"and are made smaller like any other picture at 720p", func(f hls.PictureFacts) hls.PictureFacts { f.Height = 1088; return f }, 3, 1270, 720, 25, 1, hls.VeryFast, 5000, 20},
		{"a picture really larger than 1080p is not let through", func(f hls.PictureFacts) hls.PictureFacts { f.Height = 1200; return f }, 1, 1728, 1080, 25, 1, hls.VeryFast, 10000, 20},
		// A picture no larger than its frame keeps its size, also stood on
		// end. (How a larger one is fitted is package hls's to say.)
		{"a clip filmed upright stays whole at 1080p", func(f hls.PictureFacts) hls.PictureFacts { f.Width, f.Height = 1080, 1920; return f }, 1, 1080, 1920, 25, 1, hls.VeryFast, 10000, 20},
		{"also when it is stored lying down and marked as turned", func(f hls.PictureFacts) hls.PictureFacts { f.Rotation = 90; return f }, 1, 1080, 1920, 25, 1, hls.VeryFast, 10000, 20},
		{"a DVD's narrow pixels are made square", func(f hls.PictureFacts) hls.PictureFacts {
			f.Width, f.Height, f.SarNum, f.SarDen = 720, 576, 64, 45
			return f
		}, 1, 1024, 576, 25, 1, hls.VeryFast, 10000, 20},
		{"and count by the width they are shown at", func(f hls.PictureFacts) hls.PictureFacts {
			f.Width, f.Height, f.SarNum, f.SarDen = 1920, 1080, 4, 3
			return f
		}, 1, 1920, 810, 25, 1, hls.VeryFast, 10000, 20},
	} {
		f := film
		if tc.facts != nil {
			f = tc.facts(f)
		}
		g, c, err := convertSpec(f, ableConverter, playback.Video{Rung: tc.rung})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if c.W != tc.w || c.H != tc.h || c.Num != tc.num || c.Den != tc.den || c.Preset != tc.preset || c.MaxRateK != tc.rateK || len(g.Cuts) != tc.chunks || len(c.Targets) != tc.chunks {
			t.Errorf("%s: %dx%d at %d/%d, effort %d, %dk, %d chunks", tc.name, c.W, c.H, c.Num, c.Den, c.Preset, c.MaxRateK, len(g.Cuts))
		}
	}
	// What cannot be converted by is refused, not guessed at.
	for name, bad := range map[string]struct {
		f    hls.PictureFacts
		rung int
	}{
		"no such setting":      {film, 0},
		"a setting too many":   {film, playback.NumRungs + 1},
		"no frame rate":        {hls.PictureFacts{EndMs: 60000, Width: 1920, Height: 1080, SarNum: 1, SarDen: 1}, 1},
		"no size":              {hls.PictureFacts{EndMs: 60000, RateNum: 25, RateDen: 1}, 1},
		"no length and no end": {hls.PictureFacts{RateNum: 25, RateDen: 1, Width: 1920, Height: 1080, SarNum: 1, SarDen: 1}, 1},
	} {
		if _, c, err := convertSpec(bad.f, ableConverter, playback.Video{Rung: bad.rung}); err == nil || c != nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// What the library noted about a picture is read the way the decision
// expects it.
func TestReadingWhatTheLibraryKnowsAboutAPicture(t *testing.T) {
	var v playback.Track
	pictureOf(&v, 3840, 2160, "24000/1001", "smpte2084", "dovi:5")
	if v.Width != 3840 || v.Height != 2160 || v.FrameRate < 23.97 || v.FrameRate > 23.98 || v.Transfer != playback.PQ || v.DoVi != 5 {
		t.Errorf("a 4K Dolby Vision film was read as %+v", v)
	}
	for text, want := range map[string]float64{"25": 25, "50/1": 50, "30000/1001": 29.97002997002997, "": 0, "0/0": 0, "abc": 0, "-5": 0, "25/0": 0} {
		if got := frameRateOf(text); got != want {
			t.Errorf("frame rate %q read as %v, want %v", text, got, want)
		}
	}
	for text, want := range map[string]string{"smpte2084": playback.PQ, "arib-std-b67": playback.HLG, "bt709": playback.SDR, "": playback.SDR} {
		if got := transferOf(text); got != want {
			t.Errorf("brightness %q read as %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]int{"dovi:5": 5, "dovi:8": 8, "": 0, "dovi:": 0, "dovi:x": 0, "other, dovi:7": 7, "dovi:-1": 0} {
		if got := doviOf(text); got != want {
			t.Errorf("Dolby Vision note %q read as %d, want %d", text, got, want)
		}
	}
}

// A report from a page of the version before pictures could be converted
// says nothing about sizes above 1080p. A 4K film must go on playing on
// such a device as it did, not be converted because nobody asked.
func TestAnOlderPagesReportIsReadAsItWas(t *testing.T) {
	old := playback.Caps{Containers: map[string]bool{"mp4": true}, Video: map[string]bool{"hevc": true, "h264": true}, Audio: map[string]bool{"aac": true}, HLS: true}
	applyOverrides(&old, "Mozilla/5.0 Chrome/130")
	if !old.Tall["hevc"] || !old.Tall["h264"] {
		t.Errorf("an older page's report: %+v", old.Tall)
	}
	asked := playback.Caps{Containers: map[string]bool{"mp4": true}, Video: map[string]bool{"hevc": true}, Tall: map[string]bool{}}
	applyOverrides(&asked, "Mozilla/5.0 Chrome/130")
	if len(asked.Tall) != 0 {
		t.Errorf("a device that says it plays nothing above 1080p was read as %+v", asked.Tall)
	}
	film := playback.Media{Probed: true, Container: "mp4", Video: []playback.Track{{Codec: "hevc", Tag: "hvc1", BitDepth: 8, Width: 3840, Height: 2160}},
		Audio: []playback.Track{{Codec: "aac", Channels: 2}}}
	can := playback.Limits{Convert: true}
	if p := playback.DecideFor(film, &old, playback.Want{Audio: -1, Subtitle: -1}, can); p.Method != playback.Direct {
		t.Errorf("a 4K film on a device with an older page's report: %+v", p)
	}

	// Nor did that page ask whether the device shows Dolby Vision of the
	// kind that needs it (profile 5). Such a film played on the device as it
	// was. It must not be refused, with words that say the device was asked
	// and cannot, before the page has been loaded again and has asked.
	vision := playback.Media{Probed: true, Container: "mp4", Video: []playback.Track{{Codec: "hevc", Tag: "hvc1", BitDepth: 10, Width: 3840, Height: 2160, Transfer: playback.PQ, DoVi: 5}},
		Audio: []playback.Track{{Codec: "aac", Channels: 2}}}
	tv := func(more map[string]bool) *playback.Caps {
		c := playback.Caps{Containers: map[string]bool{"mp4": true}, Video: map[string]bool{"hevc": true, "hevc10": true, "h264": true}, Audio: map[string]bool{"aac": true}, HLS: true}
		for name, plays := range more {
			c.Video[name] = plays
		}
		applyOverrides(&c, "Mozilla/5.0 Safari/605")
		return &c
	}
	if p := playback.DecideFor(vision, tv(nil), playback.Want{Audio: -1, Subtitle: -1}, can); p.Method != playback.Direct {
		t.Errorf("a Dolby Vision film on a device with an older page's report: %s/%s %q", p.Playable, p.Method, p.Reasons)
	}
	// A page that asks sends the answer, yes or no.
	if p := playback.DecideFor(vision, tv(map[string]bool{"dovi5": false}), playback.Want{Audio: -1, Subtitle: -1}, can); p.Method == playback.Direct {
		t.Error("a device that was asked, and does not show this kind of Dolby Vision, is sent the film as it is")
	}
	// A report that lists no picture formats at all is read without harm.
	bare := playback.Caps{Containers: map[string]bool{"mp4": true}}
	applyOverrides(&bare, "Mozilla/5.0 Chrome/130")
}

// The page reads the decision by the names of its fields. Every name the
// server sends has to be one the page's own description of the answer
// knows, so that a field renamed on one side is noticed on the other.
func TestThePageKnowsEveryFieldOfTheDecision(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "api.ts"))
	if err != nil {
		t.Fatal(err)
	}
	// On Windows the file may have been checked out with the line endings
	// Windows uses.
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	start := bytes.Index(src, []byte("export interface PlayPlan {"))
	if start < 0 {
		t.Fatal("web/src/api.ts has no PlayPlan")
	}
	block := src[start:]
	end := bytes.Index(block, []byte("\n}\n"))
	if end < 0 {
		t.Fatal("PlayPlan in web/src/api.ts has no end")
	}
	block = block[:end]
	known := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s+(\w+)\??:`).FindAllSubmatch(block, -1) {
		known[string(m[1])] = true
	}
	raw, _ := json.Marshal(viewOf(playback.Plan{}, true))
	var sent map[string]any
	json.Unmarshal(raw, &sent)
	if len(sent) < 10 {
		t.Fatalf("the decision was sent as %s", raw)
	}
	for name := range sent {
		if !known[name] {
			t.Errorf("the server sends %q in a decision, which PlayPlan in web/src/api.ts does not list", name)
		}
	}
	for name := range known {
		if _, ok := sent[name]; !ok {
			t.Errorf("PlayPlan in web/src/api.ts lists %q, which the server does not send", name)
		}
	}
	// The picture a film is converted to has names of its own.
	video := reflect.TypeOf(playback.Video{})
	for i := 0; i < video.NumField(); i++ {
		name := strings.Split(video.Field(i).Tag.Get("json"), ",")[0]
		if !regexp.MustCompile(`(?m)^\s+` + name + `\??:`).Match(src) {
			t.Errorf("the server sends %q about a converted picture, which web/src/api.ts does not list", name)
		}
	}
}

// While a film's picture is being converted it counts as work the PC is
// doing: for every other viewer, and not for the one watching it, nor for
// the lists.
func TestAFilmBeingConvertedCountsForOtherViewersOnly(t *testing.T) {
	e := newConvertEnv(t)
	// Long enough that the film is still being converted when the questions
	// below are asked, however fast this machine is: ffmpeg is made to wait
	// once it is two minutes ahead of the viewer, and is then left waiting
	// for more than a minute before it is stopped.
	makeFilm(t, filepath.Join(e.media, "Long Old Film (1999).mkv"), "160x90", "25", 200, "aac")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Long Old Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	var p convertedAnswer
	w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	decode(t, w, &p)
	if p.Plan.Method != "convert" || p.Plan.Video.Rung != 1 || p.HLS == "" {
		t.Fatalf("play: %s", w.Body)
	}
	streamOf(t, e, p.URL, "seg-0.m4s")
	var session string
	e.s.db.QueryRow(`SELECT id FROM sessions LIMIT 1`).Scan(&session)
	if all, others := e.s.hls.Converting(""), e.s.hls.Converting(session); all != 1 || others != 0 {
		t.Fatalf("conversions counted: %d in all and %d of other viewers, want 1 and 0", all, others)
	}
	// So when this viewer presses Play again (to change the sound, say) the
	// film is still made at the best setting, while a film started from
	// another sign-in meanwhile is made one setting lighter.
	guest := sessionCookie(e.do("POST", "/api/login", remote, nil, map[string]string{"name": "owner", "password": "a good password"}))
	if guest == nil {
		t.Fatal("the second sign-in failed")
	}
	e.do("POST", "/api/capabilities", remote, guest, chromeLike)
	var again, other convertedAnswer
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &again)
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, guest, nil), &other)
	if again.Plan.Method != "convert" || again.Plan.Video.Rung != 1 || other.Plan.Method != "convert" || other.Plan.Video.Rung != 2 {
		t.Errorf("while one film is being converted, the same viewer's next Play is at setting %d (want 1) and another sign-in's at setting %d (want 2)",
			again.Plan.Video.Rung, other.Plan.Video.Rung)
	}
	// The lists go by an idle PC: a film is not judged by what the PC
	// happens to be doing this minute. Judged for the other sign-in, for
	// whom one conversion is under way, it still gets the best setting.
	var guestSession, owner string
	e.s.db.QueryRow(`SELECT id, user_id FROM sessions WHERE id <> ?`, session).Scan(&guestSession, &owner)
	copies, err := e.s.copiesOf(film)
	if err == nil {
		err = e.s.judge(&User{ID: owner, SessionID: guestSession}, copies)
	}
	if err != nil || len(copies) != 1 || copies[0].plan.Method != playback.Convert || copies[0].plan.Video.Rung != 1 {
		t.Errorf("the lists judge the film for a second viewer as %+v (%v), want converted at setting 1", copies, err)
	}
	if n := e.s.hls.Converting(""); n != 1 {
		t.Errorf("%d conversions are under way at the end, so the answers above were not given while exactly one was", n)
	}
	for cookie, played := range map[*http.Cookie][]convertedAnswer{c: {p, again}, guest: {other}} {
		for _, a := range played {
			e.do("POST", "/api/hls/"+a.HLS+"/stop", remote, cookie, nil)
		}
	}
}

// heldProgram is a small program that stands in for ffmpeg or ffprobe.
// While a file named "hold" lies in its folder it waits; while one named
// "fail" does, it fails; otherwise it runs the real program. Every start is
// noted.
type heldProgram struct {
	t         *testing.T
	dir, Path string
}

func newHeldProgram(t *testing.T, real string) *heldProgram {
	t.Helper()
	dir := t.TempDir()
	return &heldProgram{t: t, dir: dir, Path: script(t, `d='`+dir+`'
echo "$*" >> "$d/asked"
while [ -e "$d/hold" ]; do sleep 0.05; done
if [ -e "$d/fail" ]; then exit 1; fi
exec '`+real+`' "$@"`)}
}

// begin and end put the named file there and take it away.
func (p *heldProgram) begin(name string) {
	p.t.Helper()
	if err := os.WriteFile(filepath.Join(p.dir, name), nil, 0o600); err != nil {
		p.t.Fatal(err)
	}
}

func (p *heldProgram) end(name string) {
	p.t.Helper()
	if err := os.Remove(filepath.Join(p.dir, name)); err != nil {
		p.t.Fatal(err)
	}
}

// starts is how many times the program was started.
func (p *heldProgram) starts() int {
	b, _ := os.ReadFile(filepath.Join(p.dir, "asked"))
	return bytes.Count(b, []byte("\n"))
}

// takes sets one of the server's limits on waiting for the length of a test.
func takes(t *testing.T, limit *time.Duration, d time.Duration) {
	usual := *limit
	*limit = d
	t.Cleanup(func() { *limit = usual })
}

// oldFilmOn is a server that is given this program as its ffmpeg, and has
// one film in its library that has to be converted. The program is asked
// what it can do as soon as the server starts, before anyone needs to know.
func oldFilmOn(t *testing.T, ffmpeg *heldProgram) (e *env, c *http.Cookie, film string) {
	t.Helper()
	data := t.TempDir()
	d, err := db.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	e = &env{t: t, media: t.TempDir()}
	oldFilm(t, e, "Old Film (1999).mkv", "25")
	e.s, err = New(Config{DB: d, DataDir: data, Version: "test", Port: 8177, Assets: fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}},
		FFprobe: probe.Find(), FFmpeg: ffmpeg.Path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.s.Close() })
	until(t, "ffmpeg to be asked what it can do", func() bool { return ffmpeg.starts() > 0 })
	c = e.setup()
	e.s.InspectNow()
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	return e, c, e.firstItem(c, "Old Film")
}

// realFFmpeg finds ffmpeg, or skips the test (fails it where
// LM_REQUIRE_FFMPEG says it must be there).
func realFFmpeg(t *testing.T) string {
	t.Helper()
	ffmpeg := probe.FindFFmpeg()
	if ffmpeg == "" || probe.Find() == "" {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatal("ffmpeg and ffprobe were not found, and LM_REQUIRE_FFMPEG says they must be")
		}
		t.Skip("ffmpeg and ffprobe are not installed here")
	}
	return ffmpeg
}

// No list and no Play waits for as long as ffmpeg may take to say what it
// can do: the program is large, and on a PC that is busy starting up it can
// take its time, or hang. The fault: whoever asked first held a lock while
// ffmpeg ran, and every list and every Play queued behind it, for up to
// half a minute.
func TestNoListWaitsWhileTheConverterIsAsked(t *testing.T) {
	slow := newHeldProgram(t, realFFmpeg(t))
	slow.begin("hold") // ffmpeg does not answer until the test lets it
	takes(t, &abilityAskLimit, 10*time.Minute)
	takes(t, &abilityWait, 50*time.Millisecond)
	takes(t, &playWait, 50*time.Millisecond)
	e, c, film := oldFilmOn(t, slow)

	// The list is answered while ffmpeg is still being asked. It does not
	// call the film unplayable, which would be on the page long after it
	// has stopped being true.
	const notYet = "still finding out what its converter can do"
	if it := listed(t, e, c, film); it.Playable != "unknown" || it.PCCannot || !strings.Contains(strings.Join(it.Reasons, " "), notYet) {
		t.Errorf("the list, while ffmpeg has not answered: %s (the PC cannot: %v) %q", it.Playable, it.PCCannot, it.Reasons)
	}
	if got := convertsPictures(t, e, c); got != "unknown" {
		t.Errorf("the settings page is told %q while ffmpeg has not answered", got)
	}
	// Whoever presses Play is told what is true, and that it will pass.
	var p convertedAnswer
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &p)
	if p.Plan.Playable != "no" || !p.Plan.PCCannot || p.HLS != "" || !strings.Contains(strings.Join(p.Plan.Reasons, " "), notYet) {
		t.Errorf("Play, while ffmpeg has not answered: %+v", p)
	}

	// The short wait is counted from when ffmpeg was asked. Once it is over
	// nobody waits it out again.
	abilityWait = time.Minute
	cv := e.s.helpers.convert
	cv.mu.Lock()
	cv.askedAt = cv.askedAt.Add(-time.Hour)
	cv.mu.Unlock()
	start := time.Now()
	it := listed(t, e, c, film)
	if took := time.Since(start); it.Playable != "unknown" || took > 30*time.Second {
		t.Errorf("a list long after ffmpeg was asked took %v and says %q", took, it.Playable)
	}
	if _, state := e.s.abilities(); state != playback.ConverterAsked {
		t.Fatalf("ffmpeg answered although the test holds it (%q), so this test proves nothing", state)
	}

	// Play waits longer than a list does: whoever pressed it would rather
	// wait than be sent away.
	playWait = time.Minute
	go func() {
		time.Sleep(300 * time.Millisecond) // by now Play is waiting
		os.Remove(filepath.Join(slow.dir, "hold"))
	}()
	p = convertedAnswer{}
	w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	decode(t, w, &p)
	if p.Plan.Method != "convert" || p.HLS == "" {
		t.Errorf("Play, with ffmpeg answering while it waits: %s", w.Body)
	}
	if it := listed(t, e, c, film); it.Playable != "yes" || it.Method != "convert" {
		t.Errorf("the list, once ffmpeg has answered: %s/%s %q", it.Playable, it.Method, it.Reasons)
	}
}

// When ffmpeg cannot be asked (it fails, as on a PC that is short of memory
// while it starts up), it is asked again a minute later and not before: not
// by every list in between, and not never.
func TestAConverterThatCouldNotBeAskedIsAskedAgainLater(t *testing.T) {
	broken := newHeldProgram(t, realFFmpeg(t))
	broken.begin("fail")
	takes(t, &abilityWait, time.Minute)
	e, c, film := oldFilmOn(t, broken)
	one := broken.starts()
	const silent = "did not answer when the app asked what it can do"
	for i := 0; i < 12; i++ {
		if it := listed(t, e, c, film); it.Playable != "no" || !it.PCCannot || !strings.Contains(strings.Join(it.Reasons, " "), silent) {
			t.Fatalf("the list after a failed ask: %s (the PC cannot: %v) %q", it.Playable, it.PCCannot, it.Reasons)
		}
	}
	var p convertedAnswer
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, c, nil), &p)
	if p.Plan.Playable != "no" || !p.Plan.PCCannot || p.HLS != "" || !strings.Contains(strings.Join(p.Plan.Reasons, " "), silent) {
		t.Errorf("Play after a failed ask: %+v", p)
	}
	if got := convertsPictures(t, e, c); got != "unknown" {
		t.Errorf("the settings page is told %q after a failed ask", got)
	}
	if n := broken.starts(); n != one {
		t.Errorf("ffmpeg was started %d more times within the minute", n-one)
	}
	cv := e.s.helpers.convert
	cv.mu.Lock()
	if after := cv.retryAt.Sub(cv.askedAt); after < 30*time.Second || after > 2*time.Minute {
		t.Errorf("ffmpeg is asked again %v after an ask that failed; want about a minute", after)
	}
	// A minute later (the test moves the mark, not the clock) the next list
	// has it asked again, and waits the moment that takes.
	broken.end("fail")
	cv.retryAt = time.Now()
	cv.mu.Unlock()
	if it := listed(t, e, c, film); it.Playable != "yes" || it.Method != "convert" {
		t.Errorf("the list that had ffmpeg asked a second time: %s/%s %q", it.Playable, it.Method, it.Reasons)
	}
}

// ffmpeg may also never answer: it hangs, as programs do that a virus
// scanner holds back. It is given up on after a while and asked again later,
// as when it fails. Without that limit every film that needs converting
// would be "not known yet" until the program is next started, and each Play
// of one would wait for nothing.
func TestAConverterThatHangsWhenAskedIsGivenUpOn(t *testing.T) {
	hung := newHeldProgram(t, realFFmpeg(t))
	hung.begin("hold") // and it is never let go
	takes(t, &abilityAskLimit, 300*time.Millisecond)
	takes(t, &abilityWait, 10*time.Millisecond)
	e, c, film := oldFilmOn(t, hung)
	until(t, "ffmpeg to be given up on", func() bool {
		_, state := e.s.abilities()
		return state == playback.ConverterSilent
	})
	if it := listed(t, e, c, film); it.Playable != "no" || !it.PCCannot || !strings.Contains(strings.Join(it.Reasons, " "), "did not answer when the app asked what it can do") {
		t.Errorf("the list, once ffmpeg was given up on: %s (the PC cannot: %v) %q", it.Playable, it.PCCannot, it.Reasons)
	}
}

// playedWhileAsked presses Play while ffmpeg has not said what it can do
// (see stillAsked), and has ffmpeg answer once Play has not come back for as
// long as given. It returns what Play said, and whether it had waited.
func (e *env) playedWhileAsked(t *testing.T, c *http.Cookie, film string, long time.Duration, answer func()) (w *httptest.ResponseRecorder, waited bool) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w = e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	}()
	select {
	case <-done:
	case <-time.After(long):
		waited = true
	}
	answer()
	<-done
	return w, waited
}

// A film may play as it is and still be better converted: a 4K film, for a
// device that says it does not play 4K smoothly. Whoever presses Play just
// after the program has started waits for ffmpeg's answer then too. The
// fault: only a film that would otherwise have been refused waited. This one
// was sent as it is, to stutter or not play at all, and was converted when
// Play was pressed a few seconds later.
func TestAFilmTheDeviceWarnedAboutWaitsForTheConvertersAnswer(t *testing.T) {
	takes(t, &playWait, 2*time.Minute)
	e := newConvertEnv(t)
	made(t, "make a film browsers play", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=8", "-f", "lavfi", "-i", "sine=frequency=440:duration=8",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", filepath.Join(e.media, "Large Film (2019).mkv"))
	c := e.setup()
	settled(t, e)
	film := e.firstItem(c, "Large Film")
	// The library takes it for a 4K one, which would take this test longer
	// to make than all the rest of it.
	if _, err := e.s.db.Exec(`UPDATE streams SET width=3840, height=2160 WHERE kind='video'`); err != nil {
		t.Fatal(err)
	}
	e.do("POST", "/api/capabilities", remote, c, map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true}, "video": map[string]bool{"h264": true},
		"audio": map[string]bool{"aac": true}, "hls": true, "tall": map[string]bool{"h264": false}, "pageFullscreen": true})
	answer := stillAsked(t, e)

	// The list says what is true either way: it plays.
	if it := listed(t, e, c, film); it.Playable != "yes" || it.Method != "direct" {
		t.Errorf("the list, while ffmpeg has not answered: %s/%s %q", it.Playable, it.Method, it.Reasons)
	}
	w, waited := e.playedWhileAsked(t, c, film, 300*time.Millisecond, answer)
	var p convertedAnswer
	decode(t, w, &p)
	if !waited || p.Plan.Method != "convert" || p.HLS == "" {
		t.Errorf("Play, with ffmpeg answering a moment later (it waited: %v): %s", waited, w.Body)
	}
	if it := listed(t, e, c, film); it.Playable != "yes" || it.Method != "convert" {
		t.Errorf("the list, once ffmpeg has answered: %s/%s %q", it.Playable, it.Method, it.Reasons)
	}
}

// Everything else is played and listed at once, whatever ffmpeg is doing: a
// film that plays as it is, and one that no converter would help.
func TestAFilmThatPlaysDoesNotWaitForTheConvertersAnswer(t *testing.T) {
	takes(t, &playWait, 2*time.Minute)
	caps := func(smooth bool) map[string]any {
		return map[string]any{"containers": map[string]bool{"mp4": true}, "video": map[string]bool{"h264": true, "hevc": true, "hevc10": true}, "audio": map[string]bool{"aac": true},
			"hls": true, "tall": map[string]bool{"h264": smooth, "hevc": smooth, "hevc10": smooth}, "pageFullscreen": true}
	}
	const hdr = `color_transfer='smpte2084', codec_tag='hvc1'`
	for _, tc := range []struct {
		name           string
		picture, about string
		smooth, waits  bool
	}{
		{"a 1080p film", picture("h264", 8, 1920, 1080), "", false, false},
		{"a 4K film on a device that plays 4K smoothly", picture("h264", 8, 3840, 2160), "", true, false},
		// This one waits like any other 4K film the device warned about: most
		// converters can turn HDR into normal colour.
		{"a 4K HDR film on a device that does not", picture("hevc", 10, 3840, 2160), hdr, false, true},
	} {
		v := oneCopy(t, "mp4", tc.picture, tc.about)
		pretendPictures(t, v.env)
		v.do("POST", "/api/capabilities", remote, v.c, caps(tc.smooth))
		answer := stillAsked(t, v.env)
		if it := listed(t, v.env, v.c, v.film); it.Playable != "yes" || it.Method != "direct" {
			t.Errorf("%s: the list, while ffmpeg has not answered: %s/%s %q", tc.name, it.Playable, it.Method, it.Reasons)
		}
		long := 30 * time.Second
		if tc.waits {
			long = 300 * time.Millisecond
		}
		w, waited := v.playedWhileAsked(t, v.c, v.film, long, answer)
		if tc.waits {
			if !waited {
				t.Errorf("%s: Play did not wait for ffmpeg's answer: %s", tc.name, w.Body)
			}
			continue
		}
		var p convertedAnswer
		decode(t, w, &p)
		if waited || p.Plan.Playable != "yes" || p.Plan.Method != "direct" {
			t.Errorf("%s: Play, while ffmpeg has not answered (it waited: %v): %s", tc.name, waited, w.Body)
		}
	}
}

// A look at a film on a disk that is slow to wake up is not waited for
// without end. Play says that the film could not be read in time, which is
// not that it cannot be played; the look carries on, and the next Play
// finds what it found.
func TestPlayDoesNotWaitWithoutEndForALookAtTheFilm(t *testing.T) {
	takes(t, &playWait, time.Minute)
	takes(t, &filmLookLimit, 200*time.Millisecond)
	e := newConvertEnv(t)
	oldFilm(t, e, "Old Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Old Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	asleep := newHeldProgram(t, e.s.ffprobe)
	asleep.begin("hold")
	e.s.ffprobe = asleep.Path

	tooSlow := func(when string) {
		t.Helper()
		w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "could not read the film in time") {
			t.Errorf("play %s: %d %s", when, w.Code, w.Body)
		}
		if n := e.s.hls.Sessions(); n != 0 {
			t.Errorf("%d conversions were opened", n)
		}
	}
	// A look has a limit of its own as well. Running into it says nothing
	// about the film, so that is not remembered as a film that cannot be
	// read: the next Play looks again.
	tooSlow("with a look that is given up")
	// (Long enough for the look to have begun, also on a PC that is busy.)
	filmLookLimit, playWait = time.Minute, time.Second
	before := asleep.starts()
	tooSlow("while the disk sleeps")
	tooSlow("again") // which joins the same look
	if n := asleep.starts() - before; n != 1 {
		t.Errorf("ffprobe was started %d times for one look", n)
	}
	asleep.end("hold")
	playWait = time.Minute
	var p convertedAnswer
	w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	decode(t, w, &p)
	if p.Plan.Method != "convert" || p.HLS == "" {
		t.Errorf("play once the disk is awake: %s", w.Body)
	}
}

// Two films on a disk that does not answer (a USB drive that has died, a
// network folder whose PC is off) hold up only the films beside them. The
// fault: they held both of the places there were for looking at films, so a
// film on a healthy disk was refused as well, with a sentence that blamed the
// disk it was on.
func TestADiskThatDoesNotAnswerHoldsUpOnlyItsOwnFilms(t *testing.T) {
	takes(t, &playWait, 200*time.Millisecond)
	takes(t, &filmLookLimit, 10*time.Minute) // the looks at the first two go on for the whole test
	e := newConvertEnv(t)
	for _, title := range []string{"Stuck One", "Stuck Two", "Film Beside Them"} {
		oldFilm(t, e, title+" (1999).mkv", "25")
	}
	c := e.setup()
	elsewhere := t.TempDir()
	makeFilm(t, filepath.Join(elsewhere, "Healthy Film (1999).mkv"), "320x180", "25", 14, "ac3")
	if w := e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": elsewhere}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	settled(t, e)
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	notes := t.TempDir()
	e.s.ffprobe = script(t, `case "$*" in *Stuck*)
	echo stuck >> '`+notes+`/stuck'
	while [ ! -e '`+notes+`/over' ]; do sleep 0.05; done ;;
esac
exec '`+e.s.ffprobe+`' "$@"`)
	play := func(title string) *httptest.ResponseRecorder {
		return e.do("POST", "/api/items/"+e.firstItem(c, title)+"/play", remote, c, nil)
	}
	for i, title := range []string{"Stuck One", "Stuck Two"} {
		if w := play(title); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("play of a film on a disk that does not answer: %d %s", w.Code, w.Body)
		}
		until(t, title+" to be looked at", func() bool {
			b, _ := os.ReadFile(filepath.Join(notes, "stuck"))
			return bytes.Count(b, []byte("\n")) == i+1
		})
	}
	// This one has not been looked at at all, so nothing is said about it.
	w := play("Film Beside Them")
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "still busy with other films") || strings.Contains(w.Body.String(), "disk") {
		t.Errorf("play of a film whose turn has not come: %d %s", w.Code, w.Body)
	}
	playWait = time.Minute
	for _, title := range []string{"Healthy Film", "Film Beside Them"} {
		var p convertedAnswer
		w = play(title)
		decode(t, w, &p)
		if w.Code != 200 || p.Plan.Method != "convert" || p.HLS == "" {
			t.Errorf("play of %s: %d %s", title, w.Code, w.Body)
		}
		// The disk is back before the second of them is started.
		os.WriteFile(filepath.Join(notes, "over"), nil, 0o600)
	}
}

// Only a few films are looked at at once, however many are started
// together: each look reads from the disk the films are on.
func TestOnlyAFewFilmsAreLookedAtAtOnce(t *testing.T) {
	takes(t, &playWait, time.Minute) // the last of six has to wait its turn, however slow this machine is
	e := newConvertEnv(t)
	oldFilm(t, e, "Old Film (1990).mkv", "25")
	b, err := os.ReadFile(filepath.Join(e.media, "Old Film (1990).mkv"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 6; i++ {
		os.WriteFile(filepath.Join(e.media, fmt.Sprintf("Old Film (%d).mkv", 1990+i)), b, 0o644)
	}
	c := e.setup()
	e.s.InspectNow()
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	var movies struct{ Items []itemView }
	decode(t, e.do("GET", "/api/movies", remote, c, nil), &movies)
	var films []string
	for _, it := range movies.Items {
		if it.Title == "Old Film" {
			films = append(films, it.ID)
		}
	}
	if len(films) != 6 {
		t.Fatalf("the library holds %d of the 6 films", len(films))
	}
	ffprobe := newCounted(t, `'`+e.s.ffprobe+`' "$@"`)
	e.s.ffprobe = ffprobe.Path
	for _, w := range together(len(films), func(i int) *httptest.ResponseRecorder {
		return e.do("POST", "/api/items/"+films[i]+"/play", remote, c, nil)
	}) {
		var p convertedAnswer
		decode(t, w, &p)
		if p.Plan.Method != "convert" || p.HLS == "" {
			t.Errorf("play: %s", w.Body)
		}
	}
	if most := ffprobe.atOnce(); most == 0 || most > 2 {
		t.Errorf("%d looks ran at the same time, and the most allowed is 2", most)
	}
}

// A film whose file is gone (a drive that was unplugged) is answered the way
// every other film that needs the converter is: it is not available. The
// fault: the look at its picture came before the check that the file is
// there, so the answer was that the PC could not work out how to convert it,
// with a link to a file that does not exist.
func TestAMissingFilmIsNotLookedAt(t *testing.T) {
	e := newConvertEnv(t)
	oldFilm(t, e, "Old Film (1999).mkv", "25")
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Old Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	if err := os.Remove(filepath.Join(e.media, "Old Film (1999).mkv")); err != nil {
		t.Fatal(err)
	}
	ffprobe := newCounted(t, `'`+e.s.ffprobe+`' "$@"`)
	e.s.ffprobe = ffprobe.Path
	if w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "not where it was") {
		t.Errorf("play of a film whose file is gone: %d %s", w.Code, w.Body)
	}
	if n := ffprobe.runs(); n != 0 {
		t.Errorf("ffprobe was run %d times on a file that is not there", n)
	}
}

// A film is played as its file is when Play is pressed, not as the library
// last noted it. The fault: a file replaced by another of the same name, and
// played before the library had been looked over again, was converted by what
// had been found out about the old one (its length, its size, its rate). The
// list of cuts of a film that is only repackaged was kept the same way, and
// afterwards still had the old film's length: the end of a longer one came
// in one huge chunk, and a shorter one had chunks at its end that do not
// exist.
func TestAReplacedFileIsPlayedAsItIsNow(t *testing.T) {
	e := newConvertEnv(t)
	converted, repackaged := filepath.Join(e.media, "Changing Film (2003).mkv"), filepath.Join(e.media, "Another Film (2004).mkv")
	inH264 := func(path, size, seconds string) {
		made(t, "make "+filepath.Base(path), "-f", "lavfi", "-i", "testsrc2=size="+size+":rate=25:duration="+seconds, "-f", "lavfi", "-i", "sine=frequency=440:duration="+seconds,
			"-c:v", "libx264", "-preset", "ultrafast", "-g", "50", "-pix_fmt", "yuv420p", "-c:a", "ac3", path)
	}
	makeFilm(t, converted, "320x180", "25", 14, "ac3")
	inH264(repackaged, "320x180", "20")
	c := e.setup()
	settled(t, e)
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	// play presses Play and reads the list of chunks it is given.
	play := func(title, method string, seconds float64) (p convertedAnswer, chunks int) {
		t.Helper()
		var length struct{ DurationMs int64 }
		w := e.do("POST", "/api/items/"+e.firstItem(c, title)+"/play", remote, c, nil)
		decode(t, w, &p)
		decode(t, w, &length)
		if p.Plan.Method != method || p.HLS == "" {
			t.Fatalf("play: %s", w.Body)
		}
		listed, longest := 0.0, 0.0
		for _, long := range chunksOf(t, e, p.URL) {
			chunks, listed, longest = chunks+1, listed+long, max(longest, long)
		}
		if near := func(got float64) bool { return got > seconds-0.2 && got < seconds+0.2 }; !near(listed) || !near(float64(length.DurationMs)/1000) {
			t.Errorf("%s is %g seconds long now; its chunks last %g seconds together, and the answer says %d ms", title, seconds, listed, length.DurationMs)
		}
		if longest > 9 {
			t.Errorf("%s is %g seconds long now, and has a chunk of %g seconds", title, seconds, longest)
		}
		return p, chunks
	}
	// Every chunk of a list is there, the last one too.
	complete := func(p convertedAnswer, chunks int) {
		t.Helper()
		if w := e.do("GET", strings.TrimSuffix(p.URL, "index.m3u8")+chunkName(chunks-1), remote, nil, nil); w.Code != 200 || w.Body.Len() == 0 {
			t.Errorf("the last of %d chunks: %d %s", chunks, w.Code, w.Body)
		}
		e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
	}
	p, chunks := play("Changing Film", "convert", 14)
	if chunks != 5 {
		t.Fatalf("14 seconds cut every 3 should be 5 chunks, got %d", chunks)
	}
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
	p, chunks = play("Another Film", "audio", 20)
	if chunks != 4 {
		t.Fatalf("20 seconds cut at about every 6 should be 4 chunks, got %d", chunks)
	}
	complete(p, chunks)

	// The new files are half as large and shorter.
	makeFilm(t, converted, "160x90", "25", 8, "ac3")
	inH264(repackaged, "160x90", "8")
	p, chunks = play("Changing Film", "convert", 8)
	if chunks != 3 {
		t.Errorf("the film is now 8 seconds long, which is 3 chunks, and its list has %d", chunks)
	}
	if got := described(t, streamOf(t, e, p.URL, "seg-0.m4s"), "codec_name,width,height"); len(got) != 2 || got[0] != "h264,160,90" {
		t.Errorf("the stream holds %q, want the new file's picture, 160 by 90", got)
	}
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
	p, chunks = play("Another Film", "audio", 8)
	if chunks != 2 {
		t.Errorf("the repackaged film is now 8 seconds long, which is 2 chunks, and its list has %d", chunks)
	}
	complete(p, chunks)

	// And these are longer than the first ones were.
	inH264(repackaged, "160x90", "50")
	p, chunks = play("Another Film", "audio", 50)
	if chunks < 8 {
		t.Errorf("the repackaged film is now 50 seconds long, and its list has %d chunks", chunks)
	}
	complete(p, chunks)
}

// The new file need not be made like the old one. Its format, its tracks and
// its subtitles are what is in it now, too: the decision is made for those,
// and the subtitles it offers are the ones that are fetched.
func TestWhatIsInAReplacedFileIsReadWhenItIsPlayed(t *testing.T) {
	e := newConvertEnv(t)
	path := filepath.Join(e.media, "Changing Film (2003).mkv")
	c := e.setup() // the film is not there yet
	film := func(picture, sound string, sounds int, captions ...string) {
		t.Helper()
		args := []string{"-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration=12", "-f", "lavfi", "-i", "sine=frequency=440:duration=12"}
		if len(captions) > 0 {
			srt := filepath.Join(t.TempDir(), "in.srt")
			if err := os.WriteFile(srt, []byte(numbered(captions)), 0o600); err != nil {
				t.Fatal(err)
			}
			args = append(args, "-i", srt, "-map", "2:s", "-c:s", "srt")
		}
		args = append(args, "-map", "0:v", "-c:v", picture, "-g", "50", "-pix_fmt", "yuv420p", "-c:a", sound)
		for i := 0; i < sounds; i++ {
			args = append(args, "-map", "1:a")
		}
		made(t, "make the film", append(args, path)...)
	}
	play := func() (p playAnswer) {
		t.Helper()
		decode(t, e.do("POST", "/api/items/"+e.firstItem(c, "Changing Film")+"/play", remote, c, nil), &p)
		if p.HLS != "" {
			e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
		}
		return p
	}
	subtitle := func(p playAnswer) string {
		t.Helper()
		if len(p.Subtitles) != 1 {
			t.Fatalf("the film has one subtitle, and Play offers %+v", p.Subtitles)
		}
		w := e.do("GET", p.Subtitles[0].URL, remote, c, nil)
		if w.Code != 200 {
			t.Errorf("the subtitle Play offers: %d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}

	film("libx264", "ac3", 1)
	e.do("POST", "/api/libraries/scan", remote, c, nil)
	settled(t, e)
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	if p := play(); p.Plan.Method != "audio" || len(p.Audio) != 1 || len(p.Subtitles) != 0 {
		t.Fatalf("the first film: %+v", p)
	}
	// From here on the library is not looked over again.
	film("libx264", "ac3", 2, "The words of the second film")
	p := play()
	if p.Plan.Method != "audio" || len(p.Audio) != 2 {
		t.Errorf("a film with two sound tracks: %+v", p)
	}
	if text := subtitle(p); !strings.Contains(text, "The words of the second film") {
		t.Errorf("the second film's subtitle: %q", text)
	}
	film("mpeg4", "ac3", 1, "Other words, in the third")
	if p = play(); p.Plan.Method != "convert" || len(p.Audio) != 1 {
		t.Errorf("a film in a format no browser plays: %+v", p)
	}
	if text := subtitle(p); !strings.Contains(text, "Other words, in the third") {
		t.Errorf("the third film's subtitle: %q", text)
	}
	film("libx264", "aac", 1)
	if p = play(); p.Plan.Method != "direct" || !strings.HasPrefix(p.URL, "/stream/") || p.HLS != "" {
		t.Errorf("a film that plays as it is: %+v", p)
	}
	// One that cannot be read is played by what was known before, as every
	// broken file is.
	if err := os.WriteFile(path, []byte("no film at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p = play(); p.Plan.Method != "audio" || p.HLS == "" {
		t.Errorf("a file that is no film: %+v", p)
	}
}

// inTwoLanguages makes a film with sound and subtitles in two languages, in
// this order. If it replaces another it has another date, as it would have at
// home. (Both are of the same size, and a fast machine makes them within the
// same second.)
func inTwoLanguages(t *testing.T, path, sound, first, second string) {
	t.Helper()
	date := time.Now().Add(-time.Hour)
	if old, err := os.Stat(path); err == nil {
		date = old.ModTime().Add(time.Minute)
	}
	srt := filepath.Join(t.TempDir(), "in.srt")
	if err := os.WriteFile(srt, []byte(numbered([]string{"Words"})), 0o600); err != nil {
		t.Fatal(err)
	}
	made(t, "make "+filepath.Base(path), "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration=12", "-f", "lavfi", "-i", "sine=frequency=440:duration=12", "-i", srt,
		"-map", "0:v", "-map", "1:a", "-map", "1:a", "-map", "2:s", "-map", "2:s", "-c:v", "libx264", "-preset", "ultrafast", "-g", "50", "-pix_fmt", "yuv420p", "-c:a", sound, "-c:s", "srt",
		"-metadata:s:a:0", "language="+first, "-metadata:s:a:1", "language="+second, "-metadata:s:s:0", "language="+first, "-metadata:s:s:1", "language="+second, path)
	if err := os.Chtimes(path, date, date); err != nil {
		t.Fatal(err)
	}
}

// The page says which track was picked by its place in the list it was given.
// The fault: a film or an episode was replaced by another file, Play offered
// what is in the new one, and the pick was read against the old one. With the
// tracks in another order, English was picked and Norwegian was remembered,
// for an episode for the whole show.
func TestAPickInAReplacedFileIsWhatWasPicked(t *testing.T) {
	e := newConvertEnv(t)
	season := filepath.Join(e.media, "TV", "Changing Show", "Season 01")
	if err := os.MkdirAll(season, 0o755); err != nil {
		t.Fatal(err)
	}
	first, second := filepath.Join(season, "Changing Show - S01E01.mkv"), filepath.Join(season, "Changing Show - S01E02.mkv")
	asItIs := filepath.Join(e.media, "Changing Film (2003).mkv")
	inTwoLanguages(t, first, "ac3", "eng", "nor")
	inTwoLanguages(t, second, "ac3", "eng", "nor")
	inTwoLanguages(t, asItIs, "aac", "eng", "nor")
	c := e.setup()
	settled(t, e)
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	// The library is not looked over again until the end.
	inTwoLanguages(t, first, "ac3", "nor", "eng")
	inTwoLanguages(t, asItIs, "aac", "nor", "eng")

	play := func(id, method string) (p playAnswer) {
		t.Helper()
		w := e.do("POST", "/api/items/"+id+"/play", remote, c, nil)
		decode(t, w, &p)
		if p.Plan.Method != method || len(p.Audio) != 2 || len(p.Subtitles) != 2 {
			t.Fatalf("play: %d %s", w.Code, w.Body)
		}
		if p.HLS != "" {
			e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
		}
		return p
	}
	// starts is the languages a film starts with.
	starts := func(p playAnswer) string {
		audio, sub := selected(p)
		for _, s := range p.Subtitles {
			if s.Key == sub {
				return p.Audio[audio].Language + " " + s.Language
			}
		}
		return p.Audio[audio].Language
	}
	// pick picks the sound and the subtitles of a language from what was
	// offered, as the page does.
	pick := func(id string, from playAnswer, language string) {
		t.Helper()
		body := map[string]any{"audioLang": language, "subLang": language, "subsOn": true}
		for _, a := range from.Audio {
			if a.Language == language {
				body["audioIndex"] = a.Index
			}
		}
		for _, s := range from.Subtitles {
			if s.Language == language {
				body["subKey"] = s.Key
			}
		}
		if w := e.do("PUT", "/api/items/"+id+"/choice", remote, c, body); w.Code != 200 || len(body) != 5 {
			t.Fatalf("pick %v: %d %s", body, w.Code, w.Body)
		}
	}

	one, two := e.episode(c, "Changing Show", 1, 1).ID, e.episode(c, "Changing Show", 1, 2).ID
	for _, language := range []string{"en", "no"} {
		p := play(one, "audio")
		if p.Audio[0].Language != "no" || p.Audio[1].Language != "en" {
			t.Fatalf("the episode's new file has Norwegian first, and Play offers %+v", p.Audio)
		}
		pick(one, p, language)
		if got := starts(play(one, "audio")); got != language+" "+language {
			t.Errorf("%s was picked, and the episode starts again with %s", language, got)
		}
		if got := starts(play(two, "audio")); got != language+" "+language {
			t.Errorf("%s was picked, and the next episode starts with %s", language, got)
		}
	}

	// A film that is sent as it is, is offered by what the library knows, and
	// what is picked from that is remembered for what it was called.
	film := e.firstItem(c, "Changing Film")
	p := play(film, "direct")
	if p.Audio[0].Language != "en" {
		t.Fatalf("the library knows the old file, which has English first, and Play offers %+v", p.Audio)
	}
	pick(film, p, "no")
	e.do("POST", "/api/libraries/scan", remote, c, nil)
	settled(t, e)
	if got := starts(play(film, "direct")); got != "no no" {
		t.Errorf("Norwegian was picked, and the film starts with %s when the library has been looked over", got)
	}
}

// A film whose file has been replaced is not played as the old one was
// because the disk is slow: until it is known what is in the new file, the
// viewer is told to try again.
func TestAReplacedFileOnASlowDiskIsNotPlayedAsTheOldOne(t *testing.T) {
	e := newConvertEnv(t)
	path := filepath.Join(e.media, "Changing Film (2003).mkv")
	inTwoLanguages(t, path, "ac3", "eng", "nor")
	c := e.setup()
	settled(t, e)
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	film := e.firstItem(c, "Changing Film")
	inTwoLanguages(t, path, "ac3", "nor", "eng")
	asleep := newHeldProgram(t, e.s.ffprobe)
	asleep.begin("hold")
	e.s.ffprobe = asleep.Path

	takes(t, &playWait, 50*time.Millisecond)
	w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	// (On a busy machine the look may not even have begun by then. The
	// reason that is given is then another one.)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || !strings.Contains(strings.ToLower(w.Body.String()), "try again in a moment") {
		t.Errorf("play while the disk sleeps: %d %s", w.Code, w.Body)
	}
	if n := e.s.hls.Sessions(); n != 0 {
		t.Errorf("%d conversions were opened", n)
	}
	asleep.end("hold")
	playWait = time.Minute
	var p playAnswer
	w = e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	decode(t, w, &p)
	if w.Code != 200 || p.HLS == "" || len(p.Audio) != 2 || p.Audio[0].Language != "no" {
		t.Errorf("play once it is awake: %d %s", w.Code, w.Body)
	}
}

// A picture that is no larger than the setting's frame arrives at its own
// size, also when it was filmed with the phone held upright. (Fitted by its
// height, this clip came out 270 by 480, with the answer saying that nothing
// was lost.)
func TestAnUprightClipThatFitsKeepsItsSize(t *testing.T) {
	e := newConvertEnv(t)
	// Stored lying down and marked as turned, the way phones do it.
	lying := filepath.Join(t.TempDir(), "lying.mp4")
	makeFilm(t, lying, "640x360", "30", 8, "aac")
	made(t, "mark a clip as turned", "-display_rotation", "90", "-i", lying, "-c", "copy", filepath.Join(e.media, "Upright Clip (2015).mp4"))
	c := e.setup()
	e.s.InspectNow()
	clip := e.firstItem(c, "Upright Clip")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	var p convertedAnswer
	w := e.do("POST", "/api/items/"+clip+"/play", remote, c, map[string]any{"lower": 5}) // 480p, the lightest
	decode(t, w, &p)
	if p.Plan.Method != "convert" || p.Plan.Video.Rung != 5 || len(p.Plan.Lost) != 0 {
		t.Fatalf("play: %s", w.Body)
	}
	if got := described(t, streamOf(t, e, p.URL, "seg-0.m4s"), "codec_name,width,height"); len(got) != 2 || got[0] != "h264,360,640" {
		t.Errorf("the stream holds %q, want the clip upright at its own size, 360 by 640", got)
	}
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
}

// lookAnswering stands a program in for ffprobe that answers a look at the
// picture of a film 14 seconds long with the two frame rates given: the
// average, and the one the frames' times are counted in.
func lookAnswering(t *testing.T, average, base string) string {
	t.Helper()
	return script(t, `case "$*" in
*packet=pts_time,flags*) echo '{"packets":[{"pts_time":"13.900000","flags":"K_"}]}' ;;
*packet=stream_index,*) echo '{"packets":[{"stream_index":1,"pts_time":"13.900000","duration_time":"0.032000"}],"streams":[{"index":1}]}' ;;
*) echo '{"packets":[{"pts_time":"0.000000","flags":"K_"}],"streams":[{"width":320,"height":180,"sample_aspect_ratio":"1:1","r_frame_rate":"`+base+
		`","avg_frame_rate":"`+average+`","start_time":"0.000000"}],"format":{"format_name":"matroska,webm","start_time":"0.000000","duration":"14.000000"}}' ;;
esac`)
}

// What the answer says is lost and what the converter does come from the
// same number. The fault: the answer went by the frame rate the library had
// noted, and the converter by the one found when the picture is looked at.
// Where they differed, a film could have every second picture left out
// without the answer saying so, or the other way round.
func TestWhatIsSaidToBeLostIsWhatTheConverterDoes(t *testing.T) {
	for _, tc := range []struct {
		name           string
		library        string // the rate the library noted
		average, base  string // the rates the look finds
		arrives        string // the rate the film arrives at, at the setting that halves fast films
		everySecondOut bool
	}{
		{"a film that states no steady rate and counts in thousandths", "25", "0/0", "1000/1", "30/1", true}, // taken for 60 a second
		{"a film the library took for a fast one", "50", "25/1", "25/1", "25/1", false},
		{"a fast film", "50", "50/1", "50/1", "25/1", true},
	} {
		e := newConvertEnv(t)
		oldFilm(t, e, "Old Film (1999).mkv", tc.library)
		c := e.setup()
		e.s.InspectNow()
		film := e.firstItem(c, "Old Film")
		e.do("POST", "/api/capabilities", remote, c, chromeLike)
		e.s.ffprobe = lookAnswering(t, tc.average, tc.base)

		var p convertedAnswer
		w := e.do("POST", "/api/items/"+film+"/play", remote, c, map[string]any{"lower": 4})
		decode(t, w, &p)
		if p.Plan.Method != "convert" || p.Plan.Video.Rung != 4 || p.HLS == "" {
			t.Fatalf("%s: play: %s", tc.name, w.Body)
		}
		if said := strings.Contains(strings.Join(p.Plan.Lost, " "), "second picture"); said != tc.everySecondOut {
			t.Errorf("%s: the answer lists as lost %q", tc.name, p.Plan.Lost)
		}
		if got := described(t, streamOf(t, e, p.URL, "seg-0.m4s", "seg-1.m4s"), "codec_name,r_frame_rate"); len(got) != 2 || got[0] != "h264,"+tc.arrives {
			t.Errorf("%s: the stream holds %q, want the picture at %s a second", tc.name, got, tc.arrives)
		}
		e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
	}
}

// Where the sound a viewer prefers stands in the way of a film whose picture
// is converted, the film is played with its own main sound. It is so also
// after the look at its picture, when the decision is made a second time.
func TestAConvertedFilmFallsBackToItsMainSound(t *testing.T) {
	e := newConvertEnv(t)
	made(t, "make the film", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=8",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=8", "-f", "lavfi", "-i", "sine=frequency=880:duration=8", "-map", "0:v", "-map", "1:a", "-map", "2:a",
		"-c:v", "mpeg4", "-q:v", "6", "-c:a:0", "ac3", "-c:a:1", "flac", "-metadata:s:a:0", "language=eng", "-metadata:s:a:1", "language=nor",
		"-disposition:a:0", "default", "-disposition:a:1", "0", filepath.Join(e.media, "Two Sounds (1999).mkv"))
	c := e.setup()
	e.s.InspectNow()
	film := e.firstItem(c, "Two Sounds")
	// Dolby is all the sound this device plays, so nothing can be converted
	// to what it would take the Norwegian track as.
	e.do("POST", "/api/capabilities", remote, c, map[string]any{"containers": map[string]bool{"mp4": true}, "video": map[string]bool{"h264": true}, "audio": map[string]bool{"ac3": true}, "hls": true})
	if w := e.do("PUT", "/api/prefs", remote, c, map[string]string{"audioLang": "no", "subLang": "", "subs": "off"}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	var p playAnswer
	w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	decode(t, w, &p)
	if p.Plan.Method != "convert" || p.Plan.AudioTrack != 0 || !p.Plan.AudioCopy || p.HLS == "" {
		t.Fatalf("play: %s", w.Body)
	}
	if got := described(t, streamOf(t, e, p.URL, "seg-0.m4s"), "codec_name"); len(got) != 2 || got[0] != "h264" || got[1] != "ac3" {
		t.Errorf("the stream holds %q, want the converted picture and the untouched Dolby sound", got)
	}
	e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
}

// pretendPictures makes a server without ffmpeg answer as one on a PC whose
// converter repackages, and converts pictures in normal colour. Nothing is
// run: the tests that use it are about what is decided, and a film that gets
// as far as being opened is refused when its picture is to be looked at.
func pretendPictures(t *testing.T, e *env) {
	t.Helper()
	m, err := hls.New("ffmpeg-is-not-run-here", filepath.Join(e.s.dataDir, "cache", "chunks"))
	if err != nil {
		t.Fatal(err)
	}
	e.s.hls, e.s.ffmpeg = m, "ffmpeg-is-not-run-here"
	cv := e.s.helpers.convert
	cv.mu.Lock()
	cv.known, cv.can = true, hls.Abilities{X264: true, Basics: true}
	cv.mu.Unlock()
}

// stillAsked makes a server that converts pictures behave as in the first
// moments after the program has started: ffmpeg has been asked what it can
// do, long enough ago that no list waits for it any more, and has not said.
// It says so when the function that comes back is called.
func stillAsked(t *testing.T, e *env) (answer func()) {
	t.Helper()
	cv := e.s.helpers.convert
	asking := make(chan struct{})
	cv.mu.Lock()
	defer cv.mu.Unlock()
	if !cv.known {
		t.Fatal("ffmpeg has not answered in the first place")
	}
	can := cv.can
	cv.known, cv.can, cv.asking, cv.askedAt = false, hls.Abilities{}, asking, time.Now().Add(-time.Hour)
	return func() {
		cv.mu.Lock()
		cv.known, cv.can, cv.asking = true, can, nil
		cv.mu.Unlock()
		close(asking)
	}
}

// oneCopy is a library with one film in one file, recorded as inspected
// with the given picture and stereo AAC sound. about is the rest of what the
// inspector noted about the picture, as column=value pairs.
func oneCopy(t *testing.T, container, pictureRow, about string) versionsEnv {
	t.Helper()
	v := twoVersions(t)
	if _, err := v.s.db.Exec(`DELETE FROM files WHERE id=?`, v.file["1080p"]); err != nil {
		t.Fatal(err)
	}
	v.inspected(t, "2160p", container, pictureRow, sound("aac", "eng", "", true, false))
	if about != "" {
		if _, err := v.s.db.Exec(`UPDATE streams SET `+about+` WHERE file_id=? AND kind='video'`, v.file["2160p"]); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

// A device's answer that it does not play 4K smoothly is advice: where this
// PC can make a smaller picture, it does. It is not a refusal. The fault:
// where this PC could not convert the film (it has no converter, or one that
// cannot turn HDR into normal colour), a film that played on the device in
// the version before was refused.
func TestNotPlaying4KSmoothlyIsAdvice(t *testing.T) {
	notSmooth := map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true}, "video": map[string]bool{"h264": true, "hevc": true, "hevc10": true},
		"audio": map[string]bool{"aac": true}, "hls": true, "tall": map[string]bool{"h264": false, "hevc": false, "hevc10": false}, "pageFullscreen": true}
	const (
		hdr       = `color_transfer='smpte2084', codec_tag='hvc1'`
		notSaying = "does not say it plays smoothly"
	)
	for _, tc := range []struct {
		name           string
		converter      bool
		length         int64
		picture, about string
		playable, how  string
		why            string // must be among the reasons
		not            string // must not be
	}{
		{"a 4K HDR film, which this PC cannot convert", true, 3601000, picture("hevc", 10, 3840, 2160), hdr, "yes", "direct", "", notSaying},
		{"a 4K film on a PC with no converter", false, 3601000, picture("h264", 8, 3840, 2160), "", "yes", "direct", "", notSaying},
		{"a 4K HDR film on a PC with no converter", false, 3601000, picture("hevc", 10, 3840, 2160), hdr, "yes", "direct", "", notSaying},
		{"a 4K film where this PC can convert it", true, 3601000, picture("h264", 8, 3840, 2160), "", "yes", "convert", notSaying, ""},
		// A film that does not say how long it is cannot be converted
		// either, so there too the advice is dropped.
		{"a 4K film that does not say how long it is", true, 0, picture("h264", 8, 3840, 2160), "", "yes", "direct", "", notSaying},
		// What the device cannot show at all stays refused, for the reason
		// that stands in the way.
		{"a 4K HDR film in a format the device lacks", true, 3601000, picture("vp9", 10, 3840, 2160), `color_transfer='smpte2084'`, "no", "none", "cannot turn HDR into normal colour", notSaying},
	} {
		v := oneCopy(t, "mp4", tc.picture, tc.about)
		v.s.db.Exec(`UPDATE files SET duration_ms=?`, tc.length)
		if tc.converter {
			pretendPictures(t, v.env)
		}
		v.do("POST", "/api/capabilities", remote, v.c, notSmooth)
		it := listed(t, v.env, v.c, v.film)
		if it.Playable != tc.playable || it.Method != tc.how {
			t.Errorf("%s: the list says %s/%s %q, want %s/%s", tc.name, it.Playable, it.Method, it.Reasons, tc.playable, tc.how)
		}
		if why := strings.Join(it.Reasons, " "); !strings.Contains(why, tc.why) || tc.not != "" && strings.Contains(why, tc.not) {
			t.Errorf("%s: the list gives the reasons %q", tc.name, it.Reasons)
		}
		if tc.how == "convert" {
			continue // there is nothing to convert with here: the list is all this case can ask
		}
		var p convertedAnswer
		w := v.do("POST", "/api/items/"+v.film+"/play", remote, v.c, nil)
		decode(t, w, &p)
		if p.Plan.Playable != tc.playable || p.Plan.Method != tc.how || tc.how == "direct" && !strings.HasPrefix(p.URL, "/stream/") {
			t.Errorf("%s: Play says %s", tc.name, w.Body)
		}
	}
}

// An HDR film that a device cannot show as it is has to be turned into normal
// colour, and not every build of ffmpeg can do that. Converted without it, the
// film would come out grey and dim. So where this PC's cannot, the lists and
// Play both say so, and name the PC; where it can, the lists offer the film.
func TestAnHDRFilmIsRefusedWhereTheConverterCannotMakeItNormal(t *testing.T) {
	asked := map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true}, "video": map[string]bool{"h264": true, "hevc": true, "hevc10": true, "dovi5": false},
		"audio": map[string]bool{"aac": true}, "hls": true, "tall": map[string]bool{"h264": true, "hevc": true, "hevc10": true}, "pageFullscreen": true}
	basic := hls.Abilities{X264: true, Basics: true}
	zscale, tonemapx := basic, basic
	zscale.Zscale, zscale.Tonemap, tonemapx.Tonemapx = true, true, true
	for _, tc := range []struct {
		name, about string
		caps        map[string]any
		why         string
		needs       string // which of the converters above can do it
	}{
		{"HDR (PQ) on a device without 10-bit HEVC", `color_transfer='smpte2084'`, chromeLike, "This PC's converter cannot turn HDR into normal colour", "either"},
		{"HDR (HLG) on a device without 10-bit HEVC", `color_transfer='arib-std-b67'`, chromeLike, "This PC's converter cannot turn HDR into normal colour", "either"},
		{"Dolby Vision profile 5 on a device that does not show it", `side_data='dovi:5', codec_tag='hvc1'`, asked, "This PC's converter cannot turn Dolby Vision of this kind into normal colour", "tonemapx"},
	} {
		v := oneCopy(t, "mp4", picture("hevc", 10, 1920, 1080), tc.about)
		pretendPictures(t, v.env)
		v.do("POST", "/api/capabilities", remote, v.c, tc.caps)
		for with, can := range map[string]hls.Abilities{"none of it": basic, "zscale": zscale, "tonemapx": tonemapx} {
			cv := v.s.helpers.convert
			cv.mu.Lock()
			cv.can = can
			cv.mu.Unlock()
			it := listed(t, v.env, v.c, v.film)
			if with == "tonemapx" || with == "zscale" && tc.needs == "either" {
				if it.Playable != "yes" || it.Method != "convert" || it.PCCannot {
					t.Errorf("%s, with %s: the list says %s/%s (the PC cannot: %v) %q", tc.name, with, it.Playable, it.Method, it.PCCannot, it.Reasons)
				}
				continue // there is nothing to convert with here
			}
			if it.Playable != "no" || it.Method != "none" || !it.PCCannot || !strings.Contains(strings.Join(it.Reasons, " "), tc.why) {
				t.Errorf("%s, with %s: the list says %s/%s (the PC cannot: %v) %q", tc.name, with, it.Playable, it.Method, it.PCCannot, it.Reasons)
			}
			var p convertedAnswer
			w := v.do("POST", "/api/items/"+v.film+"/play", remote, v.c, nil)
			decode(t, w, &p)
			if p.Plan.Playable != "no" || p.Plan.Method != "none" || !p.Plan.PCCannot || p.HLS != "" || !strings.Contains(strings.Join(p.Plan.Reasons, " "), tc.why) {
				t.Errorf("%s, with %s: Play says %s", tc.name, with, w.Body)
			}
			if n := v.s.hls.Sessions(); n != 0 {
				t.Errorf("%s, with %s: %d conversions were opened", tc.name, with, n)
			}
		}
	}
}

// An HDR film on a device that cannot show it arrives in normal colour, and
// says so of itself, and the answer to Play says what is lost by it. That goes
// by the film itself: some films say that they are HDR only where the library
// does not look, which is played here by having the library forget it.
func TestAnHDRFilmArrivesInNormalColour(t *testing.T) {
	e := newConvertEnv(t)
	can, _ := e.s.abilities()
	if !can.ToneMaps() {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatal("this ffmpeg cannot turn HDR into normal colour, and LM_REQUIRE_FFMPEG says it must")
		}
		t.Skip("this ffmpeg cannot turn HDR into normal colour")
	}
	made(t, "make an HDR film", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=7", "-f", "lavfi", "-i", "sine=frequency=440:duration=7",
		"-vf", "format=yuv420p10le,setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv",
		"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "log-level=error:keyint=48:hdr10=1:repeat-headers=1:max-cll=1000,400",
		"-c:a", "aac", filepath.Join(e.media, "Bright Film (2019).mkv"))
	c := e.setup()
	settled(t, e)
	film := e.firstItem(c, "Bright Film")
	e.do("POST", "/api/capabilities", remote, c, chromeLike)
	if it := listed(t, e, c, film); it.Playable != "yes" || it.Method != "convert" || it.PCCannot {
		t.Errorf("the list says %s/%s (the PC cannot: %v) %q", it.Playable, it.Method, it.PCCannot, it.Reasons)
	}
	for _, known := range []string{"smpte2084", ""} {
		if _, err := e.s.db.Exec(`UPDATE streams SET color_transfer=?, side_data='' WHERE kind='video' AND codec='hevc'`, known); err != nil {
			t.Fatal(err)
		}
		var p convertedAnswer
		w := e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
		decode(t, w, &p)
		if p.Plan.Playable != "yes" || p.Plan.Method != "convert" || !p.Plan.Video.HDRToSDR || !strings.Contains(strings.Join(p.Plan.Lost, " "), "HDR shown as normal colour.") {
			t.Fatalf("the library having noted %q, Play says %s", known, w.Body)
		}
		got := described(t, streamOf(t, e, p.URL, "seg-0.m4s"), "codec_name,pix_fmt,color_range,color_space,color_transfer,color_primaries")
		if len(got) != 2 || got[0] != "h264,yuv420p,tv,bt709,bt709,bt709" {
			t.Errorf("the stream holds %q, want an ordinary picture in normal colour", got)
		}
		e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
	}
}

// Whose doing it is when a film cannot be played is told in the lists too,
// so that the page can say which it is. A film that does not say how long it
// is cannot be sent in chunks, so its picture cannot be converted either;
// that is neither the PC's doing nor the device's.
func TestTheListSaysWhetherItIsThePCThatCannot(t *testing.T) {
	withoutChunks := map[string]any{"containers": map[string]bool{"mp4": true}, "video": map[string]bool{"h264": true}, "audio": map[string]bool{"aac": true}, "hls": false}
	for _, tc := range []struct {
		name      string
		converter bool
		length    int64
		caps      map[string]any
		pc        bool
		why       string
	}{
		{"a PC with no converter", false, 3601000, chromeLike, true, "This PC has no converter"},
		{"a device that takes no converted video", true, 3601000, withoutChunks, false, "This browser cannot play converted video."},
		{"a film that does not say how long it is", true, 0, chromeLike, false, "does not say how long it is, so it cannot be converted"},
	} {
		v := oneCopy(t, "matroska", picture("mpeg4", 8, 720, 400), "")
		v.s.db.Exec(`UPDATE files SET duration_ms=?`, tc.length)
		if tc.converter {
			pretendPictures(t, v.env)
		}
		v.do("POST", "/api/capabilities", remote, v.c, tc.caps)
		it := listed(t, v.env, v.c, v.film)
		var p convertedAnswer
		decode(t, v.do("POST", "/api/items/"+v.film+"/play", remote, v.c, nil), &p)
		if it.Playable != "no" || it.PCCannot != tc.pc || !strings.Contains(strings.Join(it.Reasons, " "), tc.why) {
			t.Errorf("%s: the list says %s (the PC cannot: %v) %q", tc.name, it.Playable, it.PCCannot, it.Reasons)
		}
		if p.Plan.Playable != "no" || p.Plan.PCCannot != tc.pc || p.HLS != "" || !strings.Contains(strings.Join(p.Plan.Reasons, " "), tc.why) {
			t.Errorf("%s: Play says %+v", tc.name, p)
		}
		want := "yes"
		if !tc.converter {
			want = "no"
		}
		if got := convertsPictures(t, v.env, v.c); got != want {
			t.Errorf("%s: the settings page is told %q about whether this PC converts pictures, want %q", tc.name, got, want)
		}
	}
}
