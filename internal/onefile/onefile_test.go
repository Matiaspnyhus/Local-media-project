package onefile_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

func tools(t *testing.T) (ffmpeg, ffprobe string) {
	t.Helper()
	ffmpeg, ffprobe = probe.FindFFmpeg(), probe.Find()
	if ffmpeg == "" || ffprobe == "" {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatal("ffmpeg and ffprobe were not found, and LM_REQUIRE_FFMPEG says they must be")
		}
		t.Skip("ffmpeg and ffprobe are not installed here")
	}
	return ffmpeg, ffprobe
}

// run starts a helper and returns what it wrote, and an error with its
// complaints in it.
func run(helper string, in io.Reader, args ...string) (string, error) {
	return runIn("", helper, in, args...)
}

// runIn does so in a folder, from which names without one count.
func runIn(dir, helper string, in io.Reader, args ...string) (string, error) {
	cmd := exec.Command(helper, args...)
	var said bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stderr = dir, in, &said
	out, err := cmd.Output()
	if err != nil {
		err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(said.Bytes()))
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n"), err
}

// made has ffmpeg make a file for a test.
func made(t *testing.T, ffmpeg, path string, args ...string) string {
	t.Helper()
	if _, err := run(ffmpeg, nil, append(append([]string{"-v", "error", "-nostdin", "-y"}, args...), path)...); err != nil {
		t.Fatalf("making %s: %v", filepath.Base(path), err)
	}
	return path
}

func written(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// tracks is what ffprobe says is in a file: its kind, and each track's.
func tracks(ffprobe string, input ...string) (string, error) {
	return run(ffprobe, nil, append([]string{"-v", "error", "-show_entries", "format=format_name:stream=codec_type,codec_name,width,height",
		"-of", "compact=p=0"}, input...)...)
}

// otherSize is the size of the picture of the film that the tricks below
// point at. Nothing else here has it.
const otherSize = "width=176|height=98"

// manifest describes a stream that lies at address. It is what a streaming
// service gives a player, and to ffmpeg a kind of film.
func manifest(address string) string {
	return `<?xml version="1.0"?>
<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011" type="static" mediaPresentationDuration="PT1S" minBufferTime="PT1S">
<Period><AdaptationSet mimeType="video/mp4"><Representation id="1" bandwidth="1000" codecs="mp4v.20.9" width="16" height="16"><BaseURL>` + address + `</BaseURL><SegmentBase indexRange="0-0"/></Representation></AdaptationSet></Period>
</MPD>
`
}

// Word for word what the helpers are told. Either of the two lists keeps the
// tricks below from working by itself, so a hole in one of them shows here
// and nowhere else.
func TestWhatTheHelpersAreTold(t *testing.T) {
	const (
		films    = "mov,matroska,avi,srt,ass,mpegts,asf,mpeg,mpegvideo,m4v,flv"
		captions = "srt,webvtt,ass,microdvd,subviewer,subviewer1,mpsub,mpl2,vplayer"
		path     = `D:\Films\Some Film (2015).mkv` // a full path, on every system this runs on
	)
	for what, c := range map[string]struct{ told, want []string }{
		"a film":                    {onefile.Film(path), []string{"-protocol_whitelist", "file", "-format_whitelist", films, "-i", path}},
		"a film in the same folder": {onefile.Film("film.mkv"), []string{"-protocol_whitelist", "file", "-format_whitelist", films, "-i", "file:film.mkv"}},
		"captions":                  {onefile.Captions(path), []string{"-protocol_whitelist", "file", "-format_whitelist", captions, "-i", path}},
		"captions handed over":      {onefile.CaptionText(), []string{"-protocol_whitelist", "pipe", "-format_whitelist", captions, "-i", "pipe:0"}},
		"drawn captions":            {onefile.Drawn(path), []string{"-protocol_whitelist", "file", "-format_whitelist", "sup,matroska", "-i", path}},
	} {
		if !slices.Equal(c.told, c.want) {
			t.Errorf("for %s the helpers are told\n%q\nwant\n%q", what, c.told, c.want)
		}
	}
}

// Should something lead a helper to an address in spite of the kinds of file
// that it may read, it opens nothing but files.
func TestAnAddressIsNotOpened(t *testing.T) {
	t.Parallel()
	ffmpeg, ffprobe := tools(t)
	film := made(t, ffmpeg, filepath.Join(t.TempDir(), "Other.mkv"), "-f", "lavfi", "-i", "testsrc=size=176x98:rate=25:duration=1", "-c:v", "mpeg4")
	var asked atomic.Int32
	network := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.ServeFile(w, r, film)
	}))
	defer network.Close()
	address := network.URL + "/Other.mkv"
	if out, err := tracks(ffprobe, "-i", address); !strings.Contains(out, otherSize) || asked.Load() == 0 {
		t.Fatalf("this test shows nothing: without the options the film is not found at its address either (%q %v)", out, err)
	}
	asked.Store(0)
	for kind, input := range map[string][]string{"a film": onefile.Film("x"), "captions": onefile.Captions("x"), "captions handed over": onefile.CaptionText(), "drawn captions": onefile.Drawn("x")} {
		input[len(input)-1] = address
		if out, err := tracks(ffprobe, input...); err == nil || out != "" {
			t.Errorf("ffprobe opened an address as %s: %q %v", kind, out, err)
		}
		if out, err := run(ffmpeg, nil, append(append([]string{"-v", "error", "-nostdin"}, input...), "-map", "0", "-c", "copy", "-f", "matroska", "pipe:1")...); err == nil || out != "" {
			t.Errorf("ffmpeg opened an address as %s, and made %d bytes of it", kind, len(out))
		}
	}
	if n := asked.Load(); n > 0 {
		t.Errorf("the network was asked %d times", n)
	}
}

// A few lines of text called a film are not the film, or the address, that
// they name. The first of these is how it was found.
func TestAListOfOtherFilesIsNoFilm(t *testing.T) {
	t.Parallel()
	ffmpeg, ffprobe := tools(t)
	dir := t.TempDir()
	other := made(t, ffmpeg, filepath.Join(dir, "Other.mp4"), "-f", "lavfi", "-i", "testsrc=size=176x98:rate=25:duration=1", "-c:v", "mpeg4")
	made(t, ffmpeg, filepath.Join(dir, "Other.ts"), "-i", other, "-c", "copy")
	made(t, ffmpeg, filepath.Join(dir, "Disc (2015).sub"), "-i", other, "-c:v", "mpeg2video", "-f", "vob")
	var asked atomic.Int32
	network := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.ServeFile(w, r, other)
	}))
	defer network.Close()

	playlist := func(address string) string {
		return "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:2\n#EXT-X-MEDIA-SEQUENCE:0\n#EXTINF:1.0,\n" + address + "\n#EXT-X-ENDLIST\n"
	}
	tricks := map[string]string{
		"Stream, by its path (2015).mp4":    manifest("file:" + filepath.ToSlash(other)),
		"Stream, beside it (2015).mkv":      manifest("Other.mp4"),
		"Stream, on the network (2015).mp4": manifest(network.URL + "/Other.mp4"),
		"Parts (2015).avi":                  "ffconcat version 1.0\nfile Other.mp4\n",
		"Parts, by a path (2015).mpg":       "ffconcat version 1.0\nfile '" + filepath.ToSlash(other) + "'\n",
		"Playlist (2015).ts":                playlist("Other.ts"),
		// Not an ending the library takes, but the one by which ffmpeg knows
		// a playlist best.
		"Playlist (2015).m3u8":               playlist("Other.ts"),
		"Playlist, on the network.m3u8":      playlist(network.URL + "/Other.ts"),
		"Call (2015).mpeg":                   "v=0\no=- 0 0 IN IP4 127.0.0.1\ns=x\nc=IN IP4 127.0.0.1\nt=0 0\nm=video 5004 RTP/AVP 33\n",
		"Disc (2015).wmv":                    "# VobSub index file, v7 (do not modify this line!)\nid: en, index: 0\ntimestamp: 00:00:00:100, filepos: 000000000\n",
		"Cinema package (2015).mov":          `<?xml version="1.0"?><CompositionPlaylist xmlns="http://www.smpte-ra.org/schemas/2067-3/2016"></CompositionPlaylist>`,
		"Captions of another film.srt":       "ffconcat version 1.0\nfile Other.mp4\n",
		"Captions, by a manifest (2015).vtt": manifest("Other.mp4"),
	}
	// Without the options the same files are the other film. If no trick
	// worked even so, this test would show nothing.
	fooled := 0
	for name, text := range tricks {
		if out, _ := tracks(ffprobe, "-i", written(t, filepath.Join(dir, name), text)); strings.Contains(out, otherSize) {
			fooled++
			t.Logf("without the options, %q is shown as the other film", name)
		}
	}
	if fooled < 2 {
		t.Errorf("only %d of the tricks work without the options, so this test shows little", fooled)
	}
	asked.Store(0)
	t.Run("with the options", func(t *testing.T) {
		for name := range tricks {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				path := filepath.Join(dir, name)
				for kind, input := range map[string][]string{"a film": onefile.Film(path), "captions": onefile.Captions(path), "drawn captions": onefile.Drawn(path)} {
					if out, err := tracks(ffprobe, input...); err == nil || strings.Contains(out, "codec_type") {
						t.Errorf("ffprobe took it for %s: %s", kind, out)
					}
					if out, err := run(ffmpeg, nil, append(append([]string{"-v", "error", "-nostdin"}, input...), "-map", "0", "-c", "copy", "-f", "matroska", "pipe:1")...); err == nil || out != "" {
						t.Errorf("ffmpeg took it for %s, and made %d bytes of it", kind, len(out))
					}
				}
			})
		}
	})
	if n := asked.Load(); n > 0 {
		t.Errorf("the network was asked %d times", n)
	}
}

// A QuickTime film can say that what it shows is kept in another file, and
// QuickTime films are on the list. ffmpeg does not go and look unless it is
// asked to.
func TestAQuickTimeFilmCannotPointElsewhere(t *testing.T) {
	t.Parallel()
	ffmpeg, _ := tools(t)
	dir := t.TempDir()
	other := made(t, ffmpeg, filepath.Join(dir, "Other.mov"), "-f", "lavfi", "-i", "testsrc=size=176x98:rate=25:duration=1", "-c:v", "mpeg4")
	b, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	film := written(t, filepath.Join(dir, "Film (2015).mov"), string(keptIn(t, b, "Other.mov")))
	picture := func(before ...string) int {
		args := append(append([]string{"-v", "error", "-nostdin"}, before...), onefile.Film(filepath.ToSlash(film))...)
		out, _ := run(ffmpeg, nil, append(args, "-map", "0:v:0", "-f", "rawvideo", "-pix_fmt", "gray", "pipe:1")...)
		return len(out)
	}
	if n := picture(); n > 0 {
		t.Errorf("the film showed %d bytes of a picture that is kept in another file", n)
	}
	// That the film is what it is meant to be: asked to, ffmpeg does go and
	// look, and there the picture is.
	if n := picture("-enable_drefs", "1"); n < 176*98 {
		if runtime.GOOS == "linux" {
			t.Errorf("this test shows nothing: even when asked to, ffmpeg does not find the picture in the other file (%d bytes)", n)
		} else {
			t.Logf("ffmpeg does not find the picture in the other file here even when asked to (%d bytes)", n)
		}
	}
}

// keptIn makes, of a QuickTime film with its table of contents at the end,
// one that has no picture itself and says that it is in the file called name
// beside it.
func keptIn(t *testing.T, film []byte, name string) []byte {
	box := func(kind string, body []byte) []byte {
		return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8)), kind...), body...)
	}
	field := func(text string, room int) []byte { // a length, then the text in as much room as there is
		return append([]byte{byte(len(text))}, append([]byte(text), make([]byte, room-len(text))...)...)
	}
	numbers := func(n ...uint16) (b []byte) {
		for _, v := range n {
			b = binary.BigEndian.AppendUint16(b, v)
		}
		return b
	}
	// An "alias", as the Macs of old wrote them: the disk's name, the file's
	// name, how many folders up and down the way there goes, and the whole
	// path.
	const disk = "Disk"
	path := disk + ":" + name
	if len(path)%2 == 1 {
		path += "\x00"
	}
	alias := slices.Concat(make([]byte, 4+10), field(disk, 27), make([]byte, 12), field(name, 63), make([]byte, 16), numbers(1, 1), make([]byte, 16),
		numbers(2, uint16(len(path))), []byte(path), numbers(0xffff, 0))
	changed := false
	var walk func(b []byte) []byte
	walk = func(b []byte) (out []byte) {
		for len(b) >= 8 {
			n := int(binary.BigEndian.Uint32(b))
			if n < 8 || n > len(b) {
				t.Fatalf("a box of %d bytes where %d are left", n, len(b))
			}
			kind, body := string(b[4:8]), b[8:n]
			switch kind {
			case "moov", "trak", "mdia", "minf", "dinf":
				body = walk(body)
			case "dref":
				body, changed = append([]byte{0, 0, 0, 0, 0, 0, 0, 1}, box("alis", alias)...), true
			case "mdat":
				body = make([]byte, len(body))
			}
			out, b = append(out, box(kind, body)...), b[n:]
		}
		return out
	}
	if !bytes.Contains(film[bytes.Index(film, []byte("mdat")):], []byte("moov")) {
		t.Fatal("the table of contents is not at the end of the file, where it can grow without anything moving")
	}
	out := walk(film)
	if !changed {
		t.Fatal("the film does not say where its picture is kept")
	}
	return out
}

// Every kind of film that the library takes opens as it did without the
// options.
func TestEveryKindTheLibraryTakesOpens(t *testing.T) {
	t.Parallel()
	ffmpeg, ffprobe := tools(t)
	dir := t.TempDir()
	srt := written(t, filepath.Join(dir, "in.srt"), "1\n00:00:00,200 --> 00:00:01,200\nHello from inside\n\n")
	av := []string{"-f", "lavfi", "-i", "testsrc=size=160x90:rate=25:duration=2", "-f", "lavfi", "-i", "sine=frequency=440:duration=2"}
	avs := append(slices.Clone(av), "-i", srt, "-map", "0:v", "-map", "1:a", "-map", "2:s")
	films := []struct {
		name string
		kind string // the beginning of ffprobe's name for it
		args []string
	}{
		{"Film.mp4", "mov", append(slices.Clone(avs), "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-c:s", "mov_text")},
		{"Film.m4v", "mov", append(slices.Clone(avs), "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-c:s", "mov_text", "-f", "mp4")},
		{"Film.mov", "mov", append(slices.Clone(av), "-c:v", "mpeg4", "-c:a", "pcm_s16le")},
		{"Film.mkv", "matroska", append(slices.Clone(avs), "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "ac3", "-c:s", "srt")},
		{"Film.webm", "matroska", append(slices.Clone(avs), "-c:v", "libvpx", "-deadline", "realtime", "-c:a", "libopus", "-c:s", "webvtt")},
		{"Film.avi", "avi", append(slices.Clone(av), "-c:v", "mpeg4", "-vtag", "XVID", "-c:a", "mp2")},
		{"Film.ts", "mpegts", append(slices.Clone(av), "-c:v", "mpeg2video", "-c:a", "ac3")},
		{"Film.m2ts", "mpegts", append(slices.Clone(av), "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "ac3", "-f", "mpegts", "-mpegts_m2ts_mode", "1")},
		{"Film.wmv", "asf", append(slices.Clone(av), "-c:v", "wmv2", "-c:a", "wmav2")},
		{"Film.mpg", "mpeg", append(slices.Clone(av), "-c:v", "mpeg1video", "-c:a", "mp2")},
		{"Film.mpeg", "mpeg", append(slices.Clone(av), "-c:v", "mpeg2video", "-c:a", "ac3", "-f", "vob")},
		// The same endings with nothing around the picture.
		{"Bare.mpg", "mpegvideo", append(slices.Clone(av), "-an", "-c:v", "mpeg2video", "-f", "mpeg2video")},
		{"Bare.m4v", "m4v", append(slices.Clone(av), "-an", "-c:v", "mpeg4", "-f", "m4v")},
		// The ending of another kind.
		{"Really.a.mkv.mp4", "matroska", append(slices.Clone(av), "-c:v", "mpeg4", "-c:a", "ac3", "-f", "matroska")},
		{"Flash.mp4", "flv", append(slices.Clone(av), "-c:v", "flv1", "-c:a", "aac", "-f", "flv")},
	}
	for _, f := range films {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			path := made(t, ffmpeg, filepath.Join(dir, f.name), f.args...)
			want, err := tracks(ffprobe, "-i", path)
			if err != nil || !strings.Contains(want, "format_name="+f.kind) || !strings.Contains(want, "codec_type=video") {
				t.Fatalf("not what it should be for this test: %s %v", want, err)
			}
			if got, err := tracks(ffprobe, onefile.Film(path)...); err != nil || got != want {
				t.Errorf("ffprobe: with the options %q %v, without them %q", got, err, want)
			}
			all := []string{"-map", "0", "-c", "copy", "-f", "framemd5", "pipe:1"} // each piece of it, unchanged
			wantAll, _ := run(ffmpeg, nil, append([]string{"-v", "error", "-nostdin", "-i", path}, all...)...)
			if got, err := run(ffmpeg, nil, append(append([]string{"-v", "error", "-nostdin"}, onefile.Film(path)...), all...)...); err != nil || got != wantAll || strings.Count(got, "\n") < 20 {
				t.Errorf("ffmpeg: %d bytes with the options, %d without them, %v", len(got), len(wantAll), err)
			}
		})
	}
	// Should the library come to take another ending, there has to be a film
	// of it above.
	for _, ending := range strings.Fields("3g2 3gp amv asf avi avs divx dv dvr-ms f4v flv h264 hevc iso m1v m2p m2t m2ts m2v m3u8 m4v mjpeg mk3d mkv mov mp4 mpe " +
		"mpeg mpg mpv mts mxf nsv nut ogm ogv qt rm rmvb tp trp ts vob webm wm wmv wtv xvid y4m") {
		if library.IsVideo("Film."+ending) && !slices.ContainsFunc(films, func(f struct {
			name, kind string
			args       []string
		}) bool {
			return f.name == "Film."+ending
		}) {
			t.Errorf("the library takes .%s, and no film of that ending is tried here", ending)
		}
	}
}

// Subtitles kept inside an .avi are read by ffmpeg as a file within the
// file, so their kinds have to be on the films' list too. ffmpeg does not
// write such an .avi, so one is put together here.
func TestSubtitlesInsideAnAVI(t *testing.T) {
	t.Parallel()
	ffmpeg, ffprobe := tools(t)
	dir := t.TempDir()
	plain, err := os.ReadFile(made(t, ffmpeg, filepath.Join(dir, "in.avi"), "-f", "lavfi", "-i", "testsrc=size=160x90:rate=25:duration=1", "-c:v", "mpeg4"))
	if err != nil {
		t.Fatal(err)
	}
	for kind, text := range map[string]string{
		"subrip": "1\n00:00:00,100 --> 00:00:00,900\nHello from inside\n\n",
		"ass":    script("Hello from inside"),
	} {
		path := written(t, filepath.Join(dir, kind+".avi"), string(withSubtitles(plain, text)))
		if got, err := tracks(ffprobe, onefile.Film(path)...); err != nil || !strings.Contains(got, "codec_name="+kind) {
			t.Errorf("%s inside an .avi: %q %v", kind, got, err)
		}
		if got, err := words(ffmpeg, nil, onefile.Film(path)...); err != nil || !strings.Contains(got, "Hello from inside") {
			t.Errorf("%s inside an .avi came out as %q %v", kind, got, err)
		}
	}
}

func words(ffmpeg string, in io.Reader, input ...string) (string, error) {
	return run(ffmpeg, in, append(append([]string{"-v", "error"}, input...), "-map", "0:s:0", "-f", "webvtt", "pipe:1")...)
}

// withSubtitles puts a track of subtitles into an .avi: one more track in
// its list, and the whole text as the first piece of what follows.
func withSubtitles(avi []byte, text string) []byte {
	le := binary.LittleEndian
	chunk := func(kind string, body []byte) []byte {
		out := append(le.AppendUint32([]byte(kind), uint32(len(body))), body...)
		if len(body)%2 == 1 {
			out = append(out, 0)
		}
		return out
	}
	each := func(b []byte, do func(kind string, body []byte)) {
		for len(b) >= 8 {
			n := int(le.Uint32(b[4:]))
			do(string(b[:4]), b[8:8+n])
			b = b[min(len(b), 8+n+n%2):]
		}
	}
	var out []byte
	each(avi[12:], func(kind string, body []byte) {
		switch {
		case kind == "LIST" && string(body[:4]) == "hdrl":
			list := []byte("hdrl")
			each(body[4:], func(kind string, body []byte) {
				if kind == "avih" { // among other things, how many tracks there are
					body = bytes.Clone(body)
					le.PutUint32(body[24:], 2)
				}
				list = append(list, chunk(kind, body)...)
			})
			track := make([]byte, 56)
			copy(track, "txts")
			le.PutUint32(track[20:], 1)  // one tick
			le.PutUint32(track[24:], 25) // is a 25th of a second
			le.PutUint32(track[32:], 1)  // and there is one piece
			list = append(list, chunk("LIST", slices.Concat([]byte("strl"), chunk("strh", track), chunk("strf", nil)))...)
			out = append(out, chunk("LIST", list)...)
		case kind == "LIST" && string(body[:4]) == "movi":
			var piece []byte
			piece = append(piece, "GAB2\x00\x02\x00"...)
			name := []byte("E\x00n\x00\x00\x00")
			piece = append(le.AppendUint32(piece, uint32(len(name))), name...)
			piece = le.AppendUint32(append(piece, 4, 0), uint32(len(text)))
			piece = append(piece, text...)
			out = append(out, chunk("LIST", slices.Concat([]byte("movi"), chunk("01tx", piece), body[4:]))...)
		case kind != "idx1": // the index, which would no longer be right; it can be without
			out = append(out, chunk(kind, body)...)
		}
	})
	return append(append(le.AppendUint32([]byte("RIFF"), uint32(len(out)+4)), "AVI "...), out...)
}

func script(line string) string {
	return `[Script Info]
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,1,1,2,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:00.10,0:00:00.90,Default,,0,0,0,,` + line + "\n"
}

// The same for the files of subtitles that lie beside a film.
func TestEveryKindOfSubtitlesOpens(t *testing.T) {
	t.Parallel()
	ffmpeg, _ := tools(t)
	dir := t.TempDir()
	for name, text := range map[string]string{
		"Film.srt":       "1\n00:00:01,000 --> 00:00:02,500\nHello there\n\n2\n00:00:03,000 --> 00:00:04,000\nAnd bye\n\n",
		"Film.vtt":       "WEBVTT\n\n00:00:01.000 --> 00:00:02.500\nHello there\n\n00:00:03.000 --> 00:00:04.000\nAnd bye\n\n",
		"Film.ass":       script("Hello there"),
		"Film.ssa":       strings.Replace(strings.Replace(script("Hello there"), "v4.00+", "v4.00", 1), "Dialogue: 0,", "Dialogue: Marked=0,", 1),
		"Frames.sub":     "{1}{1}25\n{25}{62}Hello there\n{75}{100}And bye\n",
		"SubViewer.sub":  "[INFORMATION]\n[TITLE]\n[END INFORMATION]\n[SUBTITLE]\n[COLF]&HFFFFFF,[STYLE]bd,[SIZE]18,[FONT]Arial\n00:00:01.00,00:00:02.50\nHello there\n\n00:00:03.00,00:00:04.00\nAnd bye\n\n",
		"SubViewer1.sub": "** START SCRIPT **\n[TITLE]\nx\n******** START SCRIPT ********\n[00:00:01]\nHello there\n[00:00:02]\n\n[00:00:03]\nAnd bye\n[00:00:04]\n\n******** END SCRIPT ********\n",
		"MPlayer.sub":    "TITLE=x\nFORMAT=TIME\n\n1.0 1.5\nHello there\n\n0.5 1.0\nAnd bye\n\n",
		"MPL2.sub":       "[10][25]Hello there\n[30][40]And bye\n[50][60]Now\n",
		"VPlayer.sub":    "00:00:01:Hello there\n00:00:03:And bye\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := written(t, filepath.Join(dir, name), text)
			want, err := words(ffmpeg, nil, "-i", path)
			if err != nil || !strings.Contains(want, "Hello there") {
				t.Fatalf("not what it should be for this test: %q %v", want, err)
			}
			if got, err := words(ffmpeg, nil, onefile.Captions(path)...); err != nil || got != want {
				t.Errorf("%q %v with the options, %q without them", got, err, want)
			}
			if got, err := words(ffmpeg, strings.NewReader(text), onefile.CaptionText()...); err != nil || got != want {
				t.Errorf("handed over as text: %q %v, want %q", got, err, want)
			}
		})
	}
}

// The tracks of drawn subtitles that the program copies out of a film.
func TestDrawnSubtitlesOpen(t *testing.T) {
	t.Parallel()
	ffmpeg, ffprobe := tools(t)
	dir := t.TempDir()
	film := made(t, ffmpeg, filepath.Join(dir, "film.mkv"), "-f", "lavfi", "-i", "color=c=black:size=320x180:rate=5:duration=1", "-f", "lavfi", "-i", "color=c=white:size=64x32:rate=1:duration=1",
		"-map", "0:v", "-c:v", "mpeg4")
	if got, err := tracks(ffprobe, onefile.Drawn(film)...); err != nil || !strings.Contains(got, "format_name=matroska") {
		t.Errorf("a .mks: %q %v", got, err)
	}
	// A Blu-ray disc's caption with nothing in it: the start and the end of
	// a picture that shows nothing, which is all it takes to be one.
	sup := []byte{'P', 'G', 0, 0, 0, 90, 0, 0, 0, 0, 0x16, 0, 11, 0, 160, 0, 90, 0x10, 0, 1, 0x80, 0, 0, 0,
		'P', 'G', 0, 0, 0, 90, 0, 0, 0, 0, 0x80, 0, 0}
	if got, err := tracks(ffprobe, onefile.Drawn(written(t, filepath.Join(dir, "p0.sup"), string(bytes.Repeat(sup, 4))))...); err != nil || !strings.Contains(got, "format_name=sup") {
		t.Errorf("a .sup: %q %v", got, err)
	}
}

// A film's name is a name, whatever it looks like.
func TestNamesThatLookLikeSomethingElse(t *testing.T) {
	t.Parallel()
	ffmpeg, ffprobe := tools(t)
	dir := t.TempDir()
	names := []string{"-y.mkv", "film%03d.mkv", "100% Film.mkv", "Film, the (2015) [x'y].mkv"}
	if runtime.GOOS != "windows" { // which has no such names
		names = append(names, "Film: The Return (2015).mkv", "http://film.mkv", "concat:one|two.mkv", "pipe:0", "subfile,,start,0,end,9,,:film.mkv")
	}
	film, err := os.ReadFile(made(t, ffmpeg, filepath.Join(dir, "film.mkv"), "-f", "lavfi", "-i", "testsrc=size=160x90:rate=25:duration=1", "-c:v", "mpeg4"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			full := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
				t.Fatal(err)
			}
			written(t, full, string(film))
			for _, path := range []string{name, full} {
				if got, err := runIn(dir, ffprobe, nil, append([]string{"-v", "error", "-show_entries", "stream=codec_type", "-of", "compact=p=0"}, onefile.Film(path)...)...); err != nil || !strings.Contains(got, "codec_type=video") {
					t.Errorf("ffprobe, given %q: %q %v", path, got, err)
				}
				if got, err := runIn(dir, ffmpeg, nil, append(append([]string{"-v", "error", "-nostdin"}, onefile.Film(path)...), "-c", "copy", "-f", "framemd5", "pipe:1")...); err != nil || strings.Count(got, "\n") < 20 {
					t.Errorf("ffmpeg, given %q: %q %v", path, got, err)
				}
			}
		})
	}
}

// Whatever starts a helper on a file has to take its options from this
// package. This looks through the program's own code for a place that does
// not.
func TestEveryStartOfAHelperAsksHere(t *testing.T) {
	except := map[string]string{
		"internal/hls/abilities.go": "asks the converter what it can do, and gives it no file",
		// These wait until the work that goes on in them elsewhere is done.
		"internal/hls/hls.go":        "to be changed",
		"internal/hls/convert.go":    "to be changed",
		"internal/hls/facts.go":      "to be changed",
		"internal/hls/grid.go":       "to be changed",
		"internal/subs/extract.go":   "to be changed",
		"internal/subs/subs.go":      "to be changed",
		"internal/server/helpers.go": "to be changed",
	}
	// A line that starts a helper, or that names a file for it to read.
	starts := regexp.MustCompile(`exec\.Command(Context)?\(.*(?i:ffmpeg|ffprobe)|"-i"`)
	root := filepath.Join("..", "..")
	seen := 0
	for _, part := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, part), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			code, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "internal/onefile/") || !starts.Match(code) {
				return nil
			}
			seen++
			asks := bytes.Contains(code, []byte("onefile."))
			_, excepted := except[rel]
			switch {
			case !asks && !excepted:
				t.Errorf("%s starts ffmpeg or ffprobe without the options of this package, so a film could have it open other files", rel)
			case asks && excepted:
				t.Errorf("%s takes the options of this package now, so it goes off the list in this test", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 2 {
		t.Errorf("only %d places were found, so this test shows nothing", seen)
	}
}
