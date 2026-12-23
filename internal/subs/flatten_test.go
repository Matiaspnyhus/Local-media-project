package subs

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// A script with nothing but lines, for tests that are about the lines.
// (Scripts turn up like this: the headings are not needed to read them.)
func lines(l ...string) []byte {
	return []byte(strings.Join(l, "\n") + "\n")
}

// said is a line of speech from 1 to 2 seconds with the given text.
func said(text string) string {
	return "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,," + text
}

func cue(start, end int64, text string, role Role) Cue {
	return Cue{StartMs: start, EndMs: end, Text: text, Role: role}
}

// The script the test films carry: the spoken line keeps its words and its
// comma and loses its instruction; the sign is a sign; the drawing and the
// maker's note are gone.
func TestFlattenKeepsTheWordsAndNothingElse(t *testing.T) {
	want := []Cue{cue(1000, 2500, "Hello, world", Speech), cue(3000, 4000, "Bakery", Sign)}
	if got := Flatten([]byte(script)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	wantVTT := "WEBVTT\n\n00:00:01.000 --> 00:00:02.500\nHello, world\n\n00:00:03.000 --> 00:00:04.000\nBakery\n"
	if got := string(WebVTT(Flatten([]byte(script)))); got != wantVTT {
		t.Errorf("as WebVTT:\n%q\nwant\n%q", got, wantVTT)
	}
}

func TestFlattenTakesOutEveryInstruction(t *testing.T) {
	for text, want := range map[string]string{
		`{\an8}At the top`:                                      "At the top",
		`{\pos(320,40)}Pinned`:                                  "Pinned",
		`{\fad(200,200)}Fading`:                                 "Fading",
		`{\b1}Bold{\b0} and {\c&HFF00FF&}coloured`:              "Bold and coloured",
		`{\t(0,500,\fs40\frz30)}Growing`:                        "Growing",
		`{\an8\bord2\blur0.6\fscx110}Several {\i1}at{\i0} once`: "Several at once",
		`{\clip(m 0 0 l 100 0 100 100)}Cut to a shape`:          "Cut to a shape",
		`{a note by the maker}Shown`:                            "Shown",
		`{\k20}Ka{\k35}ra{\kf40}o{\ko10}ke`:                     "Karaoke",
		`{\pbo10}Lowered, not drawn`:                            "Lowered, not drawn",
		// Line breaks, of both sorts, and the space lines are not broken at.
		`One\NTwo`:         "One\nTwo",
		`One\nTwo`:         "One\nTwo",
		`One\N\N  \NTwo\N`: "One\nTwo",
		`{\an8}One \N Two`: "One\nTwo",
		`Half\hspace`:      "Half space",
		// Braces that are not instructions.
		`Look {here`:       "Look {here",
		`Curly \{braces\}`: "Curly {braces}",
		`A } alone`:        "A } alone",
		// Commas are part of the text, however many.
		`Yes, no, maybe, {\i1}so{\i0}`: "Yes, no, maybe, so",
		"Tab\there":                    "Tab here",
	} {
		got := Flatten(lines(said(text)))
		if len(got) != 1 || got[0].Text != want || got[0].StartMs != 1000 || got[0].EndMs != 2000 {
			t.Errorf("%q became %+v, want %q", text, got, want)
		}
	}
}

// ffmpeg's own conversion shows a drawing's pen movements as a caption.
// Here a drawing is nothing: whatever stands between the instruction that
// begins one and the one that ends it is left out.
func TestFlattenLeavesDrawingsOut(t *testing.T) {
	for text, want := range map[string]string{
		`{\p1}m 0 0 l 800 0 800 450 0 450{\p0}`:                              "",
		`{\an7\pos(0,0)\bord0\p1\c&H000000&}m 0 0 l 1920 0 1920 1080 0 1080`: "",
		`{\p4}m 0 0 b 10 10 20 20 30 30{\p0}`:                                "",
		`{\p1}m 0 0 l 5 5\N l 9 9{\p0}`:                                      "",
		`{\p1}m 0 0 l 5 5{\p0}Label`:                                         "Label",
		`Before {\p1}m 0 0 l 5 5{\p0} after`:                                 "Before after",
		`{\p1}m 0 0 l 5 5{\p0}One{\p1}m 1 1{\p0}\NTwo`:                       "One\nTwo",
		`{\p0}Never a drawing`:                                               "Never a drawing",
	} {
		got := Flatten(lines(said(text)))
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("%q should leave nothing, left %+v", text, got)
		case want != "" && (len(got) != 1 || got[0].Text != want):
			t.Errorf("%q became %+v, want %q", text, got, want)
		}
		if vtt := string(WebVTT(got)); strings.Contains(vtt, "m 0 0") || strings.Contains(vtt, "l 5 5") {
			t.Errorf("%q: pen movements in the captions:\n%s", text, vtt)
		}
	}
}

// A sign that follows the film's picture is written once for every frame,
// each a little further along. It is one caption, not fifty; so is a line
// written twice at once to give it a border. The same words again after a
// pause are said again.
func TestFlattenShowsRepeatedWordsOnce(t *testing.T) {
	var moving []string
	for i := 0; i < 50; i++ {
		// 25 frames a second: each line lasts one frame.
		from, to := 10000+i*40, 10000+(i+1)*40
		moving = append(moving, fmt.Sprintf(`Dialogue: 0,0:00:%02d.%02d,0:00:%02d.%02d,Default,,0,0,0,,{\pos(%d,200)\frz%d}Shop`,
			from/1000, from%1000/10, to/1000, to%1000/10, 100+3*i, i))
	}
	got := Flatten(lines(moving...))
	if want := []Cue{cue(10000, 12000, "Shop", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("a sign written for each of 50 frames: %d captions %+v", len(got), got)
	}
	// With a frame missing here and there (rounding leaves such gaps), and
	// with its frames out of order in the script.
	gappy := append(append([]string{}, moving[30:]...), moving[:29]...)
	if got := Flatten(lines(gappy...)); !reflect.DeepEqual(got, []Cue{cue(10000, 12000, "Shop", Sign)}) {
		t.Errorf("the same with a frame missing and out of order: %+v", got)
	}
	// Two layers of one line, and a song line shown while its translation
	// is: the first is one caption, the second stays two.
	got = Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,{\bord4}Outlined`,
		`Dialogue: 1,0:00:01.00,0:00:03.00,Default,,0,0,0,,{\bord0}Outlined`,
		`Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Not the same words`,
	))
	if want := []Cue{cue(1000, 3000, "Outlined", Speech), cue(1000, 3000, "Not the same words", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("a line in two layers: %+v", got)
	}
	// Said twice, half a second apart: two captions.
	got = Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,No!`,
		`Dialogue: 0,0:00:02.50,0:00:03.00,Default,,0,0,0,,No!`,
		`Dialogue: 0,0:00:03.05,0:00:04.00,Default,,0,0,0,,No!`,
	))
	if want := []Cue{cue(1000, 2000, "No!", Speech), cue(2500, 4000, "No!", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the same words after a pause: %+v", got)
	}
	// Lines that overlap only in part are joined over all of their time.
	got = Flatten(lines(
		`Dialogue: 0,0:00:05.00,0:00:07.00,Default,,0,0,0,,Long`,
		`Dialogue: 0,0:00:01.00,0:00:06.00,Default,,0,0,0,,Long`,
		`Dialogue: 0,0:00:02.00,0:00:03.00,Default,,0,0,0,,Long`,
	))
	if want := []Cue{cue(1000, 7000, "Long", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("overlapping lines with the same words: %+v", got)
	}
}

// A heavily styled script is long: here, two hundred signs that each move
// for a hundred frames, among two thousand spoken lines. Every sign is one
// caption and every spoken line is kept.
func TestFlattenOfALongScript(t *testing.T) {
	var all []string
	for sign := 0; sign < 200; sign++ {
		for frame := 0; frame < 100; frame++ {
			from := sign*10000 + frame*40
			all = append(all, fmt.Sprintf(`Dialogue: 0,%d:%02d:%02d.%02d,%d:%02d:%02d.%02d,Signs,,0,0,0,,{\pos(%d,%d)}Sign number %d`,
				from/3600000, from/60000%60, from/1000%60, from%1000/10, (from+40)/3600000, (from+40)/60000%60, (from+40)/1000%60, (from+40)%1000/10, frame, sign, sign))
		}
	}
	for line := 0; line < 2000; line++ {
		from := line * 1000
		all = append(all, fmt.Sprintf(`Dialogue: 0,%d:%02d:%02d.00,%d:%02d:%02d.90,Default,,0,0,0,,Spoken line %d`,
			from/3600000, from/60000%60, from/1000%60, from/3600000, from/60000%60, from/1000%60, line))
	}
	got := Flatten(lines(all...))
	signs, speech := 0, 0
	for i, c := range got {
		switch {
		case c.Role == Sign && c.EndMs-c.StartMs == 4000:
			signs++
		case c.Role == Speech && c.EndMs-c.StartMs == 900:
			speech++
		default:
			t.Fatalf("caption %d: %+v", i, c)
		}
		if i > 0 && c.StartMs < got[i-1].StartMs {
			t.Fatalf("caption %d begins at %d, after one that begins at %d", i, c.StartMs, got[i-1].StartMs)
		}
	}
	if signs != 200 || speech != 2000 {
		t.Errorf("%d signs and %d spoken lines from 200 and 2000", signs, speech)
	}
}

// Captions come out in the order they appear, whatever order the script
// has them in. Of those that appear together, speech is first (a player
// puts the first lowest), then signs, then songs, and within a sort the
// script's order stands.
func TestFlattenPutsOverlappingLinesInOrder(t *testing.T) {
	got := Flatten(lines(
		`Dialogue: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,Last`,
		`Dialogue: 0,0:00:01.00,0:00:04.00,Song,,0,0,0,,La la`,
		`Dialogue: 0,0:00:01.00,0:00:04.00,Sign,,0,0,0,,Exit`,
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Second speaker`,
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,A first speaker`,
		`Dialogue: 0,0:00:00.50,0:00:09.00,Sign,,0,0,0,,Already there`,
		`Dialogue: 0,0:00:01.50,0:00:02.00,Default,,0,0,0,,Interrupting`,
	))
	want := []Cue{
		cue(500, 9000, "Already there", Sign),
		cue(1000, 2000, "Second speaker", Speech),
		cue(1000, 2000, "A first speaker", Speech),
		cue(1000, 4000, "Exit", Sign),
		cue(1000, 4000, "La la", Song),
		cue(1500, 2000, "Interrupting", Speech),
		cue(5000, 6000, "Last", Speech),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order:\n got %+v\nwant %+v", got, want)
	}
}

// What a line is for is judged from its style's name and from the line
// itself. The names are the makers' own; these are the usual ones.
func TestFlattenTellsSignsAndSongsFromSpeech(t *testing.T) {
	for style, want := range map[string]Role{
		"Default": Speech, "Main": Speech, "Italics": Speech, "Alt": Speech, "Top": Speech, "Flashback": Speech, "Subtitle": Speech, "Overlap": Speech,
		// Characters, whose names happen to hold a short word.
		"Ed": Speech, "Edward": Speech, "EDWARD": Speech, "Opera": Speech, "Ted": Speech, "Pop": Speech, "Editor": Speech,
		"Sign": Sign, "Signs": Sign, "sign-top": Sign, "TS": Sign, "Title": Sign, "EpTitle": Sign, "TL Notes": Sign, "Credits": Sign, "Typesetting": Sign,
		"Song Title": Sign, "ED Credits": Sign, "*Sign": Sign,
		"OP": Song, "ED": Song, "OP2": Song, "ED-English": Song, "OP_Romaji": Song, "OPRomaji": Song, "EDEnglish": Song, "Song": Song,
		"Karaoke": Song, "Lyrics": Song, "Insert Song": Song, "Opening": Song, "kfx": Song, "Kara": Song, "ED Kanji": Song,
	} {
		got := Flatten(lines("Dialogue: 0,0:00:01.00,0:00:02.00," + style + ",,0,0,0,,Words"))
		if len(got) != 1 || got[0].Role != want {
			t.Errorf("a line in the style %q is taken for %v, want %v", style, got, want)
		}
	}
	// A character called Song or Ed speaking is speech: the speaker's name
	// is not gone by.
	for _, speaker := range []string{"Song", "Ed", "Sign", "OP"} {
		if got := Flatten(lines("Dialogue: 0,0:00:01.00,0:00:02.00,Default," + speaker + ",0,0,0,,Words")); len(got) != 1 || got[0].Role != Speech {
			t.Errorf("a line spoken by %q is taken for %v", speaker, got)
		}
	}
	// From the line itself, in a style that says nothing.
	for text, want := range map[string]Role{
		`{\pos(100,100)}Pinned to a place`:      Sign,
		`{\move(0,0,100,100)}Moving`:            Sign,
		`{\an8}Only moved to the top`:           Speech,
		`{\k20}With {\k30}karaoke {\k10}timing`: Song,
		`{\pos(10,10)\k20}Pinned {\k30}karaoke`: Song,
		`{\kf50}Sweeping`:                       Song,
		`{\K50}Old sweeping`:                    Song,
		`{\ko50}Outlined`:                       Song,
	} {
		if got := Flatten(lines(said(text))); len(got) != 1 || got[0].Role != want {
			t.Errorf("%q is taken for %v, want %v", text, got, want)
		}
	}
	// And from the effect field, where a karaoke program leaves its mark.
	for effect, want := range map[string]Role{"fx": Song, "Karaoke": Song, "": Speech, "Scroll up;10;20;30": Speech} {
		if got := Flatten(lines("Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0," + effect + ",Words")); len(got) != 1 || got[0].Role != want {
			t.Errorf("a line with effect %q is taken for %v, want %v", effect, got, want)
		}
	}
	if Speech.String() != "speech" || Sign.String() != "sign" || Song.String() != "song" {
		t.Error("the roles' names")
	}
}

// What real files hold.
func TestFlattenCopesWithWhatFilesHold(t *testing.T) {
	want := []Cue{cue(1000, 2500, "Hello, world", Speech), cue(3000, 4000, "Bakery", Sign)}
	crlf := strings.ReplaceAll(script, "\n", "\r\n")
	utf16le := func(s string, big bool) []byte {
		out := []byte{0xFF, 0xFE}
		if big {
			out = []byte{0xFE, 0xFF}
		}
		for _, u := range utf16.Encode([]rune(s)) {
			if big {
				out = append(out, byte(u>>8), byte(u))
			} else {
				out = append(out, byte(u), byte(u>>8))
			}
		}
		return out
	}
	for name, raw := range map[string][]byte{
		"a marker at the start (UTF-8)":  append([]byte{0xEF, 0xBB, 0xBF}, script...),
		"Windows line ends":              []byte(crlf),
		"old Mac line ends":              []byte(strings.ReplaceAll(script, "\n", "\r")),
		"a marker and Windows line ends": append([]byte{0xEF, 0xBB, 0xBF}, crlf...),
		"UTF-16, little end first":       utf16le(crlf, false),
		"UTF-16, big end first":          utf16le(script, true),
		"no final line end":              []byte(strings.TrimRight(script, "\n")),
		"indented lines":                 []byte(strings.ReplaceAll(script, "\nDialogue:", "\n  Dialogue:")),
	} {
		if got := Flatten(raw); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}

	// Sections missing: no headings at all, no list of fields, lines only.
	// And in whatever case the words are written.
	got := Flatten(lines(
		"; made by hand",
		`dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,No headings, {\i1}no{\i0} list of fields`,
		`DIALOGUE:0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Close up`,
		`Comment: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,not shown`,
	))
	if want := []Cue{cue(1000, 2000, "No headings, no list of fields", Speech), cue(3000, 4000, "Close up", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("without headings: %+v", got)
	}

	// A script that lists its fields in an order of its own: the text is
	// what is left after the others, commas and all.
	got = Flatten(lines(
		"[Events]",
		"Format: Start, End, Style, Text",
		`Dialogue: 0:00:01.00,0:00:02.00,Sign,Short, but whole, {\b1}line`,
		"Format: Name, Fontname, Fontsize", // a styles line gone astray changes nothing
		`Dialogue: 0:00:03.00,0:00:04.00,Default,Still read`,
	))
	if want := []Cue{cue(1000, 2000, "Short, but whole, line", Sign), cue(3000, 4000, "Still read", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("with its own order of fields: %+v", got)
	}

	// Times past an hour, and far past it.
	got = Flatten(lines(
		`Dialogue: 0,1:02:03.45,1:02:05.00,Default,,0,0,0,,An hour in`,
		`Dialogue: 0,12:00:00.00,12:00:01.50,Default,,0,0,0,,Half a day in`,
		`Dialogue: 0,0:59:59.99,1:00:00.01,Default,,0,0,0,,Across the hour`,
	))
	want = []Cue{cue(3599990, 3600010, "Across the hour", Speech), cue(3723450, 3725000, "An hour in", Speech), cue(43200000, 43201500, "Half a day in", Speech)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("times past an hour: %+v", got)
	}
	if vtt := string(WebVTT(got)); !strings.Contains(vtt, "00:59:59.990 --> 01:00:00.010\n") || !strings.Contains(vtt, "01:02:03.450 --> 01:02:05.000\n") || !strings.Contains(vtt, "12:00:00.000 --> 12:00:01.500\n") {
		t.Errorf("times past an hour as WebVTT:\n%s", vtt)
	}

	// The old form (SSA, "v4"): other headings, a first field called
	// Marked, and a star before the style's name.
	got = Flatten(lines(
		"[Script Info]",
		"; This is a Sub Station Alpha v4 script.",
		"ScriptType: v4.00",
		"",
		"[V4 Styles]",
		"Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, TertiaryColour, BackColour, Bold, Italic, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, AlphaLevel, Encoding",
		"Style: Default,Arial,20,65535,65535,65535,-2147483640,-1,0,1,3,0,2,30,30,30,0,0",
		"",
		"[Events]",
		"Format: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
		`Dialogue: Marked=0,0:00:01.00,0:00:02.00,*Default,NTP,0000,0000,0000,,An old line, {\a6}with an old instruction`,
		`Dialogue: Marked=0,0:00:03.00,0:00:04.00,*Signs,NTP,0000,0000,0000,,Old sign`,
	))
	if want := []Cue{cue(1000, 2000, "An old line, with an old instruction", Speech), cue(3000, 4000, "Old sign", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the old form: %+v", got)
	}

	// Text in the old Western European encoding, which is not valid as
	// what is used today: "café", "Ærlig talt", "naïve – ok".
	got = Flatten(lines(
		"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,caf\xE9",
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,\xC6rlig talt",
		"Dialogue: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,na\xEFve \x96 ok",
	))
	if want := []Cue{cue(1000, 2000, "café", Speech), cue(3000, 4000, "Ærlig talt", Speech), cue(5000, 6000, "naïve – ok", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the old encoding: %+v", got)
	}
	// Both in one script, which is what putting two together can give. Each
	// line is read in its own, also where one has a good letter for every
	// stray byte: there the rest of the script decides.
	got = Flatten(lines(
		"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Bl\xE5b\xE6r og fl\xF8te",
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Blåbær ♪",
		"Dialogue: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,på fl\xF8te",
		"Dialogue: 0,0:00:07.00,0:00:08.00,Default,,0,0,0,,Grøt på bålet",
	))
	if want := []Cue{cue(1000, 2000, "Blåbær og fløte", Speech), cue(3000, 4000, "Blåbær ♪", Speech), cue(5000, 6000, "på fløte", Speech), cue(7000, 8000, "Grøt på bålet", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("two encodings in one script: %+v", got)
	}
	if got := string(decodeText([]byte("p\xE5 blå fl\xF8te\np\xE5\nå \xE5"))); got != "på blÃ¥ fløte\npå\nÃ¥ å" {
		t.Errorf("a script that is mostly in the old encoding: %q", got)
	}
	// And the one used today is left alone.
	if got := Flatten(lines(said("Blåbærsyltetøy, 日本語"))); len(got) != 1 || got[0].Text != "Blåbærsyltetøy, 日本語" {
		t.Errorf("today's encoding: %+v", got)
	}

	// Lines that cannot be read are passed over, and the rest is read.
	got = Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0`, // no text field
		`Dialogue: 0,soon,later,Default,,0,0,0,,No times`,
		`Dialogue: 0,0:00:05.00,0:00:04.00,Default,,0,0,0,,Ends before it begins`,
		`Dialogue: 0,0:00:05.00,0:00:05.00,Default,,0,0,0,,No time at all`,
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\an8}`, // nothing to show
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,  \N `,
		`Dialogue`,
		`:`,
		`[Fonts]`,
		`fontname: arial_0.ttf`,
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,inside a font, by chance`,
		`[Events]`,
		`Dialogue: 0,0:00:07.00,0:00:08.00,Default,,0,0,0,,Still here`,
	))
	if want := []Cue{cue(7000, 8000, "Still here", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("after lines that cannot be read: %+v", got)
	}
	if got := Flatten(nil); len(got) != 0 {
		t.Errorf("nothing at all: %+v", got)
	}
	if got := string(WebVTT(nil)); got != "WEBVTT\n" {
		t.Errorf("no captions as WebVTT: %q", got)
	}
}

// WebVTT has instructions of its own, begun by "<" and "&", and an arrow
// that separates a caption's times. None may come out of a caption's
// words.
func TestWebVTTIsSafeForAnyWords(t *testing.T) {
	got := string(WebVTT([]Cue{
		cue(1000, 2000, "A < B & C > D", Speech),
		cue(2000, 3000, "00:00:01.000 --> 00:00:09.000", Speech),
		cue(3000, 4000, "<v Mallory>voice\n\n\n  second line  ", Speech),
		cue(-500, 700, "Began before zero", Speech),
		cue(-900, -100, "Over before zero", Speech),
		cue(5000, 5000, "No time", Speech),
		cue(6000, 7000, " \n ", Speech),
	}))
	want := "WEBVTT\n" +
		"\n00:00:01.000 --> 00:00:02.000\nA &lt; B &amp; C &gt; D\n" +
		"\n00:00:02.000 --> 00:00:03.000\n00:00:01.000 --&gt; 00:00:09.000\n" +
		"\n00:00:03.000 --> 00:00:04.000\n&lt;v Mallory&gt;voice\nsecond line\n" +
		"\n00:00:00.000 --> 00:00:00.700\nBegan before zero\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// The track as each converter writes it out of a film (one ends its lines
// the Windows way, the other does not) flattens to the same captions. And
// what this is for: ffmpeg's own conversion of the same file.
func TestFlattenOfAnExtractedTrack(t *testing.T) {
	tl := tools(t)
	dir, _, _ := extracted(t, tl, madeFilm(t, tl, "five"))
	raw, err := os.ReadFile(filepath.Join(dir, "s0.ass"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Cue{cue(1000, 2500, "Hello, world", Speech), cue(3000, 4000, "Bakery", Sign)}
	if got := Flatten(raw); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	theirs, err := exec.Command(tl.FFmpeg, "-hide_banner", "-nostdin", "-loglevel", "error", "-i", filepath.Join(dir, "s0.ass"), "-f", "webvtt", "pipe:1").Output()
	if err != nil {
		t.Fatalf("ffmpeg's own conversion: %v", err)
	}
	// Not a failure if a later ffmpeg stops doing it; then this note says so.
	t.Logf("ffmpeg's own conversion shows the drawing as a caption: %v; ends its lines the Windows way when taking the track out: %v",
		bytes.Contains(theirs, []byte("m 0 0 l 100 0")), bytes.Contains(raw, []byte("\r\n")))
}

// The programs that draw styled tracks read the number after "\p" as far
// as it is one and pay no heed to what follows it, so a drawing can begin
// in more ways than "{\p1}". These are such ways, and some that look like
// one and are not.
var drawings = map[string]bool{
	`{\p1}`:          true,
	`{\p2}`:          true,
	`{\p1.5}`:        true,
	`{\p 1}`:         true,
	"{\\p\t1}":       true,
	`{\ p1}`:         true,
	`{\p01}`:         true,
	`{\p1 mask}`:     true,
	`{\p1x}`:         true,
	`{\p1)}`:         true,
	`{\p(1)}`:        true,
	`{\p( 1 )}`:      true,
	`{\t(\p1)}`:      true,
	`{\p+2}`:         true,
	`{\p0\p1}`:       true,
	`{\p1\pos(0,0)}`: true,
	`{\p1\pbo0}`:     true,
	`{}`:             false,
	`{\p}`:           false,
	`{\p0}`:          false,
	`{\p1\p0}`:       false,
	`{\p1\p}`:        false,
	`{\p-1}`:         false,
	`{\p.9}`:         false,
	`{\p0.9}`:        false,
	`{\p0x1}`:        false,
	`{\P1}`:          false,
	`{\pause}`:       false,
	`{\pbo5}`:        false,
	`{\pos(0,0)}`:    false,
	`{p1}`:           false,
}

// None of them comes out as a caption, and nothing else is lost.
func TestFlattenKnowsADrawingHoweverItBegins(t *testing.T) {
	for how, is := range drawings {
		if got := Flatten(lines(said(how + `m 0 0 l 100 0 100 100 0 100`))); is && len(got) != 0 || !is && len(got) != 1 {
			t.Errorf("%s: %+v; a drawing: %v", how, got, is)
		}
	}
	for text, want := range map[string]string{
		`{\p1.5}m 0 0 l 10 10 20 20{\p0}`:      "",
		`{\p 1}m 0 0 l 10 10`:                  "",
		`{\p1 mask}m 0 0 l 10 10`:              "",
		`{\p1)}m 0 0 l 10 10`:                  "",
		`{\t(\p1)}m 0 0 l 10 10`:               "",
		`{\p+2}m 0 0 l 10 10`:                  "",
		`{\p1}m 0 0 l 10 10{\p 0 }Label`:       "Label",
		`{\p1}m 0 0{\p-1}after`:                "after", // less than nothing is nothing
		`{\p1}m 0 0{\p}after`:                  "after", // and so is no number at all
		`{\p1}m 0 0{\pause}after`:              "after",
		`{\p0.9}Words, not a drawing`:          "Words, not a drawing",
		`{\pos(10,10)}Placed, not drawn`:       "Placed, not drawn",
		`{\pbo-5}Lowered, not drawn`:           "Lowered, not drawn",
		`{\an8\p1\pos(5,5)}m 0 0 l 1 1{\p0}On`: "On",
	} {
		got := Flatten(lines(said(text)))
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("%s came out as %q", text, got[0].Text)
		case want != "" && (len(got) != 1 || got[0].Text != want):
			t.Errorf("%s became %+v, want %q", text, got, want)
		}
	}
	// A brace that is never closed is a brace, and what follows it is read
	// like any other text: its line breaks are line breaks.
	for text, want := range map[string]string{
		`text {\i1 never closed\Nsecond line`: "text {\\i1 never closed\nsecond line",
		`{ one\hbrace\Nand more`:              "{ one brace\nand more",
		`{ a note\Nby the maker {\b1}more`:    "more", // closed after all, further on
		`{\p1}m 0 0 l 5 5 {never closed`:      "",
	} {
		if got := Flatten(lines(said(text))); want == "" && len(got) != 0 || want != "" && (len(got) != 1 || got[0].Text != want) {
			t.Errorf("%s became %+v, want %q", text, got, want)
		}
	}
}

// The converter takes the same for a drawing.
func TestADrawingIsWhatTheConverterDrawsAsOne(t *testing.T) {
	tl := tools(t)
	canDraw(t, tl)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "fonts"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Each has a second of its own. The pen goes round a box in the corner.
	var hows, script []string
	for how := range drawings {
		script = append(script, fmt.Sprintf(`Dialogue: 0,0:00:%02d.00,0:00:%02d.00,Plain,,0,0,0,,{\an7\pos(0,0)}%sm 0 0 l 100 0 100 100 0 100`, len(hows), len(hows)+1, how))
		hows = append(hows, how)
	}
	plain := heading + "Style: Plain,Sans,20,&H00FFFFFF,&H00FFFFFF,&H00FFFFFF,&H00FFFFFF,0,0,0,0,100,100,0,0,1,0,0,2,10,10,10,1\n"
	if err := os.WriteFile(filepath.Join(dir, "s0.ass"), Script(append([]byte(plain+linesBegin), lines(script...)...)), 0o600); err != nil {
		t.Fatal(err)
	}
	const w, h = 384, 288
	cmd := exec.Command(tl.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", fmt.Sprintf("color=black:size=%dx%d:rate=1:duration=%d", w, h, len(hows)),
		"-vf", "setpts=PTS+0.5/TB,subtitles=f=s0.ass:fontsdir=fonts", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "gray", "pipe:1")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || len(out) != len(hows)*w*h {
		t.Fatalf("drawing: %v, %d bytes", err, len(out))
	}
	for i, how := range hows {
		picture := out[i*w*h : (i+1)*w*h]
		// The box is white all over, from the corner on, and nothing else is.
		white, across, down := 0, 0, 0
		for at, b := range picture {
			if b > 200 {
				white++
				if at < w {
					across++
				}
				if at%w == 0 {
					down++
				}
			}
		}
		if box := white > 0 && white == across*down; box != drawings[how] {
			t.Errorf("%s: a box is drawn: %v (%d white, %d across, %d down)", how, box, white, across, down)
		}
	}
}

// Words can be in a line and not be shown: made see-through until a later
// line, with the same words, shows them. A caption has only what is shown.
func TestFlattenLeavesOutWordsThatAreNotShown(t *testing.T) {
	got := Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,I...{\alpha&HFF&} love you.`,
		`Dialogue: 0,0:00:02.00,0:00:03.00,Default,,0,0,0,,I... love you.`,
	))
	if want := []Cue{cue(1000, 2000, "I...", Speech), cue(2000, 3000, "I... love you.", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("a line that is shown in two steps: %+v", got)
	}
	for text, want := range map[string]string{
		`{\alpha&HFF&}Not shown at all`:                      "",
		`{\alpha&HFF&}Hidden {\alpha&H00&}shown`:             "shown",
		`{\alpha&HFF&}Hidden {\alpha}shown`:                  "shown", // back to what the style says
		`{\alpha&HFF&}Hidden {\r}shown`:                      "shown", // the same, for everything
		`{\alpha&HFF&}Hidden {\rAlt}shown`:                   "shown",
		`{\alpha&Hff&}Hidden {\alpha&H80&}half shown`:        "half shown",
		`{\alphaFF}Hidden {\alpha&H00}shown`:                 "shown",
		`{\alpha&HFF&}Hidden\Nstill {\i1}hidden`:             "",
		`Shown {\alpha&HFF&}hidden {\alpha&H00&}shown again`: "Shown shown again",
		// Fading in and fading out: shown at some time, so shown.
		`{\alpha&HFF&\t(0,500,\alpha&H00&)}Fading in`:  "Fading in",
		`{\alpha&H00&\t(0,500,\alpha&HFF&)}Fading out`: "Fading out",
		`{\t(0,500,\alpha&HFF&)}Fading {\b1}out`:       "Fading out",
		// Only one of its parts made see-through: the rest of it shows.
		`{\1a&HFF&}An outline is still seen`: "An outline is still seen",
		`{\fad(200,200)}Faded at both ends`:  "Faded at both ends",
	} {
		got := Flatten(lines(said(text)))
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || got[0].Text != want) {
			t.Errorf("%s became %+v, want %q", text, got, want)
		}
	}
}

// A sign can be set one letter to a line, each letter at its own place, so
// that the letters can be coloured or moved one by one. Read plainly that
// is a pile of one-letter captions, all at once. Letters that stand
// together in the script, at the same time and in the same style, are one
// caption.
func TestFlattenJoinsASignSetLetterByLetter(t *testing.T) {
	letters := func(from, to, word string) (out []string) {
		for i, r := range word {
			out = append(out, fmt.Sprintf(`Dialogue: 0,%s,%s,Sign,,0,0,0,,{\pos(%d,100)\c&H%02X00FF&}%c`, from, to, 100+20*i, 10*i, r))
		}
		return out
	}
	got := Flatten(lines(letters("0:00:10.00", "0:00:12.00", "OPEN")...))
	if want := []Cue{cue(10000, 12000, "OPEN", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("a sign of four letters: %+v", got)
	}
	// Moving with the picture: every letter again for each frame. A letter
	// that the word has twice is there twice.
	var moving []string
	at := func(hundredths int) string { return fmt.Sprintf("0:00:%02d.%02d", 20+hundredths/100, hundredths%100) }
	for frame := 0; frame < 25; frame++ {
		moving = append(moving, letters(at(frame*4), at(frame*4+4), "HELLO")...)
	}
	got = Flatten(lines(moving...))
	if want := []Cue{cue(20000, 21000, "HELLO", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the same over 25 frames: %d captions, %+v", len(got), got)
	}
	// Letters of other alphabets are letters.
	got = Flatten(lines(letters("0:00:10.00", "0:00:12.00", "駅前ÅØ")...))
	if want := []Cue{cue(10000, 12000, "駅前ÅØ", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("letters of other alphabets: %+v", got)
	}
	// A border is another line for each letter, at the same place, either
	// right after it or after all of them. That is not a letter more.
	var bordered, after []string
	one := letters("0:00:10.00", "0:00:12.00", "HELLO")
	for _, l := range one {
		bordered = append(bordered, l, strings.Replace(l, "Dialogue: 0", "Dialogue: 1", 1))
	}
	for _, l := range one {
		after = append(after, strings.Replace(l, "Dialogue: 0", "Dialogue: 1", 1))
	}
	for name, script := range map[string][]string{"each letter and its border": bordered, "the letters, then the borders": append(one, after...)} {
		if got := Flatten(lines(script...)); !reflect.DeepEqual(got, []Cue{cue(10000, 12000, "HELLO", Sign)}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A letter that is told to be in two places is in the first.
	var twice []string
	for _, l := range one {
		twice = append(twice, strings.Replace(l, `\c&H`, `\pos(5,5)\c&H`, 1))
	}
	if got := Flatten(lines(twice...)); !reflect.DeepEqual(got, []Cue{cue(10000, 12000, "HELLO", Sign)}) {
		t.Errorf("letters with a second place: %+v", got)
	}
	// The letters can come and go one shortly after the other. The sign is
	// there when all of it is, and until all of it has gone.
	var comes, shows []string
	for i, r := range "OPEN" {
		comes = append(comes, fmt.Sprintf(`Dialogue: 0,0:00:10.%d0,0:00:12.%d0,Sign,,0,0,0,,{\pos(%d,100)}%c`, i, i, 100+20*i, r))
		shows = append(shows, fmt.Sprintf(`Dialogue: 0,0:00:10.00,0:00:12.00,Sign,,0,0,0,,{\move(%d,90,%d,100)\alpha&HFF&\t(%d,%d,\alpha&H00&)}%c`, 100+20*i, 100+20*i, 200*i, 200*i+100, r))
	}
	if got, want := Flatten(lines(comes...)), []Cue{cue(10300, 12300, "OPEN", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("letters that come one after the other: %+v", got)
	}
	if got, want := Flatten(lines(shows...)), []Cue{cue(10600, 12000, "OPEN", Sign)}; !reflect.DeepEqual(got, want) {
		t.Errorf("letters that are shown one after the other: %+v", got)
	}
	// What is left alone: single letters that are spoken (not pinned to a
	// place), that are shown at other times, that are in different styles,
	// or that do not stand together in the script.
	got = Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,A`,
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,I`,
		`Dialogue: 0,0:00:03.00,0:00:04.00,Sign,,0,0,0,,{\pos(1,1)}X`,
		`Dialogue: 0,0:00:03.00,0:00:05.00,Sign,,0,0,0,,{\pos(9,1)}Y`,
		`Dialogue: 0,0:00:06.00,0:00:07.00,Sign,,0,0,0,,{\pos(1,1)}P`,
		`Dialogue: 0,0:00:06.00,0:00:07.00,Note,,0,0,0,,{\pos(9,1)}Q`,
		`Dialogue: 0,0:00:08.00,0:00:09.00,Sign,,0,0,0,,{\pos(1,1)}R`,
		`Dialogue: 0,0:00:08.00,0:00:09.00,Sign,,0,0,0,,{\pos(5,1)}a whole word`,
		`Dialogue: 0,0:00:08.00,0:00:09.00,Sign,,0,0,0,,{\pos(9,1)}S`,
	))
	want := []Cue{
		cue(1000, 2000, "A", Speech), cue(1000, 2000, "I", Speech),
		cue(3000, 4000, "X", Sign), cue(3000, 5000, "Y", Sign),
		cue(6000, 7000, "P", Sign), cue(6000, 7000, "Q", Sign),
		cue(8000, 9000, "R", Sign), cue(8000, 9000, "a whole word", Sign), cue(8000, 9000, "S", Sign),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("letters that are not one sign:\n got %+v\nwant %+v", got, want)
	}
}

// The words of a song are often written by a program from a line the
// maker timed: the line is kept in the script as a note, marked
// "karaoke", and the program writes a line for every syllable, marked
// "fx", each at its own place. Read plainly that gives the song in
// crumbs: "so", "ra", "no", all at once. Where there is such a note, it is
// the caption, and the syllables written from it are left out.
func TestFlattenTakesASongFromTheLineItWasMadeFrom(t *testing.T) {
	song := []string{
		`Comment: 0,0:00:00.00,0:00:00.00,OP Romaji,,0,0,0,template syl,{\pos($x,$y)\t(!$start!,!$end!,\fscx120)}`,
		`Comment: 0,0:00:00.00,0:00:00.00,OP Romaji,,0,0,0,code once,function f() return 1 end`,
		`Comment: 0,0:00:24.70,0:00:29.00,OP Romaji,,0,0,0,karaoke,{\k20}so{\k15}ra {\k30}no {\k10}i{\k25}ro`,
		`Comment: 0,0:00:29.00,0:00:33.00,OP Romaji,,0,0,0,Karaoke,{\k20}to{\k15}o{\k30}ku`,
	}
	// Each syllable comes in a little before its line and goes a little
	// after.
	for i, syllable := range []string{"so", "ra", "no", "i", "ro"} {
		song = append(song, fmt.Sprintf(`Dialogue: 1,0:00:24.50,0:00:29.20,OP Romaji,,0,0,0,fx,{\pos(%d,50)\t(0,300,\fscx120)}%s`, 100+30*i, syllable))
	}
	for i, syllable := range []string{"to", "o", "ku"} {
		song = append(song, fmt.Sprintf(`Dialogue: 1,0:00:28.80,0:00:33.20,OP Romaji,,0,0,0,FX,{\pos(%d,50)}%s`, 100+30*i, syllable))
	}
	// And the first comes in, and the last goes out, in a line of its own
	// that ends where the song's line begins, or begins where it ends.
	song = append(song,
		`Dialogue: 0,0:00:24.40,0:00:24.70,OP Romaji,,0,0,0,fx,{\pos(100,50)\fad(300,0)}so`,
		`Dialogue: 0,0:00:33.00,0:00:33.30,OP Romaji,,0,0,0,fx,{\pos(160,50)\fad(0,300)}ku`)
	song = append(song,
		`Dialogue: 0,0:00:24.70,0:00:29.00,OP English,,0,0,0,,The colour of the sky`,
		`Dialogue: 0,0:00:29.00,0:00:33.00,OP English,,0,0,0,,So far away`,
		`Dialogue: 0,0:00:25.00,0:00:27.00,Default,,0,0,0,,Someone speaks over the song`,
	)
	want := []Cue{
		cue(24700, 29000, "sora no iro", Song), cue(24700, 29000, "The colour of the sky", Song),
		cue(25000, 27000, "Someone speaks over the song", Speech),
		cue(29000, 33000, "tooku", Song), cue(29000, 33000, "So far away", Song),
	}
	if got := Flatten(lines(song...)); !reflect.DeepEqual(got, want) {
		t.Errorf("a song written by a program:\n got %+v\nwant %+v", got, want)
	}

	// Without the lines they were made from, the syllables are all there
	// is of the song, and are kept. And a note marked "karaoke" with no
	// syllables made from it is a note: nothing of it is shown where the
	// track is drawn, so nothing is shown here.
	// The same goes for syllables in another style than the note's, or half
	// a second away from it.
	got := Flatten(lines(
		`Dialogue: 1,0:01:00.00,0:01:05.00,ED,,0,0,0,fx,{\pos(100,50)}la`,
		`Dialogue: 1,0:01:00.00,0:01:05.00,ED,,0,0,0,fx,{\pos(130,50)}li`,
		`Comment: 0,0:02:00.00,0:02:05.00,ED,,0,0,0,karaoke,{\k20}not {\k20}used`,
		`Comment: 0,0:01:00.00,0:01:05.00,ED,,0,0,0,,a note at the time of the song`,
		`Comment: 0,0:01:00.00,0:01:05.00,ED Kanji,,0,0,0,karaoke,{\k20}another {\k20}style`,
		`Comment: 0,0:01:05.50,0:01:09.00,ED,,0,0,0,karaoke,{\k20}half a second {\k20}later`,
	))
	if want := []Cue{cue(60000, 65000, "la", Syllable), cue(60000, 65000, "li", Syllable)}; !reflect.DeepEqual(got, want) {
		t.Errorf("syllables without the line they were made from: %+v", got)
	}
}

// Where there is no such note, the syllables are told from the rest of the
// song, its translation above all, so that they can be left out.
func TestFlattenTellsSyllablesFromTheSong(t *testing.T) {
	piece := func(from, to, style, effect string, x int, text string) string {
		return fmt.Sprintf(`Dialogue: 0,%s,%s,%s,,0,0,0,%s,{\pos(%d,50)}%s`, from, to, style, effect, x, text)
	}
	romaji := func(effect string) (out []string) {
		for i, s := range []string{"so", "ra", "no", "i", "ro"} {
			// Each in two layers, and coming up a little after the one before.
			for layer := 0; layer < 2; layer++ {
				out = append(out, piece(fmt.Sprintf("0:00:01.%d0", i), "0:00:05.00", "OP Romaji", effect, 100+30*i, s))
			}
		}
		return out
	}
	translation := `Dialogue: 0,0:00:01.00,0:00:05.00,OP English,,0,0,0,,The colour of the sky`
	for name, song := range map[string][]string{"written by a program": romaji("fx"), "put in place by hand": romaji("")} {
		got := Flatten(lines(append(song, translation)...))
		want := []Cue{cue(1000, 5000, "The colour of the sky", Song), cue(1000, 5000, "so", Syllable), cue(1100, 5000, "ra", Syllable),
			cue(1200, 5000, "no", Syllable), cue(1300, 5000, "i", Syllable), cue(1400, 5000, "ro", Syllable)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
		if got, want := string(Plain(lines(append(song, translation)...))), "WEBVTT\n\n00:00:01.000 --> 00:00:05.000\nThe colour of the sky\n"; got != want {
			t.Errorf("%s, as a plain version: %q", name, got)
		}
	}
	for name, c := range map[string]struct {
		script []string
		want   string // the roles, in order
	}{
		"one after the other, each for a moment": {[]string{piece("0:00:01.00", "0:00:01.30", "OP", "fx", 1, "so"), piece("0:00:01.30", "0:00:01.50", "OP", "fx", 2, "ra"), piece("0:00:01.55", "0:00:01.90", "OP", "fx", 3, "no")},
			"syllable syllable syllable"},
		"Japanese, a character each":           {[]string{piece("0:00:01.00", "0:00:05.00", "OP", "fx", 1, "空の"), piece("0:00:01.00", "0:00:05.00", "OP", "fx", 2, "色")}, "syllable syllable"},
		"two rows of Japanese":                 {[]string{piece("0:00:01.00", "0:00:05.00", "OP", "", 1, "空の色を"), piece("0:00:01.00", "0:00:05.00", "OP", "", 1, "見上げて")}, "song song"},
		"two lines of one word, one after the": {[]string{piece("0:00:01.00", "0:00:03.10", "OP", "", 1, "Flying"), piece("0:00:03.00", "0:00:05.00", "OP", "", 1, "higher")}, "song song"},
		"a word alone":                         {[]string{piece("0:00:01.00", "0:00:03.00", "OP", "fx", 1, "Flying")}, "song"},
		"whole lines a program wrote":          {[]string{piece("0:00:01.00", "0:00:05.00", "OP", "fx", 1, "The colour of the sky"), piece("0:00:01.00", "0:00:05.00", "OP", "fx", 1, "so far away")}, "song song"},
		"words beside each other, no song":     {[]string{piece("0:00:01.00", "0:00:05.00", "Sign", "", 1, "Open"), piece("0:00:01.00", "0:00:05.00", "Sign", "", 50, "daily")}, "sign sign"},
		"words of two styles":                  {[]string{piece("0:00:01.00", "0:00:05.00", "OP", "", 1, "Fly"), piece("0:00:01.00", "0:00:05.00", "ED", "", 50, "high")}, "song song"},
		"not put anywhere":                     {[]string{`Dialogue: 0,0:00:01.00,0:00:05.00,OP,,0,0,0,,La`, `Dialogue: 0,0:00:01.00,0:00:05.00,OP,,0,0,0,,Li`}, "song song"},
	} {
		var roles []string
		for _, c := range Flatten(lines(c.script...)) {
			roles = append(roles, c.Role.String())
		}
		if got := strings.Join(roles, " "); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	// Somebody who says a word that is sung at that moment is still heard.
	got := Flatten(lines(append(romaji("fx"), `Dialogue: 0,0:00:01.50,0:00:02.50,Default,,0,0,0,,no`)...))
	if !slices.Contains(got, cue(1500, 2500, "no", Speech)) || !slices.Contains(got, cue(1200, 5000, "no", Syllable)) {
		t.Errorf("a word that is said and sung at once: %+v", got)
	}
	// And one that is said and stands in the picture is one caption, speech.
	got = Flatten(lines(piece("0:00:01.00", "0:00:03.00", "Sign", "", 1, "Open"), `Dialogue: 0,0:00:01.50,0:00:02.50,Default,,0,0,0,,Open`))
	if want := []Cue{cue(1000, 3000, "Open", Speech)}; !reflect.DeepEqual(got, want) {
		t.Errorf("a word that is said and is a sign: %+v", got)
	}
}

// The plain version of a script is ready to be sent: WebVTT, whatever was
// in the script.
func TestPlain(t *testing.T) {
	want := "WEBVTT\n\n00:00:01.000 --> 00:00:02.500\nHello, world\n\n00:00:03.000 --> 00:00:04.000\nBakery\n"
	if got := string(Plain([]byte(script))); got != want {
		t.Errorf("%q\nwant\n%q", got, want)
	}
	for _, none := range []string{"", "not a script at all", "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\\p1}m 0 0 l 5 5"} {
		if got := string(Plain([]byte(none))); got != "WEBVTT\n" {
			t.Errorf("of %q: %q", none, got)
		}
	}
}

// A time's fraction of a second is hundredths in every script written by
// the usual programs; one digit is tenths' worth of hundredths as those
// programs read it, and three digits are thousandths.
func TestFlattenReadsFractionsOfASecond(t *testing.T) {
	got := Flatten(lines(
		`Dialogue: 0,0:00:01.5,0:00:02.25,Default,,0,0,0,,One digit, two digits`,
		`Dialogue: 0,0:00:03.125,0:00:04.999,Default,,0,0,0,,Three digits`,
		`Dialogue: 0,0:00:05,0:00:06,Default,,0,0,0,,None`,
		`Dialogue: 0,0:00:07.1234,0:00:08.00,Default,,0,0,0,,Four is not a time`,
	))
	want := []Cue{cue(1050, 2250, "One digit, two digits", Speech), cue(3125, 4999, "Three digits", Speech), cue(5000, 6000, "None", Speech)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// Lines that were joined because they had the same words stand where the
// first of them stood in the script.
func TestFlattenKeepsTheScriptsOrderAfterJoining(t *testing.T) {
	got := Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Zebra, written first`,
		`Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Apple, in two parts`,
		`Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Mango, written between`,
		`Dialogue: 0,0:00:02.00,0:00:03.00,Default,,0,0,0,,Apple, in two parts`,
		`Dialogue: 1,0:00:01.00,0:00:03.00,Default,,0,0,0,,Zebra, written first`,
	))
	want := []Cue{cue(1000, 3000, "Zebra, written first", Speech), cue(1000, 3000, "Apple, in two parts", Speech), cue(1000, 3000, "Mango, written between", Speech)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
