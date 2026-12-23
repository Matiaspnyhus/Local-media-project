package subs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The words of a caption as SubRip tracks hold them, and what is written
// for them: the three marks WebVTT also knows are kept, other marks are
// left out, and nothing else can mean anything to WebVTT.
func TestWordsOfATextTrack(t *testing.T) {
	for words, want := range map[string][]string{
		"Just words":                              {"Just words"},
		"Two\nlines":                              {"Two", "lines"},
		"Windows\r\nline ends":                    {"Windows", "line ends"},
		"An empty\n\n \nline between":             {"An empty", "line between"},
		"  spaces around  \n":                     {"spaces around"},
		"<i>Slanted</i> and <b>bold</b>":          {"<i>Slanted</i> and <b>bold</b>"},
		"<I>Capitals</I> <U>too</U>":              {"<i>Capitals</i> <u>too</u>"},
		`<font color="#ff0000">Red</font> words`:  {"Red words"},
		"<font face='Arial' size=12>Sized</font>": {"Sized"},
		"One<br>two<BR/>three":                    {"One", "two", "three"},
		`{\an8}At the top`:                        {"At the top"},
		`{\an8}{\i1}Both{\i0}`:                    {"Both"},
		"{not an instruction}":                    {"{not an instruction}"},
		`{\never closed`:                          {`{\never closed`},
		"Tom & Jerry":                             {"Tom &amp; Jerry"},
		"&amp; as some files have it":             {"&amp; as some files have it"},
		// Characters by their names, as web pages write them: they were shown
		// as they stand there, "&amp;" and all.
		"Tom &amp; Jerry&nbsp;&copy; 1 &lt; 2":                       {"Tom &amp; Jerry\u00a0© 1 &lt; 2"},
		"&quot;It&#39;s&quot;, &#x201C;caf&eacute;&#8221;":           {"\"It's\", “café”"},
		"&lt;i&gt;not slanted&lt;/i&gt;":                             {"&lt;i&gt;not slanted&lt;/i&gt;"},
		"00:00:01.000 --&gt; 00:00:09.000":                           {"00:00:01.000 --&gt; 00:00:09.000"},
		"&amp;lt; is how to write one":                               {"&amp;lt; is how to write one"},
		"{&#92;an8} is not an instruction":                           {`{\an8} is not an instruction`},
		"one&#10;&#13;&#10;two&nbsp;":                                {"one", "two"},
		"&nbsp;":                                                     nil,
		"Q&A; B&B, R&D & so on;":                                     {"Q&amp;A; B&amp;B, R&amp;D &amp; so on;"},
		"&copyright; &nosuch; &#; &; &#x; &#xD800; &amp &lt":         {"&amp;copyright; &amp;nosuch; &amp;#; &amp;; &amp;#x; &amp;#xD800; &amp;amp &amp;lt"},
		"&a name far too long to be one of these is not looked for;": {"&amp;a name far too long to be one of these is not looked for;"},
		"1 < 2 and 3 > 2":                                            {"1 &lt; 2 and 3 &gt; 2"},
		"I <3 you":                                                   {"I &lt;3 you"},
		"a<b":                                                        {"a&lt;b"},
		"<< Earlier":                                                 {"&lt;&lt; Earlier"},
		"<not closed\nbefore the line ends>":                         {"&lt;not closed", "before the line ends&gt;"},
		"00:00:01.000 --> 00:00:09.000":                              {"00:00:01.000 --&gt; 00:00:09.000"},
		"<v Mallory>a voice of WebVTT's":                             {"a voice of WebVTT's"},
		"<c.loud>a class of WebVTT's</c>":                            {"&lt;c.loud&gt;a class of WebVTT's"},
		"<00:00:05.000>a time of WebVTT's":                           {"&lt;00:00:05.000&gt;a time of WebVTT's"},
		"</>":                                                        {"&lt;/&gt;"},
		"<>":                                                         {"&lt;&gt;"},
		"Blåbær, 日本語 ♪":                                              {"Blåbær, 日本語 ♪"},
		"caf\xe9 \x96 na\xefve":                                      {"café – naïve"},
		"":                                                           nil,
		" \n\r\n":                                                    nil,
		`{\an8}`:                                                     nil,
		"<font size=3></font>":                                       nil,
	} {
		if got := srtLines([]byte(words)); !reflect.DeepEqual(got, want) {
			t.Errorf("%q became %q, want %q", words, got, want)
		}
	}
	// A caption of a WebVTT track begins with two lines that are not its
	// words, and its words are WebVTT as they stand.
	for words, want := range map[string][]string{
		"\n\nJust words": {"Just words"},
		"cue-7\nline:10% align:left\nNamed, placed": {"Named, placed"},
		"\n\n<v Fred>A voice</v> & <i>more</i>":     {"<v Fred>A voice</v> & <i>more</i>"},
		"\n\nTwo\n\nlines":                          {"Two", "lines"},
		"\n\nAn arrow --> in the words":             {"An arrow --&gt; in the words"},
		"\n\ncaf\xe9":                               {"café"},
		"\n\n":                                      nil,
		"no two lines in front":                     {"no two lines in front"},
		"":                                          nil,
	} {
		if got := vttLines([]byte(words)); !reflect.DeepEqual(got, want) {
			t.Errorf("%q of a WebVTT track became %q, want %q", words, got, want)
		}
	}
}

// What is written for a text track comes from ffmpeg's copy of it, caption
// by caption. Nothing a caption holds can break the file: empty lines, a
// line that looks like the next caption's times, text in the old encoding.
// The first caption is the earliest, wherever it stands; a caption with no
// time to be shown in, or with nothing to show, is not written.
func TestWritingATextTrack(t *testing.T) {
	dir := t.TempDir()
	copyOf := func(codec string, captions ...textCaption) string {
		path := filepath.Join(dir, "t0.mks")
		if err := os.WriteFile(path, textMKS(codec, captions...), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	to := filepath.Join(dir, "t0.vtt")
	made, err := writeText(copyOf("S_TEXT/UTF8",
		textCaption{5000, 1500, "Later in the film,\n\n2\n00:00:09,000 --> 00:00:10,000\nstill the same caption"},
		textCaption{36000000, 2000, "Ten hours in"},
		textCaption{1000, 800, "Bl\xe5b\xe6r <i>first</i>"},
		textCaption{3000, 500, " \n "},
		textCaption{3000, 500, "At the same moment"},
	), to)
	want := "WEBVTT\n" +
		"\n00:00:05.000 --> 00:00:06.500\nLater in the film,\n2\n00:00:09,000 --&gt; 00:00:10,000\nstill the same caption\n" +
		"\n10:00:00.000 --> 10:00:02.000\nTen hours in\n" +
		"\n00:00:01.000 --> 00:00:01.800\nBlåbær <i>first</i>\n" +
		"\n00:00:03.000 --> 00:00:03.500\nAt the same moment\n"
	got := string(mustRead(t, to))
	if err != nil || made.FirstMs != 1000 || made.size != int64(len(want)) || made.lost != 0 || got != want {
		t.Errorf("%+v, %v:\n%q\nwant\n%q", made, err, got, want)
	}

	// A WebVTT track is copied out with two lines in front of each
	// caption's words.
	made, err = writeText(copyOf("D_WEBVTT/SUBTITLES", textCaption{700, 300, "\n\n<v Fred>Hello</v>"}, textCaption{2000, 1000, "id\nline:0\nSecond"}), to)
	want = "WEBVTT\n\n00:00:00.700 --> 00:00:01.000\n<v Fred>Hello</v>\n\n00:00:02.000 --> 00:00:03.000\nSecond\n"
	if got := string(mustRead(t, to)); err != nil || made.FirstMs != 700 || got != want {
		t.Errorf("a WebVTT track: %+v, %v:\n%q\nwant\n%q", made, err, got, want)
	}

	// A track without captions is a file with a heading and nothing else.
	made, err = writeText(copyOf("S_TEXT/UTF8"), to)
	if got := string(mustRead(t, to)); err != nil || made.FirstMs != -1 || made.size != 7 || got != "WEBVTT\n" {
		t.Errorf("a track without captions: %+v, %v: %q", made, err, got)
	}

	// Some programs end each caption with a zero byte. That does not make it
	// text of two bytes a letter, which has zeros all through it.
	made, err = writeText(copyOf("S_TEXT/UTF8", textCaption{1000, 500, "Hello\x00"}, textCaption{2000, 500, "H\x00e\x00l\x00l\x00o\x00"}, textCaption{3000, 500, "\x00H\x00i"}, textCaption{4000, 500, "\x00"}), to)
	want = "WEBVTT\n\n00:00:01.000 --> 00:00:01.500\nHello\n\n00:00:02.000 --> 00:00:02.500\nHello\n\n00:00:03.000 --> 00:00:03.500\nHi\n"
	if got := string(mustRead(t, to)); err != nil || got != want {
		t.Errorf("captions with zeros: %+v, %v:\n%q", made, err, got)
	}

	// A copy that is something other than text is not written out as text,
	// whether there is anything in it or not.
	for _, captions := range [][]textCaption{{{1000, 800, "PG..."}}, nil} {
		if _, err := writeText(copyOf("S_HDMV/PGS", captions...), to); !errors.Is(err, errNotUsable) {
			t.Errorf("a copy of a picture track with %d captions: %v", len(captions), err)
		}
	}
	// Nor is one that holds more than any film has words.
	much := textCaption{1000, 800, strings.Repeat("words ", 1<<20)}
	if _, err := writeText(copyOf("S_TEXT/UTF8", much, much, much, much, much, much), to); !errors.Is(err, errNotUsable) {
		t.Errorf("a copy of %d MB: %v", 6*len(much.words)>>20, err)
	}
	if _, err := writeText(filepath.Join(dir, "never written.mks"), to); !errors.Is(err, os.ErrNotExist) || !errors.Is(err, errNotWhole) {
		t.Errorf("a copy that is not there: %v", err)
	}
}

// A caption that does not say how long it stays, or says that it is no time
// at all, was dropped by ffmpeg without a word. It is shown until the next
// one comes, wherever in the track that stands, and for five seconds at the
// most. One that comes at the same moment is not the next.
func TestACaptionThatDoesNotSayHowLongItStays(t *testing.T) {
	dir := t.TempDir()
	to := filepath.Join(dir, "t0.vtt")
	made, err := writeText(written(t, "t0.mks", textMKS("S_TEXT/UTF8",
		textCaption{20000, 0, "The last"},
		textCaption{2000, 0, "Until the next"},
		textCaption{2000, 0, "Beside it"},
		textCaption{4500, 1000, "The next"},
		textCaption{6000, 0, "Five seconds"},
	)), to)
	want := "WEBVTT\n" +
		"\n00:00:20.000 --> 00:00:25.000\nThe last\n" +
		"\n00:00:02.000 --> 00:00:04.500\nUntil the next\n" +
		"\n00:00:02.000 --> 00:00:04.500\nBeside it\n" +
		"\n00:00:04.500 --> 00:00:05.500\nThe next\n" +
		"\n00:00:06.000 --> 00:00:11.000\nFive seconds\n"
	if got := string(mustRead(t, to)); err != nil || made.FirstMs != 2000 || made.lost != 0 || got != want {
		t.Errorf("%+v, %v:\n%q\nwant\n%q", made, err, got, want)
	}
}

// ffmpeg's copy must be whole: cut anywhere, with a byte too many, or with
// a caption that says it is longer than the group it is in, it is refused,
// and never taken for a shorter track.
func TestACopyOfATextTrackCutShortIsNoticed(t *testing.T) {
	read := func(b []byte) (codec string, list []textCaption, err error) {
		about, err := readCopy(bytes.NewReader(b), int64(len(b)), func(_ *mksAbout, c caption) error {
			if !bytes.Equal(b[c.at:c.at+int64(len(c.data))], c.data) {
				t.Errorf("the caption %q is said to begin at byte %d, where there is something else", c.data, c.at)
			}
			list = append(list, textCaption{c.startMs, c.lengthMs, string(c.data)})
			return nil
		})
		return about.codec, list, err
	}
	want := []textCaption{{1000, 800, "One"}, {2000, 800, "Two"}, {3000, 0, "Three"}}
	whole := textMKS("S_TEXT/UTF8", want...)
	codec, list, err := read(whole)
	if err != nil || codec != "S_TEXT/UTF8" || !reflect.DeepEqual(list, want) {
		t.Fatalf("the whole copy: %q, %+v, %v", codec, list, err)
	}
	for cut := 0; cut < len(whole); cut++ {
		if _, list, err := read(whole[:cut]); !errors.Is(err, errNotWhole) {
			t.Fatalf("cut after %d of %d bytes: %v, %d captions", cut, len(whole), err, len(list))
		}
	}
	if _, _, err := read(append(append([]byte{}, whole...), 0)); !errors.Is(err, errNotWhole) {
		t.Errorf("with a byte too many: %v", err)
	}
	// The last caption's words are said to be one byte longer than they
	// are, which is one more than its group has room for. (The length is
	// the last of the eight bytes in front of the words' block.)
	at := bytes.LastIndex(whole, []byte{0x81, 0, 0, 0, 'T', 'h', 'r', 'e', 'e'})
	spoiled := append([]byte{}, whole...)
	spoiled[at-1]++
	if _, _, err := read(spoiled); at < 8 || !errors.Is(err, errNotWhole) {
		t.Errorf("a caption that overruns its group: %v", err)
	}
	// A caption that is whole, and after it something that is not: in the
	// caption's own group (its length, of which three bytes are missing), or
	// in the cluster (another group, which would go on beyond its end).
	block := element(idBlock, []byte{0x81, 0, 0, 0}, []byte("Four"))
	copyWith := func(cluster []byte) []byte {
		return append(element(idEBML, element(0x4282, []byte("matroska"))),
			element(idSegment, element(idTracks, element(idTrackEntry, element(idCodecID, []byte("S_TEXT/UTF8")))), element(idCluster, cluster))...)
	}
	if _, list, err := read(copyWith(element(idBlockGroup, block))); err != nil || len(list) != 1 {
		t.Fatalf("one caption: %+v, %v", list, err)
	}
	if _, _, err := read(copyWith(element(idBlockGroup, block, []byte{idBlockLength, 0x84, 1}))); !errors.Is(err, errNotWhole) {
		t.Errorf("a group that is not whole: %v", err)
	}
	if _, _, err := read(copyWith(append(element(idBlockGroup, block), idBlockGroup, 0x90, 0))); !errors.Is(err, errNotWhole) {
		t.Errorf("a cluster that is not whole: %v", err)
	}
	// Damaged anywhere, it is read without stumbling, whatever comes of it.
	for at := 0; at < len(whole); at++ {
		spoiled := append([]byte{}, whole...)
		spoiled[at] ^= 0xFF
		readCopy(bytes.NewReader(spoiled), int64(len(spoiled)), func(*mksAbout, caption) error { return nil })
	}
	// An element larger than any that a subtitle track has is not read into
	// memory: this one says it is, and is, but the reader here fails the
	// test if it is asked for it.
	head := element(idEBML, element(0x4282, []byte("matroska")))
	big := int64(maxElement) + 1
	head = append(head, 0x18, 0x53, 0x80, 0x67, 0x01, 0, 0, 0)
	head = binary.BigEndian.AppendUint32(head, uint32(big+12))
	head = append(head, 0x1F, 0x43, 0xB6, 0x75, 0x01, 0, 0, 0)
	head = binary.BigEndian.AppendUint32(head, uint32(big))
	if _, err := readCopy(onlyTheHead{t, head}, int64(len(head))+big, nil); !errors.Is(err, errNotUsable) {
		t.Errorf("an element of %d bytes: %v", big, err)
	}
}

// onlyTheHead is a file of which only the beginning may be read.
type onlyTheHead struct {
	t *testing.T
	b []byte
}

func (o onlyTheHead) ReadAt(p []byte, off int64) (int, error) {
	if len(p) > 1<<16 {
		o.t.Errorf("%d bytes were asked for at once", len(p))
	}
	return bytes.NewReader(o.b).ReadAt(p, off)
}

// The text track of an MP4 file is copied out as two plain files: its
// captions one after the other, and a list of when each is shown.
//
// A caption is the length of its words, the words, and perhaps a few boxes
// about how they are to look. ffmpeg dropped each one whose words are not
// in today's encoding, and gave up on the film when they were too many.
func TestWritingTheTextTrackOfAnMP4(t *testing.T) {
	words := func(s string, boxes ...string) string {
		return string([]byte{byte(len(s) >> 8), byte(len(s))}) + s + strings.Join(boxes, "")
	}
	box := func(name, content string) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(8+len(content)))) + name + content
	}
	// Which characters, a font's number, the marks, a size and a colour.
	mark := func(from, to, marks byte) string {
		return string([]byte{0, from, 0, to, 0, 1, marks, 18, 255, 255, 255, 255})
	}
	type sample struct {
		at, length int64 // in thousandths
		data       string
	}
	files := func(samples ...sample) (raw, list []byte) {
		list = []byte("#extradata 0:       43, 0x8a6e0f0e\n#tb 0: 1/1000000\n#media_type 0: subtitle\n#codec_id 0: mov_text\n")
		for i, s := range samples {
			raw = append(raw, s.data...)
			at := fmt.Sprintf("%10d", s.at*1000)
			if s.at < 0 {
				at = "NOPTS"
			}
			list = fmt.Appendf(list, "0, %10d, %s, %8d, %8d, 0x1c9a1735\n", i, at, s.length*1000, len(s.data))
		}
		return raw, list
	}
	raw, list := files(
		sample{0, 1000, words("")}, // no caption for a second
		sample{1000, 1500, words("Plain words\nin two lines")},
		sample{2500, 500, words("Bl\xe5b\xe6r")},               // the old Western European encoding
		sample{3000, 500, words("\xfe\xff\x00H\x00i\x26\x6a")}, // two bytes a letter, with its mark
		sample{3500, 500, words("One, two & three", box("hclr", "\x00\x01\x00\x02\xff\x00\x00\xff"), box("styl", "\x00\x03"+mark(0, 3, 2)+mark(5, 8, 3)+mark(11, 16, 4)))},
		sample{4000, 0, words("Until the next")},
		sample{7000, 500, words("Not all of it is here")[:12]},
		sample{-1, 500, words("Nobody knows when")},
		sample{8000, 500, "\x00"},
		sample{8500, 500, words("Blåbær", box("styl", "\x00\x02"+mark(2, 4, 2)+mark(4, 90, 1)))}, // letters are counted, not bytes; the second mark goes past the end
		sample{9000, 500, words("A <i>tag</i> typed out")},
		sample{9500, 500, words("")},
		sample{10000, 500, strings.Repeat("\x00", 20)},                 // an empty place in the film's file
		sample{10500, 500, words("The same from\x00\x00\x00\x00\x00")}, // one that begins inside a caption
		sample{11000, 500, words("Ended\x00")},                         // as some programs do
	)
	to := filepath.Join(t.TempDir(), "t0.vtt")
	made, err := writeMovText(written(t, "t0.raw", raw), written(t, "t0.txt", list), to)
	want := "WEBVTT\n" +
		"\n00:00:01.000 --> 00:00:02.500\nPlain words\nin two lines\n" +
		"\n00:00:02.500 --> 00:00:03.000\nBlåbær\n" +
		"\n00:00:03.000 --> 00:00:03.500\nHi♪\n" +
		"\n00:00:03.500 --> 00:00:04.000\n<i>One</i>, <b><i>two</i></b> &amp; <u>three</u>\n" +
		"\n00:00:04.000 --> 00:00:07.000\nUntil the next\n" +
		"\n00:00:07.000 --> 00:00:07.500\nNot all of\n" +
		"\n00:00:08.500 --> 00:00:09.000\nBl<i>åb</i>ær\n" +
		"\n00:00:09.000 --> 00:00:09.500\nA <i>tag</i> typed out\n" +
		"\n00:00:10.500 --> 00:00:11.000\nThe same from\n" +
		"\n00:00:11.000 --> 00:00:11.500\nEnded\n"
	got := string(mustRead(t, to))
	// Five are lost: two in part, one with no time, one with nothing in it,
	// not even that it is nothing, and one that is all zeros.
	if err != nil || got != want || made.FirstMs != 1000 || made.size != int64(len(want)) || made.lost != 5 {
		t.Errorf("%+v, %v:\n%q\nwant\n%q", made, err, got, want)
	}

	// The two must agree on how much there is. Cut anywhere, one or the
	// other is refused, and never taken for a shorter track.
	refused := func(raw, list []byte) error {
		return readRaw(bytes.NewReader(raw), int64(len(raw)), bytes.NewReader(list), func(caption) error { return nil })
	}
	if err := refused(raw, list); err != nil {
		t.Fatalf("both whole: %v", err)
	}
	for cut := 0; cut < len(raw); cut++ {
		if err := refused(raw[:cut], list); !errors.Is(err, errNotWhole) {
			t.Fatalf("the captions cut after %d of %d bytes: %v", cut, len(raw), err)
		}
	}
	if err := refused(append(raw, 0), list); !errors.Is(err, errNotWhole) {
		t.Errorf("the captions with a byte too many: %v", err)
	}
	for cut := 0; cut < len(list); cut++ {
		if err := refused(raw, list[:cut]); !errors.Is(err, errNotWhole) {
			t.Fatalf("the list cut after %d of %d bytes: %v\n%s", cut, len(list), err, list[:cut])
		}
	}
	// A track without captions is whole if the list has its beginning.
	none, only := files()
	if made, err := writeMovText(written(t, "t0.raw", none), written(t, "t0.txt", only), to); err != nil || made.FirstMs != -1 || string(mustRead(t, to)) != "WEBVTT\n" {
		t.Errorf("a track without captions: %+v, %v", made, err)
	}
	if err := refused(nil, nil); !errors.Is(err, errNotWhole) {
		t.Errorf("two empty files: %v", err)
	}
	for _, gone := range [][2]string{{"no such file", written(t, "t0.txt", list)}, {written(t, "t0.raw", raw), "no such file"}} {
		if _, err := writeMovText(gone[0], gone[1], to); !errors.Is(err, errNotWhole) {
			t.Errorf("one of the two missing: %v", err)
		}
	}
	// No nonsense in a caption makes it stumble.
	for _, data := range []string{"", "\x00", "\xff\xff", "\x00\x01", "\x00\x00\x00\x00\x00\x00", "\x00\x01a\x00\x00\x00\x08styl", "\x00\x01a\x00\x00\x00\x09styl\x00", "\x00\x01a\xff\xff\xff\xffstyl\x00\x01"} {
		movLines([]byte(data))
	}
}
