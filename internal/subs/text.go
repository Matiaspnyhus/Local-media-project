package subs

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// captionText turns the bytes of one caption into UTF-8 text (see
// decodeText).
//
// Some programs that put a film together end every caption with a zero
// byte, as text is kept in memory. In a caption of a few letters that one
// zero is enough to make it look like text of two bytes a letter, so it is
// taken off first.
func captionText(raw []byte) []byte {
	if bare := bytes.TrimRight(raw, "\x00"); !bytes.Contains(bare, []byte{0}) {
		raw = bare
	}
	return decodeText(raw)
}

// decodeText turns a subtitle file's bytes into UTF-8 text. They come in
// whatever encoding their maker's computer used: UTF-8 (with or without a
// marker at the start), UTF-16 (likewise), or the old Western European one.
//
// A file is not always in one encoding from beginning to end: lines from
// two others can have been put together in it. So where it is not UTF-8
// throughout, each line is judged by itself (see mended), and one that
// cannot be told apart that way is taken for what most of the file is.
//
// This and the functions it uses are the server's own (they are in
// internal/server/subtitles.go), copied so that this package does not need
// the server. Judging line by line is new here.
func decodeText(raw []byte) []byte {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		raw = raw[3:]
	} else if bigEnd, mark, ok := inTwoBytes(raw); ok {
		raw = raw[mark:]
		u := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			if bigEnd {
				u = append(u, uint16(raw[i])<<8|uint16(raw[i+1]))
			} else {
				u = append(u, uint16(raw[i+1])<<8|uint16(raw[i]))
			}
		}
		return []byte(string(utf16.Decode(u)))
	}
	if utf8.Valid(raw) {
		return raw
	}
	groups, stray := accents(raw)
	out := make([]byte, 0, len(raw)+2*stray)
	for len(raw) > 0 {
		end := bytes.IndexAny(raw, "\r\n") + 1
		if end == 0 {
			end = len(raw)
		}
		out = append(out, mended(raw[:end], groups > stray)...)
		raw = raw[end:]
	}
	return out
}

// inTwoBytes reports whether raw is text saved two bytes a letter (UTF-16),
// which of the two bytes comes first, and how long the mark at its start is
// that says so: 0 when it has none.
//
// Without the mark it is told by its zero bytes. A subtitle file is full
// of digits, punctuation and line breaks whatever language it is in. Two
// bytes a letter, each of those has a zero for one of its two bytes,
// always on the same side. Text in any encoding of one byte a letter, or
// in UTF-8, has no zero bytes at all.
func inTwoBytes(raw []byte) (bigEnd bool, mark int, ok bool) {
	switch {
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}):
		return false, 2, true
	case bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		return true, 2, true
	}
	start := raw[:min(len(raw), 4096)&^1] // the start of the file is enough to tell by
	var first, second int                 // zero bytes that are the first, and the second, of their pair
	for i, c := range start {
		if c != 0 {
			continue
		}
		if i%2 == 0 {
			first++
		} else {
			second++
		}
	}
	// A quarter of the letters at least, and nearly all on one side. (Four
	// bytes a letter has its zeros on both sides, and is not read here.)
	pairs := len(start) / 2
	switch {
	case second > 0 && second*4 >= pairs && first*4 <= second:
		return false, 0, true
	case first > 0 && first*4 >= pairs && second*4 <= first:
		return true, 0, true
	}
	return false, 0, false
}

// mended reads a line that may not be UTF-8 throughout. Nearly always such a
// line is in the old Western European encoding, and all of it is read as
// that. It can also be UTF-8 with a few stray bytes in it. Read as the old
// encoding, every accented letter of such a line would become two wrong
// ones. The two are told apart by counting (see accents): where the letters
// that are good UTF-8 outnumber the bytes that are not, the line is UTF-8,
// and only its stray bytes are read as the old encoding. With as many of
// the one as of the other, likely decides.
func mended(line []byte, likely bool) []byte {
	groups, stray := accents(line)
	switch {
	case stray == 0:
		return line
	case groups < stray, groups == stray && !likely:
		return fromWindows1252(line)
	}
	out := make([]byte, 0, len(line)+2*stray)
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRune(line[i:])
		if r == utf8.RuneError && n == 1 {
			out = append(out, fromWindows1252(line[i:i+1])...)
		} else {
			out = append(out, line[i:i+n]...)
		}
		i += n
	}
	return out
}

// accents counts the letters outside the plain English ones that are good
// UTF-8, and the bytes that are not. In UTF-8 such a letter is a group of
// bytes of a form the old encoding gives rise to only by chance ("ß…" is
// one such pair).
func accents(raw []byte) (groups, stray int) {
	for i := 0; i < len(raw); {
		r, n := utf8.DecodeRune(raw[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			stray++
		case n > 1:
			groups++
		}
		i += n
	}
	return groups, stray
}

// fromWindows1252 reads bytes as the old Western European encoding
// (Windows-1252), in which every byte is one character.
func fromWindows1252(raw []byte) []byte {
	var b strings.Builder
	for _, c := range raw {
		if c >= 0x80 && c <= 0x9F {
			b.WriteRune(cp1252[c-0x80])
		} else {
			b.WriteRune(rune(c))
		}
	}
	return []byte(b.String())
}

var cp1252 = [32]rune{0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178}

// clip makes text a film says about itself fit to keep and to show: on one
// line, with single spaces, and of a length worth keeping. A file can
// claim a title of any size with anything in it.
func clip(s string) string {
	const most = 200
	s = strings.ToValidUTF8(s, "�")
	// The marks that turn the direction of writing round are left out:
	// they would turn round whatever is shown after the title too.
	s = strings.Map(func(r rune) rune {
		if turnsWriting(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most])
}

// turnsWriting says whether a character is one of the invisible marks that
// set the direction text is written in, for all that follows them. (Hebrew
// and Arabic need none of these to read right.) The mark some files begin
// with (U+FEFF) is counted with them: it is as invisible and as out of
// place.
func turnsWriting(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 || r == 0xFEFF
}

// The shape of a language's code as films give it: two or three letters
// ("en", "nor"), sometimes with more after hyphens ("pt-br", "zh-hant").
var languageShape = regexp.MustCompile(`^[a-z]{2,8}(-[a-z0-9]{1,8})*$`)

// language tidies what a film calls a track's language. Anything that does
// not have the shape of a language's code is dropped, and so is "und",
// which is how films say they do not know. What is kept is letters, digits
// and hyphens only, so nothing a later step does with it can go wrong.
//
// A TV recording can have one track that names its language several times,
// once for each sort of viewer it is meant for ("eng,eng": for everybody,
// and for the hard of hearing). The first is taken.
func language(said string) string {
	said, _, _ = strings.Cut(said, ",")
	l := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(said)), "_", "-")
	if l == "und" || len(l) > 35 || !languageShape.MatchString(l) {
		return ""
	}
	return l
}
