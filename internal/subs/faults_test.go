package subs

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/subs/substest"
)

// These tests are about films that are not in order: cut short, on a drive
// that stops answering, with a track that is damaged, or with text in an
// encoding nobody uses any more. Films like these are made here by hand,
// since ffmpeg will not write one on purpose.

// made has ffmpeg make something, and fails the test if it cannot.
func made(t *testing.T, tl Tools, args ...string) {
	t.Helper()
	out, err := exec.Command(tl.FFmpeg, append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
}

// srtOf writes captions in the commonest text format, one a second from
// the first second on, each shown for eight tenths of a second.
func srtOf(captions ...string) []byte {
	var b bytes.Buffer
	for i, text := range captions {
		fmt.Fprintf(&b, "%d\n00:%02d:%02d,000 --> 00:%02d:%02d,800\n%s\n\n", i+1, (i+1)/60, (i+1)%60, (i+1)/60, (i+1)%60, text)
	}
	return b.Bytes()
}

// mixedFilm makes a film of 12 seconds with a styled track, a text track
// put in exactly as given (ffmpeg does not look at what encoding it is
// in), and a disc's picture track.
func mixedFilm(t *testing.T, tl Tools, text []byte) string {
	t.Helper()
	dir := t.TempDir()
	film := filepath.Join(dir, "mixed.mkv")
	made(t, tl, "-copyts", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10:duration=12", "-f", "lavfi", "-i", "sine=duration=12",
		"-i", written(t, "a.ass", []byte(script)), "-f", "srt", "-i", written(t, "b.srt", text), "-i", written(t, "c.sup", pgs(t, 1920, 1080, twoCaptions)),
		"-map", "0:v", "-map", "1:a", "-map", "2:s", "-map", "3:s", "-map", "4:s",
		"-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-c:s:0", "ass", "-c:s:1", "copy", "-c:s:2", "copy", film)
	return film
}

// firstPart writes the beginning of a file into a new one: what a copy
// that was broken off leaves behind.
func firstPart(t *testing.T, path string, share float64) string {
	t.Helper()
	b := mustRead(t, path)
	return written(t, "cut"+filepath.Ext(path), b[:int(float64(len(b))*share)])
}

// captionsOf counts the captions in the files of a folder's tracks, all of
// them together, by the times they are shown at.
func captionsOf(t *testing.T, dir string, res Result) (count int) {
	t.Helper()
	for _, track := range res.Tracks {
		b := mustRead(t, filepath.Join(dir, track.File))
		switch filepath.Ext(track.File) {
		case ".vtt":
			count += bytes.Count(b, []byte(" --> "))
		case ".ass":
			count += bytes.Count(b, []byte("\nDialogue: "))
		case ".sup":
			// Each set of pieces that puts a picture up or takes it down.
			for _, piece := range supPieces(t, b) {
				if piece[6] == 0x16 {
					count++
				}
			}
		case ".mks":
			if _, err := readCopy(bytes.NewReader(b), int64(len(b)), func(*mksAbout, caption) error { count++; return nil }); err != nil {
				t.Errorf("%s: %v", track.File, err)
			}
		}
	}
	return count
}

// lacksItsEnd takes a film out that ends before it should and checks that
// what there is of it is a result, which says that it is not all: fewer
// captions than the whole film has, and some. whole is that film, or "" if
// its captions are not to be compared.
func lacksItsEnd(t *testing.T, tl Tools, film, whole string) Result {
	t.Helper()
	dir, res, percents := extracted(t, tl, film)
	if !res.EndMissing {
		t.Errorf("it is not said that the end is missing: %+v", res)
	}
	if why := rising(percents); why != "" {
		t.Error(why)
	}
	onlyTheDamagedTrackIsLost(t, dir, res, -1) // and Load gives the same
	if whole != "" {
		all, every, _ := extracted(t, tl, whole)
		if every.EndMissing || every.FileDamaged || every.MissingMs != 0 {
			t.Errorf("the whole film is said to lack something: %+v", every)
		}
		if got, of := captionsOf(t, dir, res), captionsOf(t, all, every); got == 0 || got >= of {
			t.Errorf("%d captions came out, of the %d in the whole film", got, of)
		}
	}
	return res
}

// A film whose file stops half-way, as after a download or a copy that was
// broken off. It plays as far as it goes, so the subtitles it has as far as
// that are taken out and kept. ffmpeg reads what there is and ends as if all
// were well. That it was not all is said by the result.
//
// An MKV and an MP4 say at their beginning how large they are, so that it is
// known of half of one before it is read. (Of this half MP4, neither
// converter says anything at all.) A recording that does not say its size
// is found out by what ffmpeg says about its end.
func TestAFilmCutShortGivesWhatThereIsOfIt(t *testing.T) {
	tl := tools(t)
	// (The one that was being recorded has its last captions half-way.)
	for name, share := range map[string]float64{"late": 0.5, "streamed": 0.5, "pieces": 0.5, "live": 0.3} {
		t.Run(name, func(t *testing.T) {
			whole := madeFilm(t, tl, name)
			if why := stopsEarly(whole); why != "" {
				t.Fatalf("the whole film is taken for one that is cut short: %s", why)
			}
			half := firstPart(t, whole, share)
			if early := stopsEarly(half) != ""; early != (name != "live") {
				t.Errorf("half the film is known to be cut short before it is read: %v", early)
			}
			lacksItsEnd(t, tl, half, whole)
		})
	}
}

// A film that lacks next to nothing, a byte or a thousand of them, plays to
// its end like any other. It once had no subtitles at all, for good.
func TestAFilmThatLacksItsLastBytesHasItsSubtitles(t *testing.T) {
	tl := tools(t)
	for _, name := range []string{"five", "streamed", "pieces", "live"} {
		b := mustRead(t, madeFilm(t, tl, name))
		_, whole, _ := extracted(t, tl, madeFilm(t, tl, name))
		for _, lacks := range []int{1, 100, 1000} {
			res := lacksItsEnd(t, tl, written(t, fmt.Sprintf("lacks%d%s", lacks, filepath.Ext(films[name])), b[:len(b)-lacks]), "")
			// None of these films has a caption in its last moments.
			for n, track := range res.Tracks {
				if track.Lost != 0 || track.FirstMs != whole.Tracks[n].FirstMs || track.Kind != Picture && track.Size != whole.Tracks[n].Size {
					t.Errorf("%s without its last %d bytes: %+v\nwhole: %+v", name, lacks, track, whole.Tracks[n])
				}
			}
		}
	}
}

// A program that copies or downloads a film may make its file as large as it
// is going to be before it has what goes into it. Such a file says of itself
// that all is there, and its second half is zeros. ffmpeg says something
// about that of an MKV, and not a word of the others. If the program is
// still at work, no harm is done by reading the film: when the rest is there
// its file was changed at another time, and it is another film to whoever
// asks. If it never got the rest, this is all there will ever be.
func TestAFilmThatIsStillArrivingGivesWhatThereIsOfIt(t *testing.T) {
	tl := tools(t)
	for name, share := range map[string]float64{"late": 0.5, "live": 0.3, "streamed": 0.5, "pieces": 0.5, "recording": 0.5} {
		t.Run(name, func(t *testing.T) {
			whole := madeFilm(t, tl, name)
			b := mustRead(t, whole)
			clear(b[int(float64(len(b))*share):])
			lacksItsEnd(t, tl, written(t, "arriving"+filepath.Ext(whole), b), whole)
		})
	}
	// With an empty place in its middle only, such a film cannot be read
	// past that place if it is in pieces. So its end is as good as missing.
	// (The others are read past it, without what was in it.)
	t.Run("a hole", func(t *testing.T) {
		b := mustRead(t, madeFilm(t, tl, "pieces"))
		clear(b[len(b)*4/10 : len(b)/2])
		lacksItsEnd(t, tl, written(t, "hole.mp4", b), madeFilm(t, tl, "pieces"))
	})
}

// A film of which only the heading has arrived, or whose last part cannot be
// read although it is said to be there, is not a result. Nor is one that
// cannot be opened as long as its end is missing. All of them are worth
// another try later, and the error says that.
func TestAFilmOfWhichNothingCanBeReadIsNotAResult(t *testing.T) {
	tl := tools(t)
	// The list of what this one holds is at its end.
	half := firstPart(t, madeFilm(t, tl, "phone"), 0.5)
	dir := filepath.Join(t.TempDir(), "subs")
	if _, err := Extract(context.Background(), tl, half, dir, nil); !errors.Is(err, ErrNotReadThrough) || !strings.Contains(err.Error(), "moov") || strings.Contains(err.Error(), filepath.Dir(half)) {
		t.Errorf("half a film that has its list at the end: %v", err)
	}
	nothingKept(t, dir)
	// The same when it is ffmpeg that can make nothing of it. If it can make
	// nothing of a film that is all there, that is another matter, and so is a
	// disk that is full.
	arriving := written(t, "arriving.mkv", append(bytes.Repeat([]byte("the first half "), 100000), make([]byte, 1500000)...))
	for _, c := range []struct {
		how, film string
		later     bool
	}{{"fail", arriving, true}, {"fail", "whole.mkv", false}, {"statuses:228", arriving, false}} {
		dir := filepath.Join(t.TempDir(), "subs")
		if _, err := Extract(context.Background(), standInTools(t, c.how), c.film, dir, nil); err == nil || errors.Is(err, ErrNotReadThrough) != c.later {
			t.Errorf("%s, with %s: %v", filepath.Base(c.film), c.how, err)
		}
		nothingKept(t, dir)
	}
	t.Setenv(standInVar, "")
	for name, begins := range map[string]string{"streamed": "mdat", "late": "\x1F\x43\xB6\x75"} {
		b := mustRead(t, madeFilm(t, tl, name))
		at := bytes.Index(b, []byte(begins))
		if at < 0 {
			t.Fatalf("%s: it is not seen where the film begins", name)
		}
		dir := filepath.Join(t.TempDir(), "subs")
		res, err := Extract(context.Background(), tl, written(t, "heading"+filepath.Ext(films[name]), b[:at+4]), dir, nil)
		if !errors.Is(err, ErrNotReadThrough) {
			t.Errorf("%s: a film of which there is only the heading: %v, %+v", name, err, res)
		}
		nothingKept(t, dir)
	}
	// The stand-in will read any film and says that all went well. But this
	// one is a million bytes shorter than its drive says.
	if got := unfinished(bytes.NewReader(make([]byte, 1000)), 1<<20); got != noEnd {
		t.Errorf("a film whose end cannot be read: %q", got)
	}
}

// A film with a hole in its middle, as a download leaves that fetches a film
// in pieces and never gets the last of them. ffmpeg reads on behind the hole
// and ends well, and what it found is a result: there is no more to be had
// from that film, and it can be watched. But the captions that were in the
// hole are missing, and the result says so, and how much of the film is.
func TestAHoleInAFilmIsRecorded(t *testing.T) {
	tl := tools(t)
	for _, name := range []string{"late", "recording"} {
		whole := madeFilm(t, tl, name)
		_, res, _ := extracted(t, tl, whole)
		if res.MissingMs != 0 || res.FileDamaged || res.EndMissing {
			t.Errorf("%s: a film in good order is said to lack something: %+v", name, res)
		}
		sizes := map[string]int64{}
		for _, track := range res.Tracks {
			sizes[track.File] = track.Size
		}
		b := mustRead(t, whole)
		clear(b[len(b)*45/100 : len(b)*60/100])
		dir, res, _ := extracted(t, tl, written(t, "hole"+filepath.Ext(whole), b))
		// The film is as large at one place as at another, more or less.
		if res.MissingMs < 5000 || res.MissingMs > 15000 {
			t.Errorf("%s: %d ms are said to be missing, of 64 s of which 15 in a hundred are", name, res.MissingMs)
		}
		if !res.FileDamaged || res.EndMissing {
			t.Errorf("%s: it has a hole in it and goes on to its end: %+v", name, res)
		}
		if kept, err := Load(dir); err != nil || kept.MissingMs != res.MissingMs || !kept.FileDamaged {
			t.Errorf("%s: read back: %v, %+v", name, err, kept)
		}
		for _, track := range res.Tracks {
			if !track.Done || track.Size == 0 || track.Size >= sizes[track.File] || track.FirstMs < res.StartMs+19000 {
				t.Errorf("%s: %+v; whole it has %d bytes", name, track, sizes[track.File])
			}
		}
	}
	// The same by the clock alone: sound does not pause, a picture may.
	film := inventory{durationMs: 100000}
	for name, c := range map[string]struct {
		kind  clockKind
		times string
		want  int64
	}{
		"sound":                         {clockSound, "0 100 1900 2000 12000 12100", 10000},
		"sound, twice":                  {clockSound, "0 3000 3100 9100", 9000},
		"sound that goes back":          {clockSound, "0 1000 500 1500 200 3400", 0},
		"sound that begins late":        {clockSound, "20000 20100", 0},
		"a picture that stands still":   {clockPicture, "0 14000 14040", 0},
		"a picture with a hole in it":   {clockPicture, "0 40 20040 20080", 20000},
		"nothing but a heading, or not": {clockSound, "#", 0},
		"another evening's recording":   {clockSound, "0 100 36000100 36000200", 0},
		"the same, after a hole":        {clockSound, "0 100 5100 5200 36000200 36000300", 5000},
		"an hour, and no more than one": {clockPicture, "0 3600000 7200001", 3600000},
	} {
		j := job{clock: clock{kind: c.kind}, through: true}
		if _, got, _ := follow(strings.NewReader("# timecode format v2\n"+strings.ReplaceAll(c.times, " ", "\n")), film, j, -1, func(int) {}); got != c.want {
			t.Errorf("%s: %d ms missing, want %d", name, got, c.want)
		}
	}
}

// None of the films these tests are made with is taken for one that is not
// all there.
func TestWholeFilmsAreTakenForWhole(t *testing.T) {
	tl := tools(t)
	for _, name := range []string{"styled", "five", "late", "recording", "phone", "streamed", "pieces", "live", "silent", "bare", "fonts", "hollow", "tail"} {
		if why := stopsEarly(madeFilm(t, tl, name)); why != "" {
			t.Errorf("%s: %s", name, why)
		}
	}
}

// A film can be there, and in order, and still be growing: a recording that
// is going on, or a copy that is being made by a program that writes from
// front to back. What was read of it is not a result, whichever way it
// changes while it is read.
func TestAFilmThatChangesWhileItIsReadIsNotAResult(t *testing.T) {
	for name, change := range map[string]func(path string) error{
		"it grows": func(path string) error {
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = f.WriteString("more")
			return err
		},
		"it is written to": func(path string) error {
			at := time.Now().Add(time.Hour)
			return os.Chtimes(path, at, at)
		},
		"it is taken away": os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			film := written(t, "any.mkv", []byte("the stand-in does not look into it"))
			dir := filepath.Join(t.TempDir(), "subs")
			changed := false
			_, err := Extract(context.Background(), standInTools(t, "ok"), film, dir, func(int) {
				if !changed {
					changed = true
					if err := change(film); err != nil {
						t.Error(err)
					}
				}
			})
			if !changed || !errors.Is(err, ErrNotReadThrough) || !strings.Contains(err.Error(), "changed") {
				t.Errorf("error: %v", err)
			}
			nothingKept(t, dir)
		})
	}
	// Left alone, it is one.
	film := written(t, "any.mkv", []byte("the stand-in does not look into it"))
	extracted(t, standInTools(t, "ok"), film)
}

// The same when the drive a film is on stops answering part-way (a network
// drive that drops out): ffmpeg says that reading failed and ends well.
// That cannot be brought about with the real ffmpeg on every system, so
// the stand-in says what each converter was heard to say when reads of a
// film were made to fail half-way through it.
//
// ffmpeg's words for it may change. So anything it complains of counts
// when the reading also stopped well short of the length of the track that
// it is followed by. A track that merely is shorter than it says, with no
// complaint, is in order. And where the film does not say how long that
// track is, its own length is not gone by: a single stray caption can make
// that hours too long, and then any remark of ffmpeg's would cost the film
// all its subtitles, for good.
func TestAReadingThatFailedPartWayIsNotAResult(t *testing.T) {
	unsaid := strings.Replace(standInFilm, `"codec_name": "ac3", "duration": "100.000000"`, `"codec_name": "ac3"`, 1)
	if unsaid == standInFilm {
		t.Fatal("the stand-in's film does not say how long its sound is")
	}
	for name, c := range map[string]struct {
		how  string
		kept bool
	}{
		"an MKV on the converter that ships":         {"short:[in#0/matroska,webm @ 0x5652e1412f40] Read error\n[in#0/matroska,webm @ 0x5652e1412c40] Error during demuxing: Input/output error", false},
		"an MKV on the older converter":              {"short:[matroska,webm @ 0x55a5d8339080] Read error\n[in#0/matroska,webm @ 0x55a5d8338f80] Error during demuxing: Input/output error\n[in#0/matroska,webm @ 0x55a5d8338f80] Error retrieving a packet from demuxer: Input/output error", false},
		"an MP4":                                     {"short:[in#0/mov,mp4,m4a,3gp,3g2,mj2 @ 0x55e4989e7f40] stream 1, offset 0xc8662: partial file\n[in#0/mov,mp4,m4a,3gp,3g2,mj2 @ 0x55e4989e7c40] Error during demuxing: Input/output error", false},
		"a TV recording":                             {"short:[in#0/mpegts @ 0x559d63182b40] Error during demuxing: Input/output error", false},
		"a drive that drops out in the last seconds": {"whole:[in#0/matroska,webm @ 0x5652e1412c40] Error during demuxing: Connection timed out", false},
		"words never heard before, stopped early":    {"short:[in#0 @ 0x1] Something it has never said before", false},
		"words never heard before, read to the end":  {"whole:[in#0 @ 0x1] Something it has never said before", true},
		"no complaint, shorter than it says":         {"short:", true},
		"a track whose length is not said":           {"short:[in#0 @ 0x1] Something it has never said before", true},
	} {
		t.Run(name, func(t *testing.T) {
			if strings.Contains(name, "not said") {
				t.Setenv(standInFilmVar, unsaid)
			}
			dir := filepath.Join(t.TempDir(), "subs")
			var percents []int
			res, err := Extract(context.Background(), standInTools(t, c.how), filepath.Join(t.TempDir(), "Household Videos", "any.mkv"), dir, func(p int) { percents = append(percents, p) })
			if c.kept {
				if err != nil || len(res.Tracks) != 3 || !res.Tracks[0].Done || percents[len(percents)-1] != 100 {
					t.Errorf("a film that is in order: %v, %+v, reports %v", err, res, percents)
				}
				if _, err := Load(dir); err != nil {
					t.Errorf("Load: %v", err)
				}
				return
			}
			if !errors.Is(err, ErrNotReadThrough) || strings.Contains(err.Error(), "Household") {
				t.Errorf("error: %v", err)
			}
			if len(percents) == 0 || percents[len(percents)-1] == 100 {
				t.Errorf("reports: %v", percents)
			}
			nothingKept(t, dir)
		})
	}
}

// How a file is known to be cut short without reading it through: the two
// kinds of file most films are kept in say how much they hold.
func TestAFileThatSaysItHoldsMore(t *testing.T) {
	box := func(name string, size int) []byte {
		b := make([]byte, size)
		b[0], b[1], b[2], b[3] = byte(size>>24), byte(size>>16), byte(size>>8), byte(size)
		copy(b[4:], name)
		return b
	}
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	// A box of 40 bytes that gives its size the long way, and one that
	// runs to wherever the file ends.
	long := append([]byte{0, 0, 0, 1, 'm', 'd', 'a', 't', 0, 0, 0, 0, 0, 0, 0, 40}, make([]byte, 24)...)
	toEnd := append([]byte{0, 0, 0, 0, 'm', 'd', 'a', 't'}, make([]byte, 50)...)
	mp4 := join(box("ftyp", 24), box("moov", 100), box("mdat", 300))
	// An MKV: a heading of 4 bytes, then the element that holds the film,
	// here said to be 100 bytes, and after it the same without a size.
	mkv := append([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x84, 'x', 'x', 'x', 'x', 0x18, 0x53, 0x80, 0x67, 0x40, 100}, make([]byte, 100)...)
	unsized := append([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x84, 'x', 'x', 'x', 'x', 0x18, 0x53, 0x80, 0x67, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, make([]byte, 100)...)
	for name, c := range map[string]struct {
		file []byte
		cut  bool
	}{
		"an MP4":                                {mp4, false},
		"an MP4 without its last byte":          {mp4[:len(mp4)-1], true},
		"an MP4 cut inside its second box":      {mp4[:60], true},
		"an MP4 cut between two boxes":          {mp4[:124], false}, // nothing in what is left says more was to come
		"an MP4 cut inside a box's first 8":     {mp4[:128], false},
		"an MP4 with stray bytes after it":      {join(mp4, []byte{0, 0, 0}), false},
		"a long box":                            {join(box("ftyp", 24), long), false},
		"a long box cut":                        {join(box("ftyp", 24), long[:30]), true},
		"a long box cut inside its size":        {join(box("ftyp", 24), long[:12]), false},
		"a long box with a size of nothing":     {join(box("ftyp", 24), []byte{0, 0, 0, 1, 'm', 'd', 'a', 't', 0xFF, 0, 0, 0, 0, 0, 0, 40}), false},
		"a last box that runs to the end":       {join(box("ftyp", 24), toEnd), false},
		"the same, cut":                         {join(box("ftyp", 24), toEnd[:20]), false},
		"a box too small to be one":             {join(box("ftyp", 24), []byte{0, 0, 0, 4, 'm', 'd', 'a', 't'}), false},
		"something else after the first box":    {join(box("ftyp", 24), []byte{0, 9, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}), false},
		"an MKV":                                {mkv, false},
		"an MKV without its last byte":          {mkv[:len(mkv)-1], true},
		"an MKV cut in half":                    {mkv[:60], true},
		"an MKV with more after it":             {join(mkv, []byte("more")), false},
		"an MKV that does not say its size":     {unsized[:60], false},
		"an MKV cut inside its heading":         {mkv[:11], false},
		"a TV recording":                        {append([]byte{0x47, 0x40, 0x00, 0x10}, make([]byte, 184)...), false},
		"words":                                 {[]byte("WEBVTT\n\n00:01.000 --> 00:02.000\nNot a film\n"), false},
		"four bytes":                            {[]byte("ftyp"), false},
		"nothing":                               {nil, false},
		"a name that begins like a box's":       {[]byte("\x7F\xFF\xFF\xFFmoov and so on"), true},
		"a first box of a kind not known":       {box("abcd", 2000)[:100], false},
		"five thousand boxes of nothing at all": {bytes.Repeat(box("free", 8), 5000), false},
	} {
		if got := unfinished(bytes.NewReader(c.file), int64(len(c.file))) != ""; got != c.cut {
			t.Errorf("%s: taken for cut short: %v, want %v", name, got, c.cut)
		}
	}
	if why := stopsEarly(filepath.Join(t.TempDir(), "not there.mkv")); why != "" {
		t.Errorf("a file that is not there is taken for one that is cut short: %s", why)
	}
}

// Files that are as long as they say, and are not all there. (They are a
// hundred thousand bytes and more here: a short stretch of zeros at the end
// of a small file is not held against it.)
func TestAFileThatIsNotFilled(t *testing.T) {
	film := bytes.Repeat([]byte("film"), 25<<10)
	zeros := make([]byte, 100<<10)
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	box := func(name string, content ...[]byte) []byte {
		body := join(content...)
		return join(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), []byte(name), body)
	}
	toEnd := func(name string, content ...[]byte) []byte {
		return join(make([]byte, 4), []byte(name), join(content...))
	}
	mkv := func(content ...[]byte) []byte {
		return join(element(idEBML, element(0x4282, []byte("matroska"))), element(idSegment, content...))
	}
	unsized := func(content ...[]byte) []byte {
		return join(element(idEBML, element(0x4282, []byte("matroska"))), []byte{0x18, 0x53, 0x80, 0x67, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, join(content...))
	}
	piece := func() []byte { return join(box("moof", film[:1000]), box("mdat", film[:20000])) }
	pieces := join(box("ftyp", film[:16]), box("moov", film[:500]), piece(), piece(), piece(), piece(), piece())
	hole := func(b []byte, from, to int) []byte {
		b = bytes.Clone(b)
		clear(b[from:to])
		return b
	}
	for name, c := range map[string]struct {
		file []byte
		want string
	}{
		"an MP4":                                         {join(box("ftyp", film[:16]), box("moov", film), box("mdat", film)), ""},
		"an MP4 whose second half is empty":              {join(box("ftyp", film[:16]), box("moov", film), box("mdat", zeros)), endsEmpty},
		"an MP4 that ends in an empty place":             {join(box("ftyp", film[:16]), box("mdat", film), box("moov", film), box("free", zeros)), ""},
		"the same place by its other names":              {join(box("ftyp", film[:16]), box("mdat", film), box("skip", zeros), box("wide", zeros)), ""},
		"an MP4 that has an empty place before its film": {join(box("ftyp", film[:16]), box("moov", film), box("free", zeros), box("mdat", zeros)), endsEmpty},
		"an MP4 with nothing after it":                   {join(box("ftyp", film[:16]), box("moov", film), box("mdat", film), zeros), ""},
		"an MP4 whose film runs to the end":              {join(box("ftyp", film[:16]), box("moov", film), toEnd("mdat", film)), ""},
		"the same, empty at the end":                     {join(box("ftyp", film[:16]), box("moov", film), toEnd("mdat", film, zeros)), endsEmpty},
		"an MP4 in pieces":                               {pieces, ""},
		"an MP4 in pieces, the last one empty":           {hole(pieces, len(pieces)-20000, len(pieces)), endsEmpty},
		"an MP4 in pieces with a hole in the middle":     {join(hole(pieces, 40000, 50000), film), breaksOff},
		"an MP4 in pieces with a little after it":        {join(pieces, film[:3000]), ""},
		"an MP4 in pieces that go on as something else":  {join(pieces, film), breaksOff},
		"an MP4 with a tag after it":                     {join(box("ftyp", film[:16]), box("moov", film), box("mdat", film), []byte("TAGHoliday"), zeros[:118]), ""},
		"an MP4 with something else after it":            {join(box("ftyp", film[:16]), box("moov", film), box("mdat", film), film), ""},
		"an MKV":                                         {mkv(element(idCluster, film), element(idCluster, film)), ""},
		"an MKV whose second half is empty":              {mkv(element(idCluster, film), element(idCluster, zeros)), endsEmpty},
		"the same, from the middle of a piece on":        {mkv(element(idCluster, film), element(idCluster, film[:50000], zeros)), endsEmpty},
		"an MKV that ends in an empty place":             {mkv(element(idCluster, film), element(idVoid, zeros)), ""},
		"an MKV with an empty place and an empty end":    {mkv(element(idCluster, film), element(idVoid, zeros), element(idCluster, zeros)), endsEmpty},
		"an MKV with nothing after it":                   {join(mkv(element(idCluster, film)), zeros), ""},
		"an MKV that does not say its size":              {unsized(element(idCluster, film)), ""},
		"such an MKV, empty at the end":                  {unsized(element(idCluster, film), zeros), endsEmpty},
		"a TV recording":                                 {bytes.Repeat(append([]byte{0x47, 0x40, 0x00, 0x10}, film[:184]...), 1000), ""},
		"a TV recording whose second half is empty":      {append(bytes.Repeat(append([]byte{0x47, 0x40, 0x00, 0x10}, film[:184]...), 1000), zeros...), endsEmpty},
		"a small file that is mostly empty":              {append([]byte{0x47, 0x40, 0x00, 0x10}, zeros[:60000]...), ""},
		"nothing but zeros":                              {zeros, endsEmpty},
	} {
		if got := unfinished(bytes.NewReader(c.file), int64(len(c.file))); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		// Any of them is refused if its last part is not there although the
		// file is said to be longer.
		if got := unfinished(bytes.NewReader(c.file), int64(len(c.file))+200<<10); got == "" {
			t.Errorf("%s, said to be longer than it is: taken for whole", name)
		}
	}
}

// A recording of what was broadcast can announce a sound track that is then
// never sent. ffmpeg will not begin when it is told to copy that one, and it
// was told to, to follow the reading by it: the film had no result at all.
// A film with a sound track of its own that is missing is as good as any.
func TestARecordingWithASoundTrackThatIsNeverSent(t *testing.T) {
	tl := tools(t)
	const seconds = "8"
	both := filepath.Join(t.TempDir(), "both.ts")
	made(t, tl, "-copyts", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration="+seconds, "-f", "lavfi", "-i", "sine=duration="+seconds,
		"-fix_sub_duration", "-i", written(t, "two.sup", pgs(t, 720, 576, []substest.Caption{{StartMs: 2000, EndMs: 3500, X: 200, Y: 400, W: 300, H: 60, Colour: color.NRGBA{255, 0, 0, 255}}})),
		"-map", "0:v", "-map", "1:a", "-map", "1:a", "-map", "2:s", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "mp2", "-c:s", "dvbsub",
		"-streamid", "0:256", "-streamid", "1:257", "-streamid", "2:258", "-streamid", "3:259", "-f", "mpegts", both)
	// The file is a row of pieces of 188 bytes, each with the number of the
	// track it belongs to. Those of the tracks named are left out.
	without := func(tracks ...int) string {
		var out []byte
		for b := mustRead(t, both); len(b) >= 188; b = b[188:] {
			if n := int(b[1]&0x1F)<<8 | int(b[2]); !slices.Contains(tracks, n) {
				out = append(out, b[:188]...)
			}
		}
		return written(t, "recording.ts", out)
	}
	for name, film := range map[string]string{"both are there": both, "the first is missing": without(257), "both are missing": without(257, 258)} {
		t.Run(name, func(t *testing.T) {
			dir, res, percents := extracted(t, tl, film)
			if len(res.Tracks) != 1 {
				t.Fatalf("tracks: %+v", res.Tracks)
			}
			onlyTheDamagedTrackIsLost(t, dir, res, -1)
			if why := rising(percents); why != "" || len(percents) < 5 {
				t.Errorf("reports: %v %s", percents, why)
			}
		})
	}
}

// Whatever else may be wrong with the track that a reading is followed by,
// the next one is followed instead, and in the end none. (The stand-in will
// not copy the tracks it is told not to.)
func TestATrackThatCannotBeFollowedDoesNotLoseTheFilm(t *testing.T) {
	const all = "s0.mks p1.mks"
	film := `{"format": {"start_time": "0.000000", "duration": "100.000000"}, "streams": [
		{"codec_type": "video", "codec_name": "h264", "width": 1920}, {"codec_type": "audio", "codec_name": "ac3", "sample_rate": "48000"}, {"codec_type": "audio", "codec_name": "truehd", "sample_rate": "48000"},
		{"codec_type": "subtitle", "codec_name": "ass"}, {"codec_type": "subtitle", "codec_name": "hdmv_pgs_subtitle"}]}`
	for name, c := range map[string]struct {
		how      string
		runs     []string
		followed bool
	}{
		"the first":            {"mute:0:a:0", []string{all, "", all}, true},
		"the first two":        {"mute:0:a:0,0:V:0", []string{all, "", all, "", all}, true},
		"none can be":          {"mute:0:a:0,0:V:0,0:a:1", []string{all, "", all, "", all, "", all}, false},
		"the second is no use": {"mute:0:V:0", []string{all}, true},
	} {
		t.Run(name, func(t *testing.T) {
			tl := standInTools(t, c.how)
			t.Setenv(standInFilmVar, film)
			runs := standInRuns(t)
			dir, res, percents := extracted(t, tl, "any.mkv")
			if got := runs(); !reflect.DeepEqual(got, c.runs) {
				t.Errorf("the film was read for:\n %q\nwant\n %q", got, c.runs)
			}
			onlyTheDamagedTrackIsLost(t, dir, res, -1)
			if why := rising(percents); why != "" || (len(percents) > 1) != c.followed {
				t.Errorf("reports: %v %s", percents, why)
			}
		})
	}
}

// Text tracks are not always in today's encoding: a film put together from
// an old subtitle file carries its text as that file had it. ffmpeg, asked
// to convert such a track, drops every caption it cannot read as today's
// encoding and says the track is done; and when it can read too few of
// them it gives up on the whole film, the other tracks with it. So text
// tracks are not converted by ffmpeg: they are copied out as they are and
// turned into WebVTT here, where a line in the old Western European
// encoding is read as that.
func TestATextTrackInAnOldEncodingKeepsItsLines(t *testing.T) {
	tl := tools(t)
	// Two of five captions are in the old encoding; one of them has two
	// lines. The last is in today's, with letters the old one cannot hold.
	film := mixedFilm(t, tl, srtOf("Bl\xe5b\xe6rsyltet\xf8y er godt", "Plain line", "Enda en bl\xe5 linje\nover to linjer", "Plain line", "Blåbær og ♪ i dag"))
	dir, res, _ := extracted(t, tl, film)
	if len(res.Tracks) != 3 || !res.Tracks[0].Done || !res.Tracks[1].Done || !res.Tracks[2].Done || res.Tracks[1].File != "t1.vtt" || res.Tracks[1].FirstMs != 1000 {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	want := "WEBVTT\n" +
		"\n00:00:01.000 --> 00:00:01.800\nBlåbærsyltetøy er godt\n" +
		"\n00:00:02.000 --> 00:00:02.800\nPlain line\n" +
		"\n00:00:03.000 --> 00:00:03.800\nEnda en blå linje\nover to linjer\n" +
		"\n00:00:04.000 --> 00:00:04.800\nPlain line\n" +
		"\n00:00:05.000 --> 00:00:05.800\nBlåbær og ♪ i dag\n"
	if got := string(mustRead(t, filepath.Join(dir, "t1.vtt"))); got != want {
		t.Errorf("the text track:\n%q\nwant\n%q", got, want)
	}
}

// A text track of which not one caption is in today's encoding (Greek, in
// the encoding Greek PCs used) made ffmpeg give up on the whole film. Now
// the film's other tracks come out, and so does this one: its ten captions
// are there, at their times. (Their letters are wrong: only the Western
// European encoding is known here. That is what the program does with a
// subtitle file in such an encoding too.)
func TestATextTrackNobodyCanReadDoesNotLoseTheFilm(t *testing.T) {
	tl := tools(t)
	var greek []string
	for i := 0; i < 10; i++ {
		greek = append(greek, "\xca\xe1\xeb\xe7\xec\xdd\xf1\xe1 \xea\xfc\xf3\xec\xe5")
	}
	dir, res, _ := extracted(t, tl, mixedFilm(t, tl, srtOf(greek...)))
	if len(res.Tracks) != 3 || !res.Tracks[0].Done || !res.Tracks[1].Done || !res.Tracks[2].Done {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	vtt := string(mustRead(t, filepath.Join(dir, "t1.vtt")))
	if got := strings.Count(vtt, "-->"); got != 10 || !strings.Contains(vtt, "\n00:00:10.000 --> 00:00:10.800\n") {
		t.Errorf("%d of 10 captions came out:\n%s", got, vtt)
	}
	// The other two are what they would be in any film.
	if got := Flatten(mustRead(t, filepath.Join(dir, "s0.ass"))); len(got) != 2 {
		t.Errorf("the styled track: %+v", got)
	}
	if facts, err := ReadPicture(filepath.Join(dir, "p2.sup")); err != nil || facts != (PictureFacts{Width: 1920, Height: 1080, FirstMs: 2000}) {
		t.Errorf("the disc's track: %+v, %v", facts, err)
	}
}

// onlyTheDamagedTrackIsLost fails the test unless a run gave every track
// but the one numbered bad (-1 for none), said of that one that it is
// damaged, and left a folder that Load takes.
func onlyTheDamagedTrackIsLost(t *testing.T, dir string, res Result, bad int) {
	t.Helper()
	for n, tr := range res.Tracks {
		switch {
		case n == bad && (tr.Done || !tr.Damaged || tr.File != "" || tr.Size != 0 || tr.FirstMs != -1):
			t.Errorf("the damaged track: %+v", tr)
		case n != bad && (!tr.Done || tr.Damaged || tr.File == "" || tr.FirstMs < 0):
			t.Errorf("track %d, which is in order: %+v", n, tr)
		}
	}
	if back, err := Load(dir); err != nil || !reflect.DeepEqual(back, res) {
		t.Errorf("read back: %v\n got %+v\nwant %+v", err, back, res)
	}
	for _, name := range onlyOwnNames(t, dir) {
		if strings.HasPrefix(name, "p"+strconv.Itoa(bad)+".") || strings.HasPrefix(name, "t"+strconv.Itoa(bad)+".") {
			t.Errorf("the folder holds %s, a file of the damaged track", name)
		}
	}
}

// One damaged track must not cost a film its other tracks, nor one damaged
// caption the rest of its track. Here a disc's picture track has a piece
// that says it is longer than it is. ffmpeg, asked for the track as a file
// of its own, stopped the whole pass over it ("invalid data"). Now it only
// copies the track, and the piece is found when the file is written from
// that copy: the caption it belongs to is left out and counted, and the one
// before it is taken off the screen where the damaged one would have come.
func TestADamagedPictureCaptionCostsNothingElse(t *testing.T) {
	tl := tools(t)
	film := mixedFilm(t, tl, srtOf("One", "Two", "Three"))
	b := mustRead(t, film)
	// The second caption's first piece: of kind 0x16, 19 bytes long, for a
	// picture of 1920 by 1080. Its length is made 65,535. (The piece that
	// ends the first caption begins with the same three bytes, but has no
	// picture in it: 11 bytes long.)
	piece := []byte{0x16, 0x00, 0x13, 0x07, 0x80, 0x04, 0x38, 0x10}
	first := bytes.Index(b, piece)
	second := first + 1 + bytes.Index(b[first+1:], piece)
	if first < 0 || second <= first {
		t.Fatal("the film does not hold the picture track's pieces where expected")
	}
	b[second+1], b[second+2] = 0xFF, 0xFF
	dir, res, percents := extracted(t, tl, written(t, "damaged.mkv", b))
	if len(res.Tracks) != 3 {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	onlyTheDamagedTrackIsLost(t, dir, res, -1)
	if tr := res.Tracks[2]; tr.Lost != 1 || tr.FirstMs != 2000 || tr.Width != 1920 || tr.Height != 1080 {
		t.Errorf("the disc's track: %+v", tr)
	}
	if res.Tracks[0].Lost != 0 || res.Tracks[1].Lost != 0 {
		t.Errorf("the other two: %+v, %+v", res.Tracks[0], res.Tracks[1])
	}
	want := pgs(t, 1920, 1080, twoCaptions[:1])
	if got := mustRead(t, filepath.Join(dir, "p2.sup")); !reflect.DeepEqual(supPieces(t, got)[:len(supPieces(t, want))], supPieces(t, want)) {
		t.Errorf("the first caption is not there as it was: % x", got)
	}
	if got := Flatten(mustRead(t, filepath.Join(dir, "s0.ass"))); len(got) != 2 {
		t.Errorf("the styled track: %+v", got)
	}
	if got := string(mustRead(t, filepath.Join(dir, "t1.vtt"))); strings.Count(got, "-->") != 3 {
		t.Errorf("the text track:\n%s", got)
	}
	if why := rising(percents); why != "" {
		t.Error(why)
	}
}

// The text track of an MP4 file was the one sort that ffmpeg still turned
// into WebVTT itself. It dropped every caption that is not in today's
// encoding without a word, and when it could read none of a track's it gave
// up on the pass ("decode error rate"). The film here has two such tracks,
// and the captions of the first are in the old encoding.
func TestTheTextOfAnMP4InAnOldEncodingKeepsItsLines(t *testing.T) {
	tl := tools(t)
	film := filepath.Join(t.TempDir(), "two.mp4")
	srt := written(t, "b.srt", srtOf("One", "Two", "Three"))
	made(t, tl, "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10:duration=6", "-f", "lavfi", "-i", "sine=duration=6", "-i", srt, "-i", srt,
		"-map", "0:v", "-map", "1:a", "-map", "2:s", "-map", "3:s", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-c:s", "mov_text", film)
	b := mustRead(t, film)
	// A caption is kept as its length and its words. Each is in the file
	// twice, once for each track; the first is given a byte that is no
	// character in today's encoding.
	for _, words := range []string{"\x00\x03One", "\x00\x03Two", "\x00\x05Three"} {
		at := bytes.Index(b, []byte(words))
		if at < 0 || bytes.Count(b, []byte(words)) != 2 {
			t.Fatalf("the film does not hold %q twice", words)
		}
		b[at+2] = 0xE5
	}
	dir, res, _ := extracted(t, tl, written(t, "spoiled.mp4", b))
	if len(res.Tracks) != 2 {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	onlyTheDamagedTrackIsLost(t, dir, res, -1)
	for n, words := range []string{"åne åwo åhree", "One Two Three"} {
		w := strings.Fields(words)
		want := "WEBVTT\n" +
			"\n00:00:01.000 --> 00:00:01.800\n" + w[0] + "\n" +
			"\n00:00:02.000 --> 00:00:02.800\n" + w[1] + "\n" +
			"\n00:00:03.000 --> 00:00:03.800\n" + w[2] + "\n"
		if got := string(mustRead(t, filepath.Join(dir, "t"+strconv.Itoa(n)+".vtt"))); got != want || res.Tracks[n].Lost != 0 {
			t.Errorf("track %d: %+v\n%q\nwant\n%q", n, res.Tracks[n], got, want)
		}
	}
}

// How the damaged track is found, with the stand-in playing ffmpeg. First
// what the reading is followed by is tried for itself (an empty line in the
// list of what each run was for: it is asked for no file). Then the film is
// read for half the tracks at a time. A half that comes out is done; a half
// that fails is halved again; and no track is called damaged before it has
// failed in a reading of its own.
func TestFindingTheDamagedTrack(t *testing.T) {
	eight := `{"format": {"start_time": "0.000000", "duration": "100.000000"}, "streams": [{"codec_type": "audio", "codec_name": "ac3"}` +
		strings.Repeat(`, {"codec_type": "subtitle", "codec_name": "ass"}, {"codec_type": "subtitle", "codec_name": "hdmv_pgs_subtitle"}`, 4) + `]}`
	alone := `{"format": {"start_time": "0.000000", "duration": "100.000000"}, "streams": [{"codec_type": "audio", "codec_name": "ac3"}, {"codec_type": "subtitle", "codec_name": "ass"}]}`
	phone := `{"format": {"start_time": "0.000000", "duration": "100.000000"}, "streams": [{"codec_type": "audio", "codec_name": "aac"}` +
		strings.Repeat(`, {"codec_type": "subtitle", "codec_name": "mov_text"}`, 2) + `]}`
	const all = "fonts/f0 s0.mks t1.mks p2.mks"
	for name, c := range map[string]struct {
		how, film string
		damaged   []int
		runs      []string
	}{
		"the last of three":  {how: "bad:p2.mks", damaged: []int{2}, runs: []string{all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks"}},
		"the first of three": {how: "bad:s0.mks", damaged: []int{0}, runs: []string{all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks p2.mks"}},
		"the middle one":     {how: "bad:t1.mks", damaged: []int{1}, runs: []string{all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks"}},
		"two of three": {how: "bad:s0.mks,p2.mks", damaged: []int{0, 2}, runs: []string{
			all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks p2.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks"}},
		// With every track damaged nothing has shown that the film can be
		// read at all, so it is read once more, for nothing but its clock.
		"all three": {how: "bad:s0.mks,t1.mks,p2.mks", damaged: []int{0, 1, 2}, runs: []string{
			all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks p2.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks", "fonts/f0"}},
		"one of eight": {how: "bad:p5.mks", film: eight, damaged: []int{5}, runs: []string{
			"s0.mks p1.mks s2.mks p3.mks s4.mks p5.mks s6.mks p7.mks", "", "s0.mks p1.mks s2.mks p3.mks", "s4.mks p5.mks", "s4.mks", "p5.mks", "s6.mks p7.mks"}},
		"one of the two an MP4 has": {how: "bad:t0.raw", film: phone, damaged: []int{0}, runs: []string{
			"t0.raw t0.txt t1.raw t1.txt", "", "t0.raw t0.txt", "t1.raw t1.txt"}},
		// A film's only track is read for once more before it is given up.
		"the only one": {how: "bad:s0.mks", film: alone, damaged: []int{0}, runs: []string{"s0.mks", "", "s0.mks", ""}},
		// What failed once and then no more was not a track's fault.
		"a fault that does not come back":                {how: "statuses:183,0", runs: []string{all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks"}},
		"too many captions that could not be read, once": {how: "statuses:69,0", runs: []string{all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks"}},
		// ffmpeg gives up before it begins, with "invalid argument", over a
		// track it finds something missing in.
		"a track it will not begin with": {how: "bad-234:p2.mks", damaged: []int{2}, runs: []string{all, "", "fonts/f0 s0.mks", "fonts/f0 t1.mks", "fonts/f0 p2.mks"}},
	} {
		t.Run(name, func(t *testing.T) {
			tl := standInTools(t, c.how)
			if c.film != "" {
				t.Setenv(standInFilmVar, c.film)
			}
			runs := standInRuns(t)
			dir, res, percents := extracted(t, tl, "any.mkv")
			if got := runs(); !reflect.DeepEqual(got, c.runs) {
				t.Errorf("the film was read for:\n %q\nwant\n %q", got, c.runs)
			}
			var damaged []int
			for n, tr := range res.Tracks {
				if tr.Damaged {
					damaged = append(damaged, n)
				}
				if tr.Damaged == tr.Done || tr.Damaged != (tr.File == "") {
					t.Errorf("track %d: %+v", n, tr)
				}
			}
			if !reflect.DeepEqual(damaged, c.damaged) {
				t.Errorf("damaged: %v, want %v", damaged, c.damaged)
			}
			// What the folder holds is what the result lists: no file of a
			// damaged track from a reading that failed.
			want := []string{"index.json"}
			for _, tr := range res.Tracks {
				if tr.File != "" {
					want = append(want, tr.File)
				}
			}
			if len(res.Fonts) != strings.Count(c.runs[0], "fonts/") {
				t.Errorf("fonts: %+v", res.Fonts)
			}
			for _, f := range res.Fonts {
				want = append(want, "fonts", f.File)
			}
			if len(res.Fonts) == 0 {
				want = append(want, "fonts")
			}
			got := onlyOwnNames(t, dir)
			slices.Sort(got)
			slices.Sort(want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("the folder holds %v, want %v", got, want)
			}
			if back, err := Load(dir); err != nil || !reflect.DeepEqual(back, res) {
				t.Errorf("read back: %v, %+v", err, back)
			}
			// The reports only ever rise, however often the film is read.
			if why := rising(percents); why != "" {
				t.Error(why)
			}
		})
	}
}

// A damaged track is not looked for when ffmpeg says that something else
// is at fault: a full disk, a drive that fails, being stopped. That ends
// the run with nothing kept, at first or while looking: it must not be put
// down as a damaged track for good. And no track is blamed if the film
// cannot be read without it either.
func TestOtherFaultsAreNotBlamedOnATrack(t *testing.T) {
	mute := `{"format": {"start_time": "0.000000", "duration": "100.000000"}, "streams": [{"codec_type": "subtitle", "codec_name": "ass"}]}`
	for name, c := range map[string]struct {
		how, film string
		status    string
		runs      int
	}{
		"the disk is full":                      {how: "statuses:228", status: "exit status 228", runs: 1},
		"the drive fails":                       {how: "statuses:251", status: "exit status 251", runs: 1},
		"the film is gone":                      {how: "statuses:254", status: "exit status 254", runs: 1},
		"the film may not be read":              {how: "statuses:243", status: "exit status 243", runs: 1},
		"ffmpeg is stopped by something else":   {how: "statuses:255", status: "exit status 255", runs: 1},
		"the disk fills up while looking":       {how: "statuses:183,228", status: "exit status 228", runs: 2},
		"the disk fills up later while looking": {how: "statuses:183,0,0,228", status: "exit status 228", runs: 4},
		"the drive drops out while looking":     {how: "statuses:183,0,254", status: "exit status 254", runs: 3},
		// Nothing works: neither the clock (runs 2), nor going without one
		// (3), nor any track by itself (4 to 7).
		"a film that is damaged all through": {how: "statuses:183", status: "exit status 183", runs: 7},
		"any other ending":                   {how: "statuses:1", status: "exit status 1", runs: 7},
		// The clock can be started but never read to its end, with any
		// track or without (8).
		"a film that cannot be read when asked to": {how: "statuses:183,0,183,183,183,183,183,1", status: "exit status 183", runs: 7},
		"a damaged track and nothing to read by":   {how: "bad:s0.mks", film: mute, status: "exit status 183", runs: 2},
	} {
		t.Run(name, func(t *testing.T) {
			tl := standInTools(t, c.how)
			if c.film != "" {
				t.Setenv(standInFilmVar, c.film)
			}
			runs := standInRuns(t)
			dir := filepath.Join(t.TempDir(), "subs")
			var percents []int
			res, err := Extract(context.Background(), tl, "any.mkv", dir, func(p int) { percents = append(percents, p) })
			if err == nil || !strings.Contains(err.Error(), c.status) {
				t.Errorf("error: %v (result %+v), want one with %q", err, res, c.status)
			}
			if got := runs(); len(got) != c.runs {
				t.Errorf("ffmpeg was run %d times, want %d: %q", len(got), c.runs, got)
			}
			if len(percents) > 0 && percents[len(percents)-1] == 100 {
				t.Errorf("a run that failed reported 100: %v", percents)
			}
			nothingKept(t, dir)
		})
	}
}

// The numbers that ffmpeg ends with, as each system passes them on. They are
// tried here in all their forms, since a test can only ever bring about that
// of the system it runs on: what matters most is how Windows says that the
// disk is full.
func TestWhatTheNumberFFmpegEndsWithSays(t *testing.T) {
	for reason, what := range map[int64]string{2: "it is not there", 5: "the drive fails", 13: "it may not be read", 27: "the file would be too large",
		28: "the disk is full", 30: "the drive may not be written to", 122: "there is no more room for this person"} {
		// On Linux and macOS, on Windows, and on a Windows of 32 bits.
		for _, code := range []int64{256 - reason, 1<<32 - reason, -reason} {
			if !saysWhy(int(code)) {
				t.Errorf("%s (%d): it is put down to the film", what, code)
			}
		}
		if saysWhy(int(reason)) {
			t.Errorf("%d is not how ffmpeg says that %s", reason, what)
		}
	}
	if !saysWhy(255) {
		t.Error("being asked to stop is put down to the film")
	}
	for code, what := range map[int64]string{1: "something went wrong", 69: "too much could not be read", 183: "invalid data", 1<<32 - 1094995529: "invalid data, on Windows",
		234: "an invalid argument", 1<<32 - 22: "an invalid argument, on Windows", 0xC0000005: "it crashed, on Windows", 0xC0000374: "it crashed, on Windows"} {
		if saysWhy(int(code)) {
			t.Errorf("%s (%d): the film is not thought of", what, code)
		}
	}
}

// A track that calls itself text and turns out, when copied, not to be
// (or to hold more than any film has words) is left out like a damaged
// one; the film's other tracks are a result.
func TestATextTrackThatIsNotTextIsLeftOut(t *testing.T) {
	dir, res, percents := extracted(t, standInTools(t, "odd-txt"), "any.mkv")
	if len(res.Tracks) != 3 {
		t.Fatalf("tracks: %+v", res.Tracks)
	}
	onlyTheDamagedTrackIsLost(t, dir, res, 1)
	if got := strings.Join(onlyOwnNames(t, dir), " "); got != "fonts fonts/f0 index.json p2.sup s0.ass" {
		t.Errorf("the folder holds: %s", got)
	}
	if why := rising(percents); why != "" {
		t.Error(why)
	}
}

// Films in good order of which nothing is missing, although the track that
// their reading is followed by has nothing for a while: any track can pause.
// All of these were once said to lack seconds of film, and the joined
// recordings ten hours.
func TestAPauseIsNotMissingFilm(t *testing.T) {
	tl := tools(t)
	const seconds = 30
	srt := written(t, "a.srt", srtOf(strings.Split(strings.Repeat("One more line|", seconds-1), "|")...))
	picture := func(how string) []string { return []string{"-f", "lavfi", "-i", "testsrc2=size=160x90:" + how} }
	sound := func(length string) []string { return []string{"-f", "lavfi", "-i", "sine=duration=" + length} }
	const pause = "aselect='not(between(t,8,25))'"
	for name, c := range map[string]struct {
		in   [][]string
		how  []string
		text string
	}{
		// Two clips put together, one of them without sound.
		"sound-pauses.mkv": {[][]string{picture("rate=10:duration=30"), sound("30")}, []string{"-af", pause}, "srt"},
		"sound-pauses.mp4": {[][]string{picture("rate=10:duration=30"), sound("30")}, []string{"-af", pause}, "mov_text"},
		// Somebody's remarks on the film, which stop and go. That track is
		// the longest.
		"remarks.mkv": {[][]string{picture("rate=10:duration=30"), sound("30"), sound("30.5")}, []string{"-filter:a:1", pause}, "srt"},
		// A row of photographs, and a PC's screen on which nothing moves.
		"photographs.mkv": {[][]string{picture("rate=1/20:duration=100")}, nil, "srt"},
		"screen.mkv":      {[][]string{picture("rate=10:duration=60")}, []string{"-vf", "select='not(between(t,20,45))'", "-fps_mode", "vfr"}, "srt"},
	} {
		film := filepath.Join(t.TempDir(), name)
		var args []string
		for _, in := range c.in {
			args = append(args, in...)
		}
		args = append(args, "-i", srt)
		for i := range len(c.in) + 1 {
			args = append(args, "-map", strconv.Itoa(i))
		}
		args = append(append(args, "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-c:s", c.text), c.how...)
		made(t, tl, append(args, "-avoid_negative_ts", "disabled", film)...)
		dir, res, _ := extracted(t, tl, film)
		if res.MissingMs != 0 || res.FileDamaged || res.EndMissing {
			t.Errorf("%s is in good order, and is said to lack something: %+v", name, res)
		}
		if got := captionsOf(t, dir, res); got != seconds-1 {
			t.Errorf("%s: %d captions, want %d", name, got, seconds-1)
		}
	}

	// Two recordings put one behind the other in one file. The clock jumps
	// from the one to the other, forwards or back.
	recorded := func(name, at string) []byte {
		film := filepath.Join(t.TempDir(), name)
		made(t, tl, "-copyts", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=12", "-f", "lavfi", "-i", "sine=duration=12",
			"-fix_sub_duration", "-i", written(t, "two.sup", pgs(t, 720, 576, []substest.Caption{{StartMs: 2000, EndMs: 3500, X: 200, Y: 400, W: 300, H: 60, Colour: color.NRGBA{255, 0, 0, 255}}})),
			"-map", "0", "-map", "1", "-map", "2", "-c:v", "libx264", "-preset", "ultrafast", "-g", "50", "-c:a", "mp2", "-c:s", "dvbsub", "-output_ts_offset", at, "-f", "mpegts", film)
		return mustRead(t, film)
	}
	early, late := recorded("early.ts", "0"), recorded("late.ts", "36000")
	for name, film := range map[string][]byte{
		"later":   append(bytes.Clone(early), late...),
		"earlier": append(bytes.Clone(late), early...),
		// It begins in the middle of a picture, as recordings do. ffmpeg has
		// something to say about that, which is not about the captions.
		"later, begun half-way": append(bytes.Clone(early[len(early)/10/188*188:]), late...),
	} {
		_, res, _ := extracted(t, tl, written(t, "joined.ts", film))
		if res.MissingMs != 0 || res.FileDamaged || res.EndMissing {
			t.Errorf("two recordings, the second from %s: %+v", name, res)
		}
	}
}

// How much is missing is counted in every reading of a film. A film that is
// read several times, to find which of its tracks is damaged, does not lack
// more for that.
func TestWhatIsMissingIsNotAddedUp(t *testing.T) {
	tl := standInTools(t, "bad:p2.mks")
	var clock []string
	for second := range 101 {
		if second <= 2 || second >= 12 {
			clock = append(clock, strconv.Itoa(second*1000))
		}
	}
	t.Setenv(standInClockVar, strings.Join(clock, " "))
	runs := standInRuns(t)
	dir, res, _ := extracted(t, tl, "any.mkv")
	if got := runs(); len(got) != 5 {
		t.Fatalf("the film was read for %q", got)
	}
	onlyTheDamagedTrackIsLost(t, dir, res, 2)
	if res.MissingMs != 10000 || !res.FileDamaged || res.EndMissing {
		t.Errorf("%+v", res)
	}
	// Of an MP4 nothing is said to be missing: it has the times of what is in
	// a hole in another place.
	t.Setenv(standInFilmVar, strings.Replace(standInFilm, `{"format": {`, `{"format": {"format_name": "mov,mp4,m4a,3gp,3g2,mj2", `, 1))
	if _, res, _ := extracted(t, standInTools(t, "ok"), "any.mp4"); res.MissingMs != 0 || !res.FileDamaged {
		t.Errorf("an MP4: %+v", res)
	}
}

// What is made of each thing that ffmpeg says. The lines are those of the
// two converters.
func TestWhatFFmpegSaysAboutTheReading(t *testing.T) {
	const mkv, mp4, ts = "matroska,webm", "mov,mp4,m4a,3gp,3g2,mj2", "mpegts"
	failed := func(line string) remarks { return remarks{failed: line} }
	for line, c := range map[string]struct {
		reader string
		want   remarks
	}{
		// The drive fails.
		"[in#0/mpegts @ 0x1] Error during demuxing: Input/output error":                                 {ts, failed("[in#0/mpegts @ 0x1] Error during demuxing: Input/output error")},
		"[in#0/matroska,webm @ 0x1] Error during demuxing: Connection timed out":                        {mkv, failed("[in#0/matroska,webm @ 0x1] Error during demuxing: Connection timed out")},
		"[in#0/matroska,webm @ 0x1] Error retrieving a packet from demuxer: Connection reset by peer":   {mkv, failed("[in#0/matroska,webm @ 0x1] Error retrieving a packet from demuxer: Connection reset by peer")},
		"[matroska,webm @ 0x1] Read error":                                                              {mkv, failed("[matroska,webm @ 0x1] Read error")},
		"[matroska,webm @ 0x1] Read error at pos. 5000 (0x1388)":                                        {mkv, failed("[matroska,webm @ 0x1] Read error at pos. 5000 (0x1388)")},
		"A Film.mkv: Input/output error":                                                                {mkv, failed("A Film.mkv: Input/output error")},
		"[in#0/mov,mp4,m4a,3gp,3g2,mj2 @ 0x1] INPUT/OUTPUT ERROR":                                       {mp4, failed("[in#0/mov,mp4,m4a,3gp,3g2,mj2 @ 0x1] INPUT/OUTPUT ERROR")},
		"[mp4 @ 0x1] Partial file\n[mp4 @ 0x1] Read error\n[mp4 @ 0x1] Error during demuxing: whatever": {mp4, remarks{failed: "[mp4 @ 0x1] Read error", ended: true}},
		// The file ends too soon.
		"[matroska,webm @ 0x1] File ended prematurely":                                {mkv, remarks{ended: true}},
		"[matroska,webm @ 0x1] File ended prematurely at pos. 5000 (0x1388)":          {mkv, remarks{ended: true}},
		"[in#0/matroska,webm @ 0x1] File ended prematurely":                           {mkv, remarks{ended: true}},
		"[mov,mp4,m4a,3gp,3g2,mj2 @ 0x1] stream 1, offset 0xc8662: partial file":      {mp4, remarks{ended: true}},
		"[in#0/mov,mp4,m4a,3gp,3g2,mj2 @ 0x1] stream 2, offset 0xc8662: partial file": {mp4, remarks{ended: true}},
		"Truncating packet of size 5000 to 1000":                                      {mkv, remarks{overlong: true}},
		// Something else is wrong with it.
		"[matroska,webm @ 0x1] 0x00 at pos 5000 (0x1388) invalid as first byte of an EBML number": {mkv, remarks{odd: true}},
		"[in#0/mpegts @ 0x1] max resync size reached, could not find sync byte":                   {ts, remarks{odd: true}},
		"[mpegts @ 0x1] max resync size reached, could not find sync byte":                        {ts, remarks{odd: true}},
		// The list of chapters is gone, and the film is whole.
		"[in#0 @ 0x1] Referenced QT chapter track not found":                    {mp4, remarks{}},
		"[mov,mp4,m4a,3gp,3g2,mj2 @ 0x1] Referenced QT chapter track not found": {mp4, remarks{}},
		// What it says when it tries to decode the beginning of a recording,
		// or about what it writes, is not about the reading.
		"[h264 @ 0x1] non-existing PPS 0 referenced\n[h264 @ 0x1] no frame!":      {ts, remarks{}},
		"[mpeg2video @ 0x1] Invalid frame dimensions 0x0.":                        {ts, remarks{}},
		"[matroska @ 0x1] Non-monotonous DTS in output stream":                    {mkv, remarks{}},
		"[out#0/matroska @ 0x1] Something about what is written":                  {mkv, remarks{}},
		"[mpegts @ 0x1] Something said of a file that is not known to be read so": {"", remarks{}},
		"": {mkv, remarks{}},
	} {
		// It comes in pieces of any size, and the last line may not be ended.
		for _, size := range []int{1, 7, 10000} {
			for _, end := range []string{"", "\n", "\r\n"} {
				said := &heard{reader: c.reader}
				for text := line + end; text != ""; {
					n := min(size, len(text))
					said.Write([]byte(text[:n]))
					text = text[n:]
				}
				if got := said.remarks(); got != c.want {
					t.Errorf("%q, %d bytes at a time: %+v, want %+v", line+end, size, got, c.want)
				}
			}
		}
	}
	// What was said first counts, however much comes after it.
	said := &heard{reader: mkv}
	fmt.Fprintln(said, "[matroska,webm @ 0x1] Read error")
	for range 1000 {
		fmt.Fprintln(said, "[matroska,webm @ 0x1] Error during demuxing: Input/output error")
	}
	if got := said.remarks().failed; got != "[matroska,webm @ 0x1] Read error" {
		t.Errorf("the first of many: %q", got)
	}
}
