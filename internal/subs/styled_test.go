package subs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// The heading of a script as a film keeps it, down to where its lines
// begin.
const heading = `[Script Info]
; Made for a test
Title: Test
ScriptType: v4.00+
PlayResX: 384
PlayResY: 288

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Test Font,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1
`

const linesBegin = "\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n"

// The file of a styled track: the heading, and then every line, where the
// script had it, with its times and in a form the converter takes.
func TestWritingAStyledTrack(t *testing.T) {
	to := filepath.Join(t.TempDir(), "s0.ass")
	from := written(t, "s0.mks", copyMKS("S_TEXT/ASS", heading+linesBegin,
		// In the film the lines come in the order they are spoken in, each
		// with its number in the script in front: of two that are shown at
		// once, the later in the script lies on top.
		textCaption{1000, 2000, "2,0,Default,,0,0,0,,Third in the script, with a comma"},
		textCaption{1000, 500, "0,1,Default,Somebody,10,20,30,Banner;5,{\\i1}First{\\i0}"},
		textCaption{4004, 996, "1,0,Default,,0,0,0,,Second\r\nin two lines\r\n"},
		textCaption{4015, 5, "4,,Default,,0,0,0,,No layer"},
		// Not in today's encoding; and in it, but with characters that are
		// no letters: one the converter does not take for a character at
		// all is among them, and a zero at the end.
		textCaption{5000, 1000, "5,0,Default,,0,0,0,,Bl\xe5b\xe6r og {\\b1}fl\xf8te"},
		textCaption{5500, 500, "6,0,Default,,0,0,0,,Blå\x01b\xef\xbf\xbeær\x00"},
		// Shown for no time at all, which makers of scripts use as marks.
		textCaption{6000, 0, "3,0,Default,,0,0,0,,A mark"},
		// Neither of these is a line: too few fields, and nothing.
		textCaption{7000, 500, "7,0,Default,,not enough of them"},
		textCaption{7500, 500, ""},
		// A number that is none goes where the one before it went.
		textCaption{8000, 500, "x,0,Default,,0,0,0,,No number"},
		textCaption{35999994, 6, "9,0,Default,,0,0,0,,Ten hours"},
	))
	made, err := writeStyled(from, to)
	want := heading + linesBegin +
		"Dialogue: 1,0:00:01.00,0:00:01.50,Default,Somebody,10,20,30,Banner;5,{\\i1}First{\\i0}\n" +
		"Dialogue: 0,0:00:04.00,0:00:05.00,Default,,0,0,0,,Second\\Nin two lines\n" +
		"Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Third in the script, with a comma\n" +
		"Dialogue: 0,0:00:06.00,0:00:06.00,Default,,0,0,0,,A mark\n" +
		"Dialogue: 0,0:00:08.00,0:00:08.50,Default,,0,0,0,,No number\n" +
		"Dialogue: 0,0:00:04.02,0:00:04.02,Default,,0,0,0,,No layer\n" +
		"Dialogue: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,Blåbær og {\\b1}fløte\n" +
		"Dialogue: 0,0:00:05.50,0:00:06.00,Default,,0,0,0,,Blåbær\n" +
		"Dialogue: 0,9:59:59.99,10:00:00.00,Default,,0,0,0,,Ten hours\n"
	got := string(mustRead(t, to))
	if err != nil || got != want || made.FirstMs != 1000 || made.size != int64(len(want)) || made.lost != 1 {
		t.Errorf("%+v, %v:\n%s\nwant\n%s", made, err, got, want)
	}

	// The first caption is the earliest, which need not be the first in the
	// film: scripts whose signs were added last are not in order of time.
	made, err = writeStyled(written(t, "s0.mks", copyMKS("S_TEXT/ASS", heading+linesBegin,
		textCaption{3000, 500, "0,0,Default,,0,0,0,,Later"}, textCaption{1500, 500, "1,0,Default,,0,0,0,,Earlier"}, textCaption{2000, 500, "2,0,Default,,0,0,0,,Between"})), to)
	if err != nil || made.FirstMs != 1500 {
		t.Errorf("lines out of order: %+v, %v", made, err)
	}

	// Without lines it is a script all the same.
	made, err = writeStyled(written(t, "s0.mks", copyMKS("S_TEXT/ASS", heading+linesBegin)), to)
	if got := string(mustRead(t, to)); err != nil || got != heading+linesBegin || made.FirstMs != -1 || made.lost != 0 {
		t.Errorf("without lines: %+v, %v:\n%s", made, err, got)
	}
	// The older form of such scripts says so.
	made, err = writeStyled(written(t, "s0.mks", copyMKS("S_TEXT/SSA", "[Script Info]\nScriptType: v4.00\n\n[V4 Styles]\nStyle: *Default,Arial\n\n[Events]\nFormat: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n",
		textCaption{1000, 500, "0,Marked=0,*Default,,0,0,0,,Words"})), to)
	want = "[Script Info]\nScriptType: v4.00\n\n[V4 Styles]\nStyle: *Default,Arial\n\n[Events]\nFormat: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: Marked=0,0:00:01.00,0:00:01.50,*Default,,0,0,0,,Words\n"
	if got := string(mustRead(t, to)); err != nil || got != want || made.FirstMs != 1000 {
		t.Errorf("the older form: %+v, %v:\n%s", made, err, got)
	}

	if _, err := writeStyled(written(t, "s0.mks", copyMKS("S_TEXT/UTF8", heading, textCaption{1000, 500, "0,0,Default,,0,0,0,,Words"})), to); !errors.Is(err, errNotUsable) {
		t.Errorf("a plain text track taken for a styled one: %v", err)
	}
	if _, err := writeStyled(filepath.Join(t.TempDir(), "never written"), to); !errors.Is(err, errNotWhole) {
		t.Errorf("a copy that is not there: %v", err)
	}
	whole := copyOfScript(script)
	if _, err := writeStyled(written(t, "s0.mks", whole), to); err != nil {
		t.Fatal(err)
	}
	for cut := 0; cut < len(whole); cut += 3 {
		if _, err := writeStyled(written(t, "s0.mks", whole[:cut]), to); !errors.Is(err, errNotWhole) {
			t.Fatalf("cut after %d of %d bytes: %v", cut, len(whole), err)
		}
	}
}

// Every way a script was seen to be refused by the converter, or to be
// taken and then not drawn, and what is written instead. (That the
// converter does take and draw what is written is tried further down.)
var oddScripts = map[string]struct{ script, want string }{
	"as it should be": {heading + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n",
		heading + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n"},
	"with a mark in front that says how it is encoded": {"\ufeff" + heading + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n",
		heading + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n"},
	"two bytes a letter": {twoBytes("[Script Info]\r\n\r\n[Events]\r\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Blåbær ♪\r\n"),
		"[Script Info]\n" + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Blåbær ♪\n"},
	"with a remark in front": {"; made by hand\n" + heading + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n",
		strings.Replace(heading, "[Script Info]\n", "[Script Info]\n; made by hand\n", 1) + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n"},
	"its headings in other letters": {strings.NewReplacer("[Script Info]", "[script info]").Replace(heading) + "\n[EVENTS]\nformat: layer, start, end, style, name, marginl, marginr, marginv, effect, text\ndialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n",
		heading + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n"},
	"no headings at all": {"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n", "[Script Info]\n" + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n"},
	"its fields in another order, and fewer": {"[Script Info]\n[Events]\nFormat: Start, End, Layer, Style, Actor, Text\nDialogue: 0:00:01.00,0:00:02.00,3,Default,Somebody,Words, and more\nComment: 0:00:01.00,0:00:02.00,,Default,,a note\n",
		"[Script Info]\n" + linesBegin + "Dialogue: 3,0:00:01.00,0:00:02.00,Default,Somebody,0,0,0,,Words, and more\nComment: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,a note\n"},
	"no layer, and times written in other ways": {"[Script Info]\n[Events]\nDialogue: ,0:0:1.5,00:00:02.345,Default,,,,,,Words\nDialogue: 0, 0:01:00.00 , 0:01:01.00 , Default , , 0 , 0 , 0 , , Words\n",
		"[Script Info]\n" + linesBegin + "Dialogue: 0,0:00:01.05,0:00:02.35,Default,,0,0,0,,Words\nDialogue: 0,0:01:00.00,0:01:01.00,Default,,0,0,0,, Words\n"},
	"one line in an old encoding": {heading + "Style: Bl\xe5,Test Font\n" + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Bl\xe5b\xe6r\nDialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Blåbær ♪\n",
		heading + "Style: Blå,Test Font\n" + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Blåbær\nDialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Blåbær ♪\n"},
	"characters that are none": {"[Script Info]\n[Events]\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\x00\x01\x7f\xef\xbf\xbe\n",
		"[Script Info]\n" + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Words\n"},
	"a line that is not one": {"[Script Info]\n[Events]\nDialogue: 0,soon,later,Default,,0,0,0,,Words\nDialogue: 0,0:00:01.00\n",
		"[Script Info]\n" + linesBegin + "Dialogue: 0,soon,later,Default,,0,0,0,,Words\nDialogue: 0,0:00:01.00\n"},
	"lines before and after other sections": {"[Script Info]\n[Events]\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,One\n\n[Notes]\nData: 1\nDialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Two\n[Fonts]\nfontname: a.ttf\nDialogue: 0,0:00:05.00,0:00:06.00\n[Events]\nDialogue: 0,0:00:07.00,0:00:08.00,Default,,0,0,0,,Three",
		"[Script Info]\n\n[Notes]\nData: 1\n\n[Fonts]\nfontname: a.ttf\nDialogue: 0,0:00:05.00,0:00:06.00\n" + linesBegin + "Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,One\nDialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Two\nDialogue: 0,0:00:07.00,0:00:08.00,Default,,0,0,0,,Three\n"},
	"nothing":        {"", "[Script Info]\n" + linesBegin},
	"something else": {"This is a letter.\nNot a script.", "[Script Info]\nThis is a letter.\nNot a script.\n" + linesBegin},
}

func twoBytes(s string) string {
	out := "\xff\xfe"
	for _, r := range s {
		out += string([]byte{byte(r), byte(r >> 8)})
	}
	return out
}

func TestAScriptIsWrittenInTheOneFormThatIsTaken(t *testing.T) {
	for name, c := range oddScripts {
		got := Script([]byte(c.script))
		if string(got) != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
		if !utf8.Valid(got) {
			t.Errorf("%s: not in today's encoding", name)
		}
		// Written in that form it stays as it is.
		if again := Script(got); string(again) != string(got) {
			t.Errorf("%s, a second time:\n%s", name, again)
		}
		// The same script in a film, where its lines are not in the heading,
		// comes out the same.
		to := filepath.Join(t.TempDir(), "s0.ass")
		if _, err := writeStyled(written(t, "s0.mks", copyMKS("S_TEXT/ASS", c.script)), to); err != nil {
			t.Errorf("%s, in a film: %v", name, err)
		} else if in := string(mustRead(t, to)); in != c.want {
			t.Errorf("%s, in a film:\n%s", name, in)
		}
	}
}

// drawnAt has the converter draw a script over a black picture, as it is
// told to for a film, and says at which half seconds of eight there was
// something to see.
func drawnAt(t *testing.T, tl Tools, dir, script string) string {
	t.Helper()
	const size = 320 * 180
	cmd := exec.Command(tl.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "color=black:size=320x180:rate=2:duration=8",
		"-vf", "subtitles=f="+script+":fontsdir=fonts", "-f", "rawvideo", "-pix_fmt", "gray", "pipe:1")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Errorf("the converter does not take the script: %v", err)
		return "refused"
	}
	var at []string
	for i := 0; i < len(out)/size; i++ {
		for _, b := range out[i*size : (i+1)*size] {
			if b > 60 {
				at = append(at, fmt.Sprint(float64(i)/2))
				break
			}
		}
	}
	return strings.Join(at, " ")
}

// canDraw skips a test on a converter that has nothing to draw styled
// subtitles with. (Those this program is used with do.)
func canDraw(t *testing.T, tl Tools) {
	t.Helper()
	out, _ := exec.Command(tl.FFmpeg, "-hide_banner", "-filters").Output()
	if !strings.Contains(string(out), " subtitles ") {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Error("this converter cannot draw styled subtitles")
		}
		t.Skip("this converter cannot draw styled subtitles")
	}
}

// The converter takes every one of those scripts as it is written here, and
// draws its lines. (A drawing stands for the words, so that it does not
// matter which fonts a machine has.)
func TestTheConverterDrawsEveryScriptThatIsWritten(t *testing.T) {
	tl := tools(t)
	canDraw(t, tl)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "fonts"), 0o700); err != nil {
		t.Fatal(err)
	}
	box := `{\an7\pos(0,0)\p1}m 0 0 l 100 0 100 100 0 100{\p0}`
	for name, c := range oddScripts {
		drawn := strings.NewReplacer("Words", box, "Blåbær", box, "Bl\xe5b\xe6r", box, "One", box, "Two", box, "Three", box).Replace(c.script)
		if name == "two bytes a letter" {
			drawn = twoBytes("[Script Info]\r\n\r\n[Events]\r\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,," + box + "\r\n")
		}
		want := map[string]string{
			"no layer, and times written in other ways": "1.5 2",
			"one line in an old encoding":               "1 1.5 3 3.5",
			"a line that is not one":                    "",
			"lines before and after other sections":     "1 1.5 3 3.5 7 7.5",
			"nothing":                                   "", "something else": "",
		}
		w, other := want[name]
		if !other {
			w = "1 1.5"
		}
		if err := os.WriteFile(filepath.Join(dir, "s0.ass"), Script([]byte(drawn)), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := drawnAt(t, tl, dir, "s0.ass"); got != w {
			t.Errorf("%s: drawn at %q, want %q", name, got, w)
		}
	}
}
