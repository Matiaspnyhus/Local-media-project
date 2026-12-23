package subs

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Ways to hide the words of a line, for some of its time or all of it, and
// when they are to be in a caption, in thousandths of a second from the
// moment the line comes up. Each line is up for four seconds. (That the
// converter draws them at just those times is tried further down.)
var hiding = map[string][]span{
	`{\an8}`:                                    {{0, 4000}},
	`{\alpha&HFF&}`:                             nil,
	`{\alpha&HFF&\t(2000,2000,\alpha&H00&)}`:    {{2000, 4000}},
	`{\alpha&HFF&}{\t(2000,2000,\alpha&H00&)}`:  {{2000, 4000}},
	`{\alpha&HFF&\t(2000,2500,\alpha&H00&)}`:    {{2000, 4000}},
	`{\alpha&HFF&\t(0,500,\alpha&H00&)}`:        {{0, 4000}},
	`{\alpha&HFF&\t(\alpha&H00&)}`:              {{0, 4000}},
	`{\t(1000,1000,\alpha&HFF&)}`:               {{0, 1000}},
	`{\t( 1000 , 1000 , \alpha&HFF&)}`:          {{0, 1000}},
	`{\t(1000,1000,1.5,\alpha&HFF&)}`:           {{0, 1000}},
	`{\t(1000,1000,1,2,\alpha&HFF&)}`:           {{0, 4000}}, // more numbers than there can be
	`{\t(1000,1000,\alpha&HFF&}`:                {{0, 1000}}, // never closed
	`{\t(1000,1000,)\alpha&HFF&}`:               nil,         // closed too early
	`{\t(0,500,\clip(0,0,320,180)\alpha&HFF&)}`: nil,         // the first bracket that closes ends it
	`{\alpha&HFF&\t(2000,1000,\alpha&H00&)}`:    {{2000, 4000}},
	`{\t(1000,1000,\alpha&HFF&)\alpha&H00&}`:    {{0, 4000}}, // the last word on it
	`{\alpha&HFF&\t(1000,1000,\alpha&H00&)\r}`:  {{0, 4000}},
	`{\alpha&HFF&\t(1000,1000,\alpha)}`:         {{0, 4000}}, // without a number it holds at once
	`{\alpha&HFF&\t(500,500,\alpha&H00&)\t(1500,1500,\alpha&HFF&)\t(3000,3000,\alpha&H00&)}`: {{500, 1500}, {3000, 4000}},

	// The three things a letter is drawn with, one by one.
	`{\1a&HFF&\3a&HFF&\4a&HFF&}`:                                   nil,
	`{\1a&HFF&\3a&HFF&}`:                                           {{0, 4000}}, // the shadow is there
	`{\1a&HFF&\3a&HFF&\shad0}`:                                     nil,         // and now it is not
	`{\1a&HFF&\bord0\shad0}`:                                       nil,
	`{\bord0\shad0\1a&HFF&\t(1000,1000,\1a&H00&)}`:                 {{1000, 4000}},
	`{\1a&HFF&\bord0\shad0\t(1000,1000,\bord4)}`:                   {{1000, 4000}},
	`{\t(1000,1000,\bord0\shad0)\1a&HFF&}`:                         {{0, 1000}},
	`{\alpha&HFF&\t(1000,1000,\1c&HFF&\1a&H00&\fscx9)}`:            {{1000, 4000}},
	`{\1a&HFF&\xbord0\ybord0\xshad0\yshad0}`:                       nil,
	`{\1a&HFF&\bord0\shad0\ybord4}`:                                {{0, 4000}},
	`{\1a&HFF&\3a&HFF&\xshad0\yshad0}`:                             nil,
	`{\1a&HFF&\bord0.5\shad0}`:                                     {{0, 4000}},
	`{\1a&HFF&\3a&HFF&\xshad0\yshad3}`:                             {{0, 4000}},
	`{\1a&HFF&\3a&HFF&\shad0\xshad-3}`:                             {{0, 4000}}, // to the other side
	`{\1a&HFF&\3a&HFF&\shad-2}`:                                    nil,
	`{\1a&HFF&\bord0}`:                                             nil,         // nothing is left that could throw a shadow
	`{\1a&HFE&\bord0}`:                                             {{0, 4000}}, // next to nothing is
	`{\1a&HFF&\bord0\t(1000,1000,\1a&H00&)\t(3000,3000,\1a&HFF&)}`: {{1000, 3000}},

	// Letters of no size.
	`{\fscx0}`:                             nil,
	`{\fscy-5}`:                            nil,
	`{\fscx3}`:                             {{0, 4000}},
	`{\fscx0\fscx50}`:                      {{0, 4000}},
	`{\fscx0\fscx}`:                        {{0, 4000}}, // as wide as the style has it
	`{\fscx0\fscy0\fsc}`:                   {{0, 4000}},
	`{\fscy0\r}`:                           {{0, 4000}},
	`{\fscx0\t(1000,1000,\fscx100)}`:       {{1000, 4000}},
	`{\t(1000,1000,\fscx0)}`:               {{0, 1000}},
	`{\fscx0\fscy0\t(1000,1000,\fscx100)}`: nil, // wide, but not high
	`{\fscx0\fscy0\t(500,500,\fscx100\fscy100)}`: {{500, 4000}},

	// Timed to music: until its syllable is sung, a letter has its second
	// colour. These have the box in the second syllable, or later.
	`{\bord0\shad0\2a&HFF&\k100}{\k50}`:                         {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&\kf100}{\K100}`:                       {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&}{\k100}`:                             {{0, 4000}}, // the first is sung at once
	`{\bord0\shad0\2a&HFF&\k500}{\k50}`:                         nil,         // its turn never comes
	`{\bord0\shad0\2a&HFF&\k100\k50}`:                           {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&\k}{\k50}`:                            {{1000, 4000}}, // a second, if it does not say
	`{\bord0\shad0\2a&HFF&\k100}{\k(50)}{\k50}`:                 {{1500, 4000}},
	`{\bord0\shad0\2a&HFF&\k200}{\kt50}{\k50}`:                  {{500, 4000}}, // from half a second on, whatever was before
	`{\bord0\shad0\2a&HFF&\k100}{\k50}{\r}`:                     {{0, 4000}},
	`{\bord0\shad0\2a&HFF&\k100}{\k50}{\r\2a&HFF&\bord0\shad0}`: {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&\k100}{\k50\t(500,500,\2a&H00&)}`:     {{500, 4000}},
	`{\bord0\shad0\alpha&HFF&\1a&H00&\k100}{\k50}`:              {{1000, 4000}},
	`{\bord0\shad0\k100}{\k50\1a&HFF&}`:                         {{0, 1000}}, // it goes when it is sung
	`{\shad0\2a&HFF&\k100}{\k50}`:                               {{0, 4000}}, // the outline is there
	`{\shad0\2a&HFF&\k100}{\ko50}`:                              {{1000, 4000}},
	`{\2a&HFF&\k100}{\ko50}`:                                    {{0, 4000}}, // and the shadow
	`{\bord0\shad0\2a&HFF&\kt100}`:                              {{0, 4000}}, // a time, and nothing that is sung then
	`{\bord0\shad0\1a&HFF&\K100}{\K100}`:                        {{0, 2000}},
	`{\bord0\shad0\1a&HFF&\kf100}{\kf100}`:                      {{0, 2000}}, // while it is gone over, it is still there
	`{\bord0\1a&HFF&\k100}{\k50}`:                               {{0, 1000}},
	`{\bord0\1a&HFF&\k100}{\ko50}`:                              {{0, 4000}}, // the shadow stays
	`{\bord0\1a&HFF&\k100}{\kf50}`:                              {{0, 4000}},
	`{\bord0\2a&HFF&\k100}{\k50}`:                               {{0, 4000}},
	// Something is drawn in the syllable already (here it is a drawing of
	// nothing), and what comes after it is drawn in another way. The converter
	// has that sung when the syllable ends.
	`{\bord0\shad0\2a&HFF&\k100\p1}m 0 0{\p0}`:                    {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&\kf100\p1}m 0 0{\p0}`:                   {{1000, 4000}},
	`{\bord0\shad0\1a&HFF&\k100\p1}m 0 0{\p0}`:                    {{0, 1000}},
	`{\bord0\shad0\2a&HFF&\k100\p1}m 0 0{\p0\k50}`:                {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&\k100\p1}m 0 0{\p0}{\k50\p1}m 0 0{\p0}`: {{1500, 4000}},
	// When the next syllable begins can be said. Letters that are in no
	// syllable use that up.
	`{\bord0\shad0\2a&HFF&\kt100\k50}`:              {{1000, 4000}},
	`{\bord0\shad0\2a&HFF&\kt100\p1}m 0 0{\p0\k50}`: {{0, 4000}},

	// Fading, in its long form. The words are there while they fade.
	`{\fade(255,0,0,2000,2200,4000,4000)}`:                     {{2000, 4000}},
	`{\fade(255,0,0,2000,2200,0,0)}`:                           {{2000, 4000}},
	`{\fad(255,0,255,1000,1500,3000,3500)}`:                    {{1000, 3500}},
	`{\fade(0,255,0,1000,1000,3000,3000)}`:                     {{0, 1000}, {3000, 4000}},
	`{\fad(100,100)}`:                                          {{0, 4000}},
	`{\fade(255,0,0,1000,1000,4000,4000)\r}`:                   {{1000, 4000}}, // the style has no say in it
	`{\fade(300,0,0,1000,1000,4000,4000)}`:                     {{0, 4000}},    // which is 44: there is room for 255
	`{\fade(255,0,0,2000,2200)}`:                               {{0, 4000}},    // too few numbers
	`{\fade(255,0,0,1000,1000,4000,4000)\fade(0,0,0,0,0,0,0)}`: {{1000, 4000}}, // only the first counts
	`{\fad(200,200)\fade(255,0,0,2000,2000,4000,4000)}`:        {{0, 4000}},    // of either form
	`{\fade(200,200)\fad(255,0,0,2000,2000,4000,4000)}`:        {{0, 4000}},    // whatever its name
	`{\fade(255,0,0,2000,2000,4000,4000)\fad(200,200)}`:        {{2000, 4000}},
	`{\fad(200)\fade(255,0,0,2000,2000,4000,4000)}`:            {{2000, 4000}}, // one number is none of the forms

	// Spelt oddly.
	`{\alphaFF}`:                                nil,
	`{\alpha&HFF}`:                              nil,
	`{\alpha&HFF&x}`:                            nil,
	`{\alpha&HFFF&}`:                            nil,         // the last two digits are what is read
	`{\alpha&H100&}`:                            {{0, 4000}}, // so this is none at all
	`{\ alpha&HFF&}`:                            nil,
	`{\alpha &HFF&}`:                            {{0, 4000}},
	`{\alpha&hff&}`:                             {{0, 4000}},
	`{\alpha-1}`:                                {{0, 4000}},
	`{\alpha(&HFF&)}`:                           nil,
	`{\alpha( &HFF& , 1)}`:                      nil,
	`{\1a(&HFF&)\bord(0)\shad(0)}`:              nil,
	`{\1a&HFF&\bord0)\shad0x}`:                  nil,
	`{\1a&HFF&\bordx\shad.}`:                    nil, // no number, but not nothing either: it is taken for 0
	`{\1a&HFF&\bord\shad0}`:                     {{0, 4000}},
	`{\alpha&HFF&\t (1000x,1e3,\alpha(&H00&))}`: {{1000, 4000}},
	`{\alpha&HFF&\t(1e3,1e3,\alpha&H00&)}`:      {{1000, 4000}},
	`{\alpha&HFF&\t(2000000000,2000000000,\alpha&H00&)}`: nil,
	`{\t(1000,1000,\fscx(0))}`:                           {{0, 1000}},
	`{\fade (255x,0,0,1000 , 1000,4000,4000}`:            {{1000, 4000}},
}

// A caption has its words when they can be seen, and not before: words that
// come up in the middle of a line are often the ones that give something
// away.
func TestFlattenHasWordsWhenTheyAreSeen(t *testing.T) {
	for how, seen := range hiding {
		role := Speech
		if strings.Contains(strings.ToLower(how), `\k`) {
			role = Song // it is timed to music
		}
		var want []Cue
		for _, s := range seen {
			want = append(want, cue(1000+s.from, 1000+s.to, "Bob", role))
		}
		got := Flatten(lines(`Dialogue: 0,0:00:01.00,0:00:05.00,Default,,0,0,0,,` + how + `Bob`))
		if len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v\nwant %+v", how, got, want)
		}
	}
	// In a line some of which is seen all the time.
	got := Flatten(lines(
		`Dialogue: 0,0:00:01.00,0:00:05.00,Default,,0,0,0,,It was {\alpha&HFF&\t(2000,2000,\alpha&H00&)}Bob{\alpha&H00&}!`,
		`Dialogue: 0,0:00:06.00,0:00:09.00,Default,,0,0,0,,Wait... {\alpha&HFF&\t(1000,1000,\alpha&H00&)}what?\N{\alpha&HFF&\t(2000,2000,\alpha&H00&)}Who?`,
		`Dialogue: 0,0:00:10.00,0:00:13.00,Default,,0,0,0,,Un{\alpha&HFF&\t(1000,1000,\alpha&H00&)}believ{\alpha&HFF&}ed and {\alpha&H00&}able`,
	))
	want := []Cue{
		cue(1000, 3000, "It was !", Speech), cue(3000, 5000, "It was Bob!", Speech),
		cue(6000, 7000, "Wait...", Speech), cue(7000, 8000, "Wait... what?", Speech), cue(8000, 9000, "Wait... what?\nWho?", Speech),
		cue(10000, 11000, "able", Speech), cue(11000, 13000, "Unbeliev able", Speech),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines that are seen in part:\n got %+v\nwant %+v", got, want)
	}
	// Timed to music, with words in the middle of a syllable that are drawn in
	// another way: those are sung when it ends. (What does not change how
	// letters are drawn changes nothing about that.)
	const unsung = `{\bord0\shad0\2a&HFF&\k100}`
	for text, want := range map[string][]Cue{
		unsung + `one {\b1}two {\k50}three`:           {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\1c&HFF&}two {\k50}three`:      {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\b1}two {\i1}three{\k50} four`: {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three four", Song)},
		unsung + `{\b1}one two {\k50}three`:           {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		// It has to be another way. What is so already changes nothing, and what
		// was changed and changed back does not either. (This was measured with
		// both converters, by how far to the right anything is drawn.)
		unsung + `one {\b0}two {\k50}three`:                              {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\i0\frz0}two {\k50}three`:                         {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\b1}{\b0}two {\k50}three`:                         {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\r\bord0\shad0\2a&HFF&}two {\k50}three`:           {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		`{\b1\c&HFF&}` + unsung + `one {\b1\1c&HFF&}two {\k50}three`:     {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		`{\b1}` + unsung + `one {\b0}two {\k50}three`:                    {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		`{\b1}` + unsung + `one {\b}two {\k50}three`:                     {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		`{\b1}` + unsung + `one {\r\bord0\shad0\2a&HFF&}two {\k50}three`: {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\t(0,2000,\1c&HFF&)}two {\k50}three`:              {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\fs30}two {\k50}three`:                            {cue(1000, 2000, "one", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\pos(5,5)}two {\k50}three`:                        {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
		unsung + `one {\fad(0,0)\an8}two {\k50}three`:                    {cue(1000, 2000, "one two", Song), cue(2000, 5000, "one two three", Song)},
	} {
		if got := Flatten(lines(`Dialogue: 0,0:00:01.00,0:00:05.00,Default,,0,0,0,,` + text)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", text, got, want)
		}
	}
}

// The converter draws each of those lines when the caption is there and
// not when it is not, but for a moment while it fades.
func TestFlattenHasWordsWhenTheyAreDrawn(t *testing.T) {
	tl := tools(t)
	canDraw(t, tl)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "fonts"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Each line has six seconds of its own and is up from the second to the
	// fifth. A drawing stands for its words.
	var hows, script []string
	at := func(ms int) string { return fmt.Sprintf("0:%02d:%02d.%02d", ms/60000, ms/1000%60, ms%1000/10) }
	for how := range hiding {
		from := len(hows)*6000 + 1000
		script = append(script, fmt.Sprintf(`Dialogue: 0,%s,%s,White,,0,0,0,,{\an7\pos(100,50)}%s{\p1}m 0 0 l 100 0 100 100 0 100{\p0}`, at(from), at(from+4000), how))
		hows = append(hows, how)
	}
	// Letters, outlines and shadows are all white, to be seen on black.
	white := heading + "Style: White,Sans,20,&H00FFFFFF,&H00FFFFFF,&H00FFFFFF,&H00FFFFFF,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1\n"
	if err := os.WriteFile(filepath.Join(dir, "s0.ass"), Script(append([]byte(white+linesBegin), lines(script...)...)), 0o600); err != nil {
		t.Fatal(err)
	}
	// Ten pictures a second, each half-way between two tenths, so that none
	// falls on the very moment something changes. (Time has to be counted in
	// thousandths for that. In tenths, as a film of ten pictures a second has
	// it, there is no half-way.)
	const size = 160 * 90
	cmd := exec.Command(tl.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", fmt.Sprintf("color=black:size=160x90:rate=10:duration=%d", len(hows)*6),
		"-vf", "settb=1/1000,setpts=PTS+50,subtitles=f=s0.ass:fontsdir=fonts", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "gray", "pipe:1")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || len(out) != len(hows)*60*size {
		t.Fatalf("drawing: %v, %d bytes", err, len(out))
	}
	for i, how := range hows {
		for k := 0; k < 60; k++ {
			ms := int64(k)*100 + 50 - 1000 // from when the line comes up
			seen, near := false, false
			for _, s := range hiding[how] {
				seen = seen || ms > s.from && ms < s.to
				near = near || abs(ms-s.from) < 700 || abs(ms-s.to) < 700
			}
			// Where something fades, it can hardly be seen at first, and at the
			// end.
			if near && slices.ContainsFunc([]string{`\fad`, `\t(\alpha`, `(0,500,\alpha`, `,2500,`}, func(fades string) bool { return strings.Contains(how, fades) }) {
				continue
			}
			drawn := false
			for _, b := range out[(i*60+k)*size : (i*60+k+1)*size] {
				drawn = drawn || b > 20
			}
			if drawn != seen {
				t.Errorf("%s: %d ms after the line comes up it is drawn: %v; in a caption: %v", how, ms, drawn, seen)
				break
			}
		}
	}
}

func abs(n int64) int64 { return max(n, -n) }

// A line can hold more instructions than anybody ever wrote into one: a
// damaged script does, or one that is made to be a nuisance. Its words come
// out all the same, and it does not take for ever. (Without the limits that
// these run into, each of them takes many minutes.)
func TestFlattenGetsThroughALineThatNeverStaysTheSame(t *testing.T) {
	for name, c := range map[string]struct {
		letters int
		each    func(i int) string
	}{
		"one thing after another happens to the same letters": {1, func(int) string {
			var b strings.Builder
			for i := range 3000 {
				fmt.Fprintf(&b, `{\t(%d,%d,\alpha&HFF&)\t(%d,%d,\alpha&H00&)}`, i, i, i+1, i+1)
			}
			return b.String() + "x"
		}},
		"a word of which each letter comes up by itself": {100000, func(i int) string {
			return fmt.Sprintf(`{\alpha&HFF&\t(%d,%d,\alpha&H00&)}x`, i%3000, i%3000)
		}},
	} {
		var b strings.Builder
		b.WriteString("Dialogue: 0,0:00:01.00,0:00:05.00,Default,,0,0,0,,")
		for i := range c.letters {
			b.WriteString(c.each(i))
		}
		done := make(chan []Cue, 1)
		go func() { done <- Flatten([]byte(b.String())) }()
		select {
		case got := <-done:
			if n := len(got); n == 0 || got[n-1].Text != strings.Repeat("x", c.letters) || got[n-1].EndMs != 5000 {
				t.Errorf("%s: %d captions, and not all the words in the last", name, n)
			}
		case <-time.After(time.Minute):
			t.Fatalf("%s: still at it after a minute", name)
		}
	}
}

// A sign can look as if somebody were typing it: a letter more is seen in
// every picture of the film. As captions that would be a flicker of
// beginnings. What is shown of it changes twice a second at most, has whole
// words, and is never there before the film has it.
func TestFlattenDoesNotFlicker(t *testing.T) {
	const letter = "Dear Sir, the parcel is late."
	time := func(ms int) string { return fmt.Sprintf("0:00:%02d.%02d", ms/1000, ms%1000/10) }
	line := func(from, to int, text string) string {
		return fmt.Sprintf(`Dialogue: 0,%s,%s,Sign,,0,0,0,,%s`, time(from), time(to), text)
	}
	// A letter every 40 ms, from second 1 on, and all of it until second 6.
	// It is written in three ways: a line for each picture with the rest
	// hidden, the same without the rest and pinned, and in one line.
	var hidden, pinned []string
	inOne := ""
	for i, r := range letter {
		from, to := 1000+40*i, 1000+40*(i+1)
		rest := `{\alpha&HFF&}` + letter[i+1:]
		if i == len(letter)-1 {
			to, rest = 6000, ""
		}
		hidden = append(hidden, line(from, to, letter[:i+1]+rest))
		pinned = append(pinned, line(from, to, `{\an7\pos(20,20)}`+letter[:i+1]))
		inOne += fmt.Sprintf(`{\alpha&HFF&\t(%d,%d,\alpha&H00&)}%c`, 40*i, 40*i, r)
	}
	// "Dear" is whole after 4 letters, at 1120. Half a second later there
	// are 16, "Dear Sir, the pa", and half a second after that all but one.
	want := []Cue{cue(1120, 1620, "Dear", Sign), cue(1620, 2120, "Dear Sir, the", Sign), cue(2120, 6000, letter, Sign)}
	for name, script := range map[string][]string{"in a line for each picture": hidden, "in lines without the rest": pinned, "in one line": {line(1000, 6000, inOne)}} {
		if got := Flatten(lines(script...)); !reflect.DeepEqual(got, want) {
			t.Errorf("typed %s:\n got %+v\nwant %+v", name, got, want)
		}
	}
	// The easiest way of all: as if it were sung, with letters that are not
	// seen before their turn. (It is taken for a song, then.)
	sung := `{\bord0\shad0\2a&HFF&\k0}`
	for _, r := range letter {
		sung += `{\k4}` + string(r)
	}
	for i := range want {
		want[i].Role = Song
	}
	if got := Flatten(lines(line(1000, 6000, sung))); !reflect.DeepEqual(got, want) {
		t.Errorf("typed as if it were sung:\n got %+v\nwant %+v", got, want)
	}

	for name, c := range map[string]struct {
		script []string
		want   []Cue
	}{
		// A song whose words come up as they are sung, and one of which only
		// the colour changes, as they mostly are.
		"sung": {[]string{line(1000, 5000, `{\shad0\2a&HFF&\ko60}Sing {\ko80}to me {\ko30}un{\ko30}til`), line(5000, 9000, `{\k40}Sing {\k80}to me {\k30}un{\k30}til`)},
			[]Cue{cue(1000, 1600, "Sing", Song), cue(1600, 2700, "Sing to me", Song), cue(2700, 9000, "Sing to me until", Song)}},
		// All of it is there before half a second has gone: nothing before
		// that is worth showing.
		"typed quickly": {[]string{line(1000, 1040, `O{\alpha&HFF&}pen now`), line(1040, 1200, `Open{\alpha&HFF&} now`), line(1200, 1400, `Open n{\alpha&HFF&}ow`), line(1400, 3000, `Open now`)},
			[]Cue{cue(1400, 3000, "Open now", Sign)}},
		// With pauses. What stays for a while comes and goes on time.
		"typed with pauses": {[]string{line(1000, 1040, `O{\alpha&HFF&}pen all day`), line(1040, 2000, `Open{\alpha&HFF&} all day`), line(2000, 2040, `Open a{\alpha&HFF&}ll day`),
			line(2040, 2080, `Open al{\alpha&HFF&}l day`), line(2080, 3000, `Open all{\alpha&HFF&} day`), line(3000, 4000, `Open all day`)},
			[]Cue{cue(1040, 2080, "Open", Sign), cue(2080, 3000, "Open all", Sign), cue(3000, 4000, "Open all day", Sign)}},
		// The last of it is only there for a moment, and still shown.
		"over as soon as it is written": {[]string{line(1000, 1900, `One{\alpha&HFF&} two`), line(1900, 2000, `One two`)},
			[]Cue{cue(1000, 1900, "One", Sign), cue(1900, 2000, "One two", Sign)}},
		// Going the way it came, from its end or from its beginning.
		"taken away letter by letter": {[]string{line(1000, 3000, `Open`), line(3000, 3040, `Ope{\alpha&HFF&}n`), line(3040, 3080, `Op{\alpha&HFF&}en`), line(3080, 3120, `O{\alpha&HFF&}pen`),
			line(5000, 7000, `Shut`), line(7000, 7040, `{\alpha&HFF&}S{\alpha&H00&}hut`), line(7040, 7080, `{\alpha&HFF&}Sh{\alpha&H00&}ut`)},
			[]Cue{cue(1000, 3120, "Open", Sign), cue(5000, 7080, "Shut", Sign)}},
		// The next message begins like the one before it.
		"one after the other": {[]string{line(1000, 3000, `One moment`), line(3000, 3040, `O{\alpha&HFF&}ne more`), line(3040, 3200, `One{\alpha&HFF&} more`), line(3200, 3240, `One m{\alpha&HFF&}ore`), line(3240, 5000, `One more`)},
			[]Cue{cue(1000, 3000, "One moment", Sign), cue(3240, 5000, "One more", Sign)}},
		// Writing without spaces can be broken off anywhere.
		"Japanese": {[]string{line(1000, 1400, `本日{\alpha&HFF&}は休業`), line(1400, 1800, `本日は{\alpha&HFF&}休業`), line(1800, 3000, `本日は休業`)},
			[]Cue{cue(1000, 1800, "本日", Sign), cue(1800, 3000, "本日は休業", Sign)}},
		// People do speak like this, and are left to.
		"speech": {[]string{`Dialogue: 0,0:00:01.00,0:00:01.30,Default,,0,0,0,,No`, `Dialogue: 0,0:00:01.30,0:00:02.30,Default,,0,0,0,,No way!`, `Dialogue: 0,0:00:02.30,0:00:02.60,Default,,0,0,0,,No`},
			[]Cue{cue(1000, 1300, "No", Speech), cue(1300, 2300, "No way!", Speech), cue(2300, 2600, "No", Speech)}},
	} {
		if got := Flatten(lines(c.script...)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, c.want)
		}
	}
}
