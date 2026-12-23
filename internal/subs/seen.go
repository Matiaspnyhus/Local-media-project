package subs

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Words can be in a styled line and not be seen. The letters of a line have
// a fill, an outline and a shadow, and instructions say how far each of the
// three is seen through. Wholly see-through, letters take up their place
// and nothing else. That is how words are made to come up at the right
// moment without the ones before them moving: the line is written out in
// full, with its end hidden, and either an instruction shows the end a
// second later or the line is written again with less of it hidden. A
// caption that had all of the line's words would give away what somebody is
// only about to say.
//
// What is made of these instructions here is what the converter was seen to
// make of them, odd spellings included (TestFlattenHasWordsWhenTheyAreDrawn
// compares the two). One way of hiding words is not followed: words that
// are cut away by a frame drawn round nothing ("\clip") count as seen.

// span is a stretch of time, in thousandths of a second.
type span struct{ from, to int64 }

// part is a piece of a line's words and when it is seen, counted from the
// moment the line comes up.
type part struct {
	text string
	seen []span // in order, and not touching each other
}

// unseen is how far something has to be seen through, of 255, to count as
// not seen at all: it leaves less than a thirtieth of it.
const unseen = 0xF8

// maxTurns is how often letters can change, while their line is up, before
// it is no longer followed when they are seen and they are taken for seen.
// A sign that blinks has some dozens of changes.
const maxTurns = 60

// turn is a change that takes a while: letters become see-through, or stop
// being so, from one moment to another.
type turn struct {
	span
	into int
}

// through is how far something is seen through, from 0, not at all, to 255,
// wholly: at first, and after each of the turns it takes.
type through struct {
	first int
	turns []turn
	lost  bool // there were too many turns; it is taken for seen
}

func (a through) at(when float64) float64 {
	if a.lost {
		return 0
	}
	v := float64(a.first)
	for _, t := range a.turns {
		switch {
		case when <= float64(t.from): // it has not begun
		case when >= float64(t.to):
			v = float64(t.into)
		default:
			v += (float64(t.into) - v) * (when - float64(t.from)) / float64(t.to-t.from)
		}
	}
	return v
}

// fading is the instruction that has everything after it fade in and out:
// as far see-through as the first of three numbers says up to one moment,
// turning into the second up to another, and from a third to a fourth into
// the last.
type fading struct {
	set     bool
	through [3]float64
	at      [4]int64
}

func (f fading) hides(when float64) bool {
	between := func(i int, a, b float64) float64 {
		return a + (b-a)*(when-float64(f.at[i]))/float64(f.at[i+1]-f.at[i])
	}
	v := f.through[2]
	switch {
	case !f.set:
		return false
	case when < float64(f.at[0]):
		v = f.through[0]
	case when < float64(f.at[1]):
		v = between(0, f.through[0], f.through[1])
	case when < float64(f.at[2]):
		v = f.through[1]
	case when < float64(f.at[3]):
		v = between(2, f.through[1], f.through[2])
	}
	return v >= unseen
}

// look is how letters are drawn, as far as that decides whether they are
// seen. A line begins with the zero value: the look its style gives it,
// which is taken to be one that can be seen.
type look struct {
	fill, outline, shadow through
	noOutline, noShadow   bool // there is none, so it cannot be seen either
	fade                  fading
}

func (l *look) hides(when float64) bool {
	return l.fill.at(when) >= unseen &&
		(l.noOutline || l.outline.at(when) >= unseen) &&
		(l.noShadow || l.shadow.at(when) >= unseen) ||
		l.fade.hides(when)
}

// turn follows an instruction that says how far something is seen through.
// said is what stands after its name. over is the time the change takes, if
// the instruction is one of those in "\t(...)", which say what the letters
// turn into; otherwise it holds at once. (So it does without a number, which
// means "as the style has it", even in "\t(...)".)
func (a *through) turn(said string, over *span) {
	value := seeThrough(said)
	switch {
	case over == nil || strings.Trim(said, ") \t") == "":
		*a = through{first: value}
	case len(a.turns) >= maxTurns:
		a.lost = true
	default:
		a.turns = append(a.turns, turn{*over, value})
	}
}

// seeThrough reads how far something is to be seen through: "&HFF&", two
// digits of the kind that go from 0 to F.
func seeThrough(said string) int {
	said = strings.TrimLeft(strings.TrimLeft(said, "&H"), " \t")
	n := 0
	for i := 0; i < len(said); i++ {
		digit, err := strconv.ParseUint(said[i:i+1], 16, 8)
		if err != nil {
			break
		}
		n = n<<4&0xFF | int(digit)
	}
	return n
}

// turnTime reads the times in front of the instructions in "\t(...)". There
// are two, or two and a third number that says how even the change is, or
// none, which means for as long as the line is up. (The second can be 0,
// which means until its end.) ok is false for more numbers than that, with
// which the converter leaves all of it.
func turnTime(said string, dur int64) (over span, ok bool) {
	numbers := strings.Split(said, ",")
	numbers = numbers[:len(numbers)-1] // the last is what comes after the last comma: the instructions
	switch len(numbers) {
	case 0, 1:
		return span{0, dur}, true
	case 2, 3:
		over = span{int64(readNumber(numbers[0])), int64(readNumber(numbers[1]))}
		if over.to == 0 {
			over.to = dur
		}
		return over, true
	}
	return span{}, false
}

// readFade reads what stands after "\fad" or "\fade". Only the long form,
// with seven numbers, can hide words for longer than it takes to fade in.
func readFade(said string) (f fading) {
	inside, ok := strings.CutPrefix(strings.TrimLeft(said, "e"), "(")
	numbers := strings.Split(strings.TrimRight(inside, ") \t"), ",")
	if !ok || len(numbers) != 7 {
		return fading{}
	}
	f.set = true
	for i := range f.through {
		f.through[i] = readNumber(numbers[i])
	}
	for i := range f.at {
		f.at[i] = int64(readNumber(numbers[3+i]))
	}
	return f
}

// readNumber reads a number as the converter does: what cannot be read is 0.
func readNumber(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v != v || v > 1e9 || v < -1e9 {
		return 0
	}
	return v
}

// seen says when letters drawn this way are seen in a line that is up for
// dur.
func (l *look) seen(dur int64) (list []span) {
	cuts := []int64{dur}
	for _, a := range []through{l.fill, l.outline, l.shadow} {
		for _, t := range a.turns {
			cuts = append(cuts, t.from, t.to)
		}
	}
	if l.fade.set {
		cuts = append(cuts, l.fade.at[:]...)
	}
	slices.Sort(cuts)
	// Between two such moments they are seen all of the time or not at all.
	last := int64(0)
	for _, cut := range cuts {
		if cut = min(cut, dur); cut <= last {
			continue
		}
		if !l.hides(float64(last+cut) / 2) {
			if n := len(list); n > 0 && list[n-1].to == last {
				list[n-1].to = cut
			} else {
				list = append(list, span{last, cut})
			}
		}
		last = cut
	}
	return list
}

// fill puts a line's words into it, given the pieces they are in, for a line
// that is up for dur.
func (l *scriptLine) fill(pieces []part, dur int64) {
	always := []span{{0, dur}}
	steady := true
	var shown []part
	for _, p := range pieces {
		if len(p.seen) == 0 {
			// Never seen. What is kept of it is that there was a space.
			l.bitten = l.bitten || strings.TrimSpace(p.text) != ""
			if p.text = room(p.text); p.text == "" {
				continue
			}
			p.seen = always
		}
		steady = steady && p.seen[0] == always[0]
		shown = append(shown, p)
	}
	var b strings.Builder
	for _, p := range shown {
		b.WriteString(p.text)
	}
	l.text = tidy(b.String())
	if !steady && l.text != "" {
		l.bitten = true
		l.parts = byWords(shown)
	}
}

// room is what a piece leaves in a caption it is not in: the space, or the
// end of a line, that keeps the words before and after it apart.
func room(text string) string {
	switch {
	case strings.Contains(text, "\n"):
		return "\n"
	case strings.ContainsFunc(text, unicode.IsSpace):
		return " "
	}
	return ""
}

// tidy is what is left of a text without empty lines, and with one space
// wherever there are several (where an instruction or a drawing stood
// between two).
func tidy(text string) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		words := strings.FieldsFunc(line, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
		if len(words) > 0 {
			lines = append(lines, strings.Join(words, " "))
		}
	}
	return strings.Join(lines, "\n")
}

// byWords moves the borders between a line's pieces to where words begin
// and end. A word whose letters come up one after the other is not read
// before the last of them is there, so it is seen from then on, and until
// the last of them has gone.
func byWords(pieces []part) (out []part) {
	const most = 5000 // letters that come up by themselves; far beyond any sign
	for _, p := range pieces {
		n := len(out) - 1
		if n < 0 || n > most || !splits(out[n].text, p.text) {
			out = append(out, p)
			continue
		}
		begins := len(wholeWords(out[n].text, out[n].text+p.text))
		ends := strings.IndexFunc(p.text, func(r rune) bool { return !inWord(r) })
		if ends < 0 {
			ends = len(p.text)
		}
		a, b := out[n].seen, p.seen
		word := part{text: out[n].text[begins:] + p.text[:ends], seen: []span{whole([]part{{seen: a}, {seen: b}})}}
		if out[n].text = out[n].text[:begins]; begins == 0 {
			out = out[:n]
		}
		out = append(out, word)
		if ends < len(p.text) {
			out = append(out, part{p.text[ends:], p.seen})
		}
	}
	return out
}

// inWord says whether a character is of a kind that words are made of, in
// writing that puts spaces between its words. Chinese and Japanese do not:
// there, a text can be broken off after any character.
func inWord(r rune) bool {
	return (unicode.In(r, unicode.L, unicode.M, unicode.N) || r == '\'' || r == '’') &&
		!unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// splits says whether a word goes on from one text into the next.
func splits(text, next string) bool {
	a, _ := utf8.DecodeLastRuneInString(text)
	b, _ := utf8.DecodeRuneInString(next)
	return text != "" && next != "" && inWord(a) && inWord(b)
}

// wholeWords is the part of a text, which is the beginning of a longer one,
// that ends where a word of that does. If the last word goes on in the
// longer text, it is left out.
func wholeWords(text, longer string) string {
	for splits(text, longer[len(text):]) {
		_, n := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-n]
	}
	return text
}

// whole says from when all of the pieces have come up until when the last of
// them has gone.
func whole(parts []part) (all span) {
	for _, p := range parts {
		all.from, all.to = max(all.from, p.seen[0].from), max(all.to, p.seen[len(p.seen)-1].to)
	}
	return all
}

// steps takes a line of which not all words are seen all of the time apart
// into lines of which they are, one after the other, and adds those to out.
// Any other line is added as it is.
func (l scriptLine) steps(out []scriptLine) []scriptLine {
	if l.parts == nil {
		return append(out, l)
	}
	parts, step := l.parts, l
	step.parts = nil
	var cuts []int64
	size := 0
	for _, p := range parts {
		size += len(p.text)
		for _, s := range p.seen {
			cuts = append(cuts, s.from, s.to)
		}
	}
	if len(cuts)*size > 4<<20 {
		// More than any line anyone has written. All of its words at once,
		// then.
		all := whole(parts)
		parts, cuts = []part{{l.text, []span{all}}}, []int64{all.from, all.to}
	}
	slices.Sort(cuts)
	first := len(out)
	var b strings.Builder
	for i := 0; i+1 < len(cuts); i++ {
		from, to := cuts[i], cuts[i+1]
		if from == to {
			continue
		}
		b.Reset()
		for _, p := range parts {
			if slices.ContainsFunc(p.seen, func(s span) bool { return s.from <= from && s.to >= to }) {
				b.WriteString(p.text)
			} else {
				b.WriteString(room(p.text))
			}
		}
		step.text, step.start, step.end = tidy(b.String()), l.start+from, l.start+to
		if n := len(out) - 1; n >= first && out[n].text == step.text && out[n].end == step.start {
			out[n].end = step.end
		} else if step.text != "" {
			out = append(out, step)
		}
	}
	return out
}

// settle deals with captions that are only on their way to another one. A
// sign can be made to look as if somebody were typing it: a line for each
// picture of the film, or an instruction for each letter, and each time one
// letter more is seen. As plain captions that is a flicker of "D", "De",
// "Dea", "Dear", so of such a row only some are kept (see paced). And of a
// sign that goes away letter by letter, all is kept until the last is gone.
//
// Only captions that look like this are touched: some of their words are
// hidden, or they are put at a place of their own, or they are signs by
// their name. That somebody says "No" and at once "No way" is left as it is.
func settle(list []scriptLine) []scriptLine {
	var styles []string
	inStyle := map[string][]int{}
	for i, l := range list {
		if inStyle[l.style] == nil {
			styles = append(styles, l.style)
		}
		inStyle[l.style] = append(inStyle[l.style], i)
	}
	gone := make([]bool, len(list))
	var kept []scriptLine
	for _, style := range styles {
		at := inStyle[style]
		sort.SliceStable(at, func(i, j int) bool { return list[at[i]].start < list[at[j]].start })
		// after finds a caption that comes up as another goes and is as
		// asked for. It looks at a few dozen; a script does not have more at
		// one moment in one style, unless it was made to keep us busy.
		after := func(c scriptLine, fits func(scriptLine) bool) int {
			k := sort.Search(len(at), func(k int) bool { return list[at[k]].start >= c.end-joinMs })
			for tries := 0; tries < 64 && k < len(at) && list[at[k]].start <= c.end+joinMs; tries, k = tries+1, k+1 {
				if i := at[k]; !gone[i] && list[i].start > c.start && fits(list[i]) {
					return i
				}
			}
			return -1
		}
		longer := func(c scriptLine) int {
			return after(c, func(d scriptLine) bool { return len(d.text) > len(c.text) && strings.HasPrefix(d.text, c.text) })
		}
		for _, i := range at {
			c := &list[i]
			for left := c.text; !gone[i]; {
				next := after(*c, func(d scriptLine) bool {
					return d.bitten && d.end-d.start < stepMs && len(d.text) < len(left) && strings.Contains(left, d.text)
				})
				// (The next message that is typed can begin with the same words.)
				if next < 0 || longer(list[next]) >= 0 {
					break
				}
				left, gone[next] = list[next].text, true
				c.end = max(c.end, list[next].end)
			}
		}
		for _, i := range at {
			if gone[i] {
				continue
			}
			row, places, flickers := []scriptLine{list[i]}, []int{i}, false
			for {
				c := row[len(row)-1]
				if !c.bitten && !c.pinned && c.role != Sign {
					break
				}
				next := longer(c)
				if next < 0 {
					break
				}
				flickers = flickers || list[next].start-c.start < stepMs
				row, places = append(row, list[next]), append(places, next)
			}
			if flickers {
				for _, i := range places {
					gone[i] = true
				}
				kept = append(kept, paced(row)...)
			}
		}
	}
	for i, l := range list {
		if !gone[i] {
			kept = append(kept, l)
		}
	}
	return kept
}

// paced picks what is shown of a row of captions that follow each other
// without a pause, each with the words of the one before it and more. Words
// are never shown before their time. They may come up to stepMs after it,
// so that no caption is followed by another sooner than that; and a word
// that is still being written is not shown until it is whole. A caption that
// stays for stepMs or more comes exactly when it should.
func paced(row []scriptLine) (out []scriptLine) {
	last := len(row) - 1
	stays := func(i int) bool { return i == last || row[i+1].start-row[i].start >= stepMs }
	now := row[0].start
	for i := 0; i <= last; {
		// If one that stays comes up soon, it is waited for.
		for k := i; k <= last && row[k].start < now+stepMs; k++ {
			if stays(k) {
				i, now = k, max(now, row[k].start)
				break
			}
		}
		c := row[i]
		if !stays(i) {
			c.text = strings.TrimSpace(wholeWords(c.text, row[i+1].text))
		}
		n := len(out)
		if c.text == "" || n > 0 && c.text == out[n-1].text {
			if i++; i <= last {
				now = max(now, row[i].start)
			}
			continue
		}
		if n > 0 {
			out[n-1].end = now
		}
		c.start, c.end = now, row[last].end
		out = append(out, c)
		// On to the one that is up when this one has been for long enough.
		now += stepMs
		for i++; i < last && row[i+1].start <= now; i++ {
		}
		if i <= last {
			now = max(now, row[i].start)
		}
	}
	return out
}
