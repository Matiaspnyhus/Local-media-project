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
// There are more ways to the same end. The outline and the shadow can be
// taken away, the letters can be given no width or no height, and in a line
// that is timed to music a syllable has another fill until it is sung,
// which can be one that is not seen.
//
// What is made of these instructions here is what the converter was seen to
// make of them, odd spellings included (TestFlattenHasWordsWhenTheyAreDrawn
// compares the two). Words that are cut away by a frame drawn round nothing
// ("\clip"), turned until they are seen from the side, or hidden by what
// their style says count as seen: those ways are not followed.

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

// maxTurns is how many changes of one thing are followed while a line is up.
// With more than that, it is taken to have been seen up to there. A sign
// that blinks has some dozens of changes.
const maxTurns = 60

// thing is one of those that decide whether letters are seen.
type thing int

const (
	fill   thing = iota
	unsung       // the fill, until the syllable it is in is sung
	outline
	shadow
	thickX // how thick the outline is, sideways
	thickY // and upwards
	fallsX // how far off the shadow falls, sideways
	fallsY // and downwards
	wide   // how wide the letters are
	high   // and how high
	things // how many there are
)

// hiders are the instructions that can take letters out of sight and bring
// them back: what each is about, and how far gone that is by the number it
// is given, from 0, not at all, to 255, wholly.
var hiders = []struct {
	name  string
	about []thing
	gone  func(said string) int
}{
	{"alpha", []thing{fill, unsung, outline, shadow}, seeThrough},
	{"1a", []thing{fill}, seeThrough},
	{"2a", []thing{unsung}, seeThrough},
	{"3a", []thing{outline}, seeThrough},
	{"4a", []thing{shadow}, seeThrough},
	{"bord", []thing{thickX, thickY}, noSize},
	{"xbord", []thing{thickX}, noSize},
	{"ybord", []thing{thickY}, noSize},
	{"shad", []thing{fallsX, fallsY}, noSize},
	{"xshad", []thing{fallsX}, noShift},
	{"yshad", []thing{fallsY}, noShift},
	{"fscx", []thing{wide}, noSize},
	{"fscy", []thing{high}, noSize},
}

// noSize is for what is there if it is larger than nothing.
func noSize(said string) int {
	if readNumber(said) > 0 {
		return 0
	}
	return 255
}

// noShift is for the shadow, which can fall to either side.
func noShift(said string) int {
	if readNumber(said) != 0 {
		return 0
	}
	return 255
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

// turn is a change that takes a while: something goes, or comes back, from
// one moment to another.
type turn struct {
	span
	into int
}

// course is how far gone something is while a line is up, from 0 to 255: at
// first, and after each of the turns it takes. The zero value has it there
// all the time.
type course struct {
	first  int
	turns  []turn
	gone   []span // when it is not seen, by the two above
	wholly []span // when there is nothing of it left at all
}

func (c *course) at(when float64) float64 {
	v := float64(c.first)
	for _, t := range c.turns {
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

// follow works out when something is gone, for a line that is up for dur.
func (c *course) follow(dur int64) {
	c.gone, c.wholly = nil, nil
	cuts := make([]int64, 0, 2*len(c.turns)+1)
	for _, t := range c.turns {
		cuts = append(cuts, t.from, t.to)
	}
	divide(cuts, dur, func(s span, middle float64) {
		v := c.at(middle)
		if v >= unseen {
			c.gone = join(c.gone, s)
		}
		if v >= 255 {
			c.wholly = join(c.wholly, s)
		}
	})
}

// look is how letters are drawn, as far as that decides whether they are
// seen. A line begins with the look its style gives it, which is taken to be
// one that can be seen: that is the zero value.
type look struct {
	of    [things]course
	fade  []span // when everything is faded out
	fades bool   // there was an instruction for that; a second does not count

	// In a line timed to music: how the syllable at this place is ("k", "kf"
	// or "ko"), when it is sung, and for how long.
	timing      string
	sung, lasts int64
	timed       bool // a number was given, so it is meant
}

// follow has the look be as an instruction says, for a line that is up for
// dur. over is the time the change takes, if the instruction is one of those
// in "\t(...)", which say what the letters turn into; otherwise it holds at
// once. It reports whether the instruction is one that has to do with
// whether letters are seen.
func (l *look) follow(tag string, over *span, dur int64) bool {
	for _, h := range hiders {
		said, ok := strings.CutPrefix(tag, h.name)
		if !ok {
			continue
		}
		said = argument(said)
		for _, t := range h.about {
			c := &l.of[t]
			switch {
			case said == "":
				// Without a number it is as the style has it, and that at
				// once, even in "\t(...)".
				*c = course{}
				continue
			case over == nil:
				*c = course{first: h.gone(said)}
			case len(c.turns) >= maxTurns:
				*c = course{turns: []turn{{*over, h.gone(said)}}}
			default:
				c.turns = append(c.turns, turn{*over, h.gone(said)})
			}
			c.follow(dur)
		}
		return true
	}
	switch {
	case strings.HasPrefix(tag, "fsc"):
		l.of[wide], l.of[high] = course{}, course{} // back to the size of the style
	case strings.HasPrefix(tag, "fad"):
		if gone, ok := readFade(tag, dur); ok && !l.fades {
			l.fade, l.fades = gone, true
		}
	case strings.HasPrefix(tag, "r"):
		l.of = [things]course{} // "\r": everything back to what the style says
	case strings.HasPrefix(tag, "k"), strings.HasPrefix(tag, "K"):
		l.sing(tag)
	default:
		return false
	}
	return true
}

// sing follows an instruction that times a syllable to music. It is sung
// when the ones before it have been, for as long as the instruction says, in
// hundredths of a second (for a second, if it does not say). Only "\kt" is
// another matter: it says when the next syllable is sung.
func (l *look) sing(tag string) {
	kind := tag[:1]
	if strings.HasPrefix(tag, "kf") || strings.HasPrefix(tag, "ko") || strings.HasPrefix(tag, "kt") {
		kind = tag[:2]
	}
	said := strings.TrimSpace(argument(tag[len(kind):]))
	ms := int64(readNumber(said) * 10)
	if said == "" {
		ms = 1000
	} else if said[0] >= '0' && said[0] <= '9' {
		l.timed = true
	}
	switch kind {
	case "kt":
		if said == "" {
			ms = 0
		}
		l.sung, l.lasts = ms, 0
		return
	case "K":
		kind = "kf" // the older name for it
	}
	l.timing, l.sung, l.lasts = kind, l.sung+l.lasts, ms
}

// redrawn is for letters that are drawn in another way than those before
// them. If both are in one syllable of a line timed to music, the converter
// counts all of the syllable's time as that of the first of them. The others
// are sung when it is over, at once.
func (l *look) redrawn() { l.sung, l.lasts = l.sung+l.lasts, 0 }

// drawnAs is the way letters are drawn, as far as a line's instructions have
// said: what the last one of each name asked for. What is not in it is as
// the line's style has it. Two of them that are equal are one way.
//
// (An instruction can ask for just what the style has already, for its own
// colour say. Styles are not looked into here, so that counts as another
// way.)
type drawnAs map[string]string

// drawnBy names the instructions that have letters drawn in another way. The
// longer names stand before those that they begin with.
var drawnBy = []string{"alpha", "xbord", "ybord", "xshad", "yshad", "blur", "bord", "shad", "fscx", "fscy", "fsc", "fsp",
	"frx", "fry", "frz", "fax", "fay", "1a", "2a", "3a", "4a", "1c", "2c", "3c", "4c", "be", "fn", "fr", "fs",
	"b", "c", "i", "p", "r", "s", "u"}

// say takes in an instruction. turns says that it is one of those in
// "\t(...)", so that letters only turn into what it asks for.
func (d drawnAs) say(tag string, turns bool) {
	begins := func(name string) bool { return strings.HasPrefix(tag, name) }
	// A fade, a frame and a place go for the whole line.
	at := slices.IndexFunc(drawnBy, begins)
	if at < 0 || slices.ContainsFunc([]string{"fad", "clip", "iclip", "pos", "pbo"}, begins) {
		return
	}
	names := drawnBy[at : at+1]
	what := strings.TrimSpace(argument(tag[len(names[0]):]))
	switch names[0] {
	case "r": // everything as the line's style has it, or the one named
		clear(d)
	case "alpha":
		names = []string{"1a", "2a", "3a", "4a"}
	case "bord":
		names = []string{"xbord", "ybord"}
	case "shad":
		names = []string{"xshad", "yshad"}
	case "c":
		names = []string{"1c"}
	case "fr":
		names = []string{"frz"}
	case "b", "i", "u", "s", "p", "be", "blur", "frx", "fry", "frz", "fax", "fay":
		// Not bold, not slanted, not turned: so nearly every style has it.
		if what == "0" && !turns {
			what = ""
		}
	}
	if turns {
		what = "turns into " + what
	}
	for _, name := range names {
		if what == "" {
			delete(d, name)
		} else {
			d[name] = what
		}
	}
}

// gone says when letters drawn this way are not seen, in a line that is up
// for dur. For letters that always are it is nil.
func (l *look) gone(dur int64) []span {
	gone := func(t thing) []span { return l.of[t].gone }
	body, edge := gone(fill), gone(outline)
	if l.timing != "" && (body != nil || gone(unsung) != nil) {
		// Up to when it is sung a syllable has the one fill, and then the
		// other. With "\kf" the second goes over it from one side to the
		// other while it is sung, and both are seen.
		until := l.sung
		if l.timing == "kf" {
			until += l.lasts
		}
		body = both(either(gone(unsung), stretch(until, dur, dur)), either(body, stretch(0, l.sung, dur)))
		if l.timing == "ko" {
			edge = either(edge, stretch(0, l.sung, dur)) // it has its outline only then
		}
	}
	if body != nil {
		thin := both(gone(thickX), gone(thickY))
		edge = either(edge, thin)
		shade := either(gone(shadow), both(gone(fallsX), gone(fallsY)))
		if thin != nil && l.timing != "kf" && l.timing != "ko" {
			// Without an outline, letters throw no shadow if their fill is
			// wholly gone. If it is all but gone they do, which makers of
			// signs know: "\1a&HFE&" is how they have a shadow by itself.
			shade = either(shade, both(thin, l.of[fill].wholly))
		}
		body = both(body, both(edge, shade))
	}
	return either(body, either(l.fade, either(gone(wide), gone(high))))
}

// stretch is what there is from one moment to another in the time that a line
// is up for dur, if there is anything.
func stretch(from, to, dur int64) []span {
	if from, to = max(from, 0), min(to, dur); from < to {
		return []span{{from, to}}
	}
	return nil
}

// divide cuts the time that a line is up at the given moments and calls do
// for each of the parts, with the moment in its middle. Between two moments
// at which something changes, the middle stands for all of the part: of what
// is only going, or coming, half is there.
func divide(cuts []int64, dur int64, do func(s span, middle float64)) {
	cuts = append(cuts, dur)
	slices.Sort(cuts)
	last := int64(0)
	for _, cut := range cuts {
		if cut = min(cut, dur); cut > last {
			do(span{last, cut}, float64(last+cut)/2)
			last = cut
		}
	}
}

// join adds a stretch of time to a list of which none begins later.
func join(list []span, s span) []span {
	if n := len(list) - 1; n >= 0 && list[n].to >= s.from {
		list[n].to = max(list[n].to, s.to)
		return list
	}
	return append(list, s)
}

// both is when two things are the case at once, given when each of them is.
func both(a, b []span) (list []span) {
	for len(a) > 0 && len(b) > 0 {
		if s := (span{max(a[0].from, b[0].from), min(a[0].to, b[0].to)}); s.from < s.to {
			list = append(list, s)
		}
		if a[0].to < b[0].to {
			a = a[1:]
		} else {
			b = b[1:]
		}
	}
	return list
}

// either is when at least one of two things is the case.
func either(a, b []span) (list []span) {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	for len(a) > 0 || len(b) > 0 {
		next := &a
		if len(a) == 0 || len(b) > 0 && b[0].from < a[0].from {
			next = &b
		}
		list, *next = join(list, (*next)[0]), (*next)[1:]
	}
	return list
}

// rest is when something is not the case while a line is up for dur.
func rest(a []span, dur int64) (list []span) {
	last := int64(0)
	for _, s := range a {
		if s.from > last {
			list = append(list, span{last, s.from})
		}
		last = s.to
	}
	if last < dur || len(a) == 0 {
		list = append(list, span{last, dur})
	}
	return list
}

// argument is what an instruction is given, out of what stands after its
// name. It can stand in brackets. (What comes after it there does no harm,
// as a number is read as far as it is one. A bracket at the end can belong
// to the "\t(...)" that the instruction is in. Spaces in front are left where
// they are: before "&HFF&" they matter.)
func argument(said string) string {
	if _, inside, ok := strings.Cut(said, "("); ok {
		said = strings.TrimLeft(inside, " \t")
	}
	return strings.TrimRight(said, ") \t")
}

// turnTime reads the times in front of the instructions in "\t(...)", given
// what stands after its bracket. There are two, or two and a third number
// that says how even the change is, or none, which means for as long as the
// line is up. (The second can be 0, which means until its end.) ok is false
// for more numbers than that, with which the converter leaves all of it.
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

// readFade reads the instruction that has everything after it fade in and
// out, and says when it is all gone. Only the long form, with seven numbers,
// can hide words for longer than it takes to fade in: as far see-through as
// the first of three says up to one moment, turning into the second up to
// another, and from a third to a fourth into the last. The short form has
// two, how long the words take to come and to go, and has them there all the
// time. ok is false for any other count, with which it is no instruction at
// all.
func readFade(tag string, dur int64) (gone []span, ok bool) {
	_, inside, _ := strings.Cut(tag, "(")
	inside, _, _ = strings.Cut(inside, ")")
	numbers := strings.Split(inside, ",")
	switch len(numbers) {
	case 7:
	case 2:
		return nil, true
	default:
		return nil, false
	}
	var through [3]float64
	for i := range through {
		through[i] = float64(int(readNumber(numbers[i])) & 0xFF)
	}
	at := make([]int64, 4, 5)
	for i := range at {
		at[i] = int64(readNumber(numbers[3+i]))
	}
	f0, f1, f2, f3 := float64(at[0]), float64(at[1]), float64(at[2]), float64(at[3])
	divide(at, dur, func(s span, when float64) {
		v := through[2]
		switch {
		case when < f0:
			v = through[0]
		case when < f1:
			v = through[0] + (through[1]-through[0])*(when-f0)/(f1-f0)
		case when < f2:
			v = through[1]
		case when < f3:
			v = through[1] + (through[2]-through[1])*(when-f2)/(f3-f2)
		}
		if v >= unseen {
			gone = join(gone, s)
		}
	})
	return gone, true
}

// readNumber reads the number that a text begins with, as the converter
// does: as far as it is one. One that cannot be read is 0, and so is one
// that the converter has no room for.
func readNumber(s string) float64 {
	s = strings.TrimSpace(s)
	end := 0
	sign := func() {
		if end < len(s) && (s[end] == '-' || s[end] == '+') {
			end++
		}
	}
	digits := func() bool {
		from := end
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		return end > from
	}
	sign()
	whole := digits()
	if end < len(s) && s[end] == '.' {
		end++
		whole = digits() || whole
	}
	if !whole {
		return 0
	}
	if number := end; end < len(s) && (s[end] == 'e' || s[end] == 'E') {
		end++
		if sign(); !digits() {
			end = number
		}
	}
	v, err := strconv.ParseFloat(s[:end], 64)
	if err != nil || v >= 1<<31 || v < -1<<31 {
		return 0
	}
	return v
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
	const (
		most    = 5000 // letters that come up by themselves; far beyond any sign
		longest = 500  // bytes in a word; far beyond any word
	)
	for _, p := range pieces {
		n := len(out) - 1
		if n < 0 || n > most || !splits(out[n].text, p.text) {
			out = append(out, p)
			continue
		}
		begins := len(strings.TrimRightFunc(out[n].text, inWord))
		if len(out[n].text)-begins > longest {
			out = append(out, p)
			continue
		}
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
