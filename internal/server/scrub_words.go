package server

import (
	"strings"
	"unicode"
)

// How a person's name is known in the name of a file, whatever it has grown
// together with: "Tobias2019.mp4", "BirthdayTobias.mp4".

// marked lists the letters that come with a mark on them, by the letter that
// is left without it. A file's name may hold either such a letter or the
// plain one with the mark behind it, as names written on a Mac do; the two
// look the same. (Letters such as ø and ß are letters of their own.)
var marked = func() map[rune]rune {
	out := map[rune]rune{}
	for plain, all := range map[rune]string{
		'a': "àáâãäåāăąǎǟǡǻȁȃȧḁạảấầẩẫậắằẳẵặ",
		'b': "ḃḅḇ",
		'c': "çćĉċčḉ",
		'd': "ďḋḍḏḑḓ",
		'e': "èéêëēĕėęěȅȇȩḕḗḙḛḝẹẻẽếềểễệ",
		'f': "ḟ",
		'g': "ĝğġģǧǵḡ",
		'h': "ĥȟḣḥḧḩḫẖ",
		'i': "ìíîïĩīĭįǐȉȋḭḯỉị",
		'j': "ĵǰ",
		'k': "ķǩḱḳḵ",
		'l': "ĺļľḷḹḻḽ",
		'm': "ḿṁṃ",
		'n': "ñńņňǹṅṇṉṋ",
		'o': "òóôõöōŏőơǒǫǭȍȏȫȭȯȱṍṏṑṓọỏốồổỗộớờởỡợ",
		'p': "ṕṗ",
		'r': "ŕŗřȑȓṙṛṝṟ",
		's': "śŝşšșṡṣṥṧṩ",
		't': "ţťțṫṭṯṱẗ",
		'u': "ùúûüũūŭůűųưǔǖǘǚǜȕȗṳṵṷṹṻụủứừửữự",
		'v': "ṽṿ",
		'w': "ŵẁẃẅẇẉẘ",
		'x': "ẋẍ",
		'y': "ýÿŷȳẏẙỳỵỷỹ",
		'z': "źżžẑẓẕ",
		'æ': "ǣǽ",
		'ø': "ǿ",
		'ſ': "ẛ",
		'ʒ': "ǯ",
		'α': "ά",
		'ε': "έ",
		'η': "ή",
		'ι': "ΐίϊ",
		'ο': "ό",
		'υ': "ΰϋύ",
		'ω': "ώ",
		'г': "ѓ",
		'е': "ѐё",
		'и': "йѝ",
		'к': "ќ",
		'у': "ў",
		'і': "ї",
	} {
		for _, r := range all {
			out[r] = plain
		}
	}
	return out
}()

// plain is a word as it is compared: in small letters, without the marks.
func plain(word string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsMark(r) {
			return -1
		}
		r = unicode.ToLower(r)
		if p, ok := marked[r]; ok {
			return p
		}
		return r
	}, word)
}

// parts cuts a word where another one seems to begin in the middle of it:
// between a letter and a digit, before a capital letter that follows a small
// one, and before the last of several capitals that a small one follows
// ("DVDTobias"). Put together again they are the word.
func parts(word string) []string {
	var out []string
	from := 0
	cut := func(at int) {
		if at > from {
			out = append(out, word[from:at])
			from = at
		}
	}
	var before, last rune // the two letters or digits before this one
	lastAt := 0
	for at, r := range word {
		if unicode.IsMark(r) {
			continue
		}
		switch {
		case last == 0:
		case unicode.IsDigit(r) != unicode.IsDigit(last), unicode.IsUpper(r) && unicode.IsLower(last):
			cut(at)
		case unicode.IsLower(r) && unicode.IsUpper(last) && unicode.IsUpper(before):
			cut(lastAt)
		}
		before, last, lastAt = last, r, at
	}
	return append(out, word[from:])
}

// addName notes each word of somebody's name. Digits at the ends of one are
// left out as well: whoever signs in as "tobias89" is called Tobias.
func (c scrubber) addName(name string) {
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return !inWord(r) }) {
		for _, w := range []string{plain(word), strings.TrimFunc(plain(word), unicode.IsDigit)} {
			// One letter by itself says nobody's name, and is all over any
			// text.
			if len([]rune(w)) > 1 {
				c.names[w] = true
			}
		}
	}
}

// isName reports whether a word is one of somebody's name, or that with an s
// at its end.
func (c scrubber) isName(word string) bool {
	w := plain(word)
	return c.names[w] || c.names[strings.TrimSuffix(w, "s")]
}

// word is one word without the names in it.
func (c scrubber) word(w string) string {
	if c.isName(w) {
		return "[name]"
	}
	p := parts(w)
	if len(p) == 1 {
		return w
	}
	const longest = 4 // the parts that one name can have ("McDonald2")
	var out strings.Builder
	for i := 0; i < len(p); {
		n := min(longest, len(p)-i)
		for ; n > 0; n-- {
			// (A number by itself is nobody's name.)
			if some := strings.Join(p[i:i+n], ""); c.isName(some) && strings.ContainsFunc(some, unicode.IsLetter) {
				break
			}
		}
		if n == 0 {
			out.WriteString(p[i])
			i++
			continue
		}
		out.WriteString("[name]")
		i += n
	}
	return out.String()
}
