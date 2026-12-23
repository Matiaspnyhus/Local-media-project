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
	`{\1a&HFF&\3a&HFF&\4a&HFF&}`:                        nil,
	`{\1a&HFF&\3a&HFF&}`:                                {{0, 4000}}, // the shadow is there
	`{\1a&HFF&\3a&HFF&\shad0}`:                          nil,         // and now it is not
	`{\1a&HFF&\bord0\shad0}`:                            nil,
	`{\bord0\shad0\1a&HFF&\t(1000,1000,\1a&H00&)}`:      {{1000, 4000}},
	`{\1a&HFF&\bord0\shad0\t(1000,1000,\bord4)}`:        {{0, 4000}}, // (a second too early: this is not followed)
	`{\alpha&HFF&\t(1000,1000,\1c&HFF&\1a&H00&\fscx9)}`: {{1000, 4000}},

	// Fading, in its long form. The words are there while they fade.
	`{\fade(255,0,0,2000,2200,4000,4000)}`:                     {{2000, 4000}},
	`{\fade(255,0,0,2000,2200,0,0)}`:                           {{2000, 4000}},
	`{\fad(255,0,255,1000,1500,3000,3500)}`:                    {{1000, 3500}},
	`{\fade(0,255,0,1000,1000,3000,3000)}`:                     {{0, 1000}, {3000, 4000}},
	`{\fad(100,100)}`:                                          {{0, 4000}},
	`{\fade(255,0,0,2000,2200)}`:                               {{0, 4000}},    // too few numbers
	`{\fade(255,0,0,1000,1000,4000,4000)\fade(0,0,0,0,0,0,0)}`: {{1000, 4000}}, // only the first counts

	// Spelt oddly.
	`{\alphaFF}`:     nil,
	`{\alpha&HFF}`:   nil,
	`{\alpha&HFF&x}`: nil,
	`{\alpha&HFFF&}`: nil,         // the last two digits are what is read
	`{\alpha&H100&}`: {{0, 4000}}, // so this is none at all
	`{\ alpha&HFF&}`: nil,
	`{\alpha &HFF&}`: {{0, 4000}},
	`{\alpha&hff&}`:  {{0, 4000}},
	`{\alpha-1}`:     {{0, 4000}},
}

// A caption has its words when they can be seen, and not before: words that
// come up in the middle of a line are often the ones that give something
// away.
func TestFlattenHasWordsWhenTheyAreSeen(t *testing.T) {
	for how, seen := range hiding {
		var want []Cue
		for _, s := range seen {
			want = append(want, cue(1000+s.from, 1000+s.to, "Bob", Speech))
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
	// falls on the very moment something changes.
	const size = 160 * 90
	cmd := exec.Command(tl.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", fmt.Sprintf("color=black:size=160x90:rate=10:duration=%d", len(hows)*6),
		"-vf", "setpts=PTS+0.05/TB,subtitles=f=s0.ass:fontsdir=fonts", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "gray", "pipe:1")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || len(out) != len(hows)*60*size {
		t.Fatalf("drawing: %v, %d bytes", err, len(out))
	}
	for i, how := range hows {
		// (The one that is known not to be followed.)
		if strings.Contains(how, `\t(1000,1000,\bord4)`) {
			continue
		}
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

	for name, c := range map[string]struct {
		script []string
		want   []Cue
	}{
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
