package subs

import (
	"bytes"
	"encoding/binary"
	"html"
	"sort"
	"strings"
	"unicode/utf8"
)

// Text tracks are not converted to WebVTT by ffmpeg. It would do it, but it
// reads every caption as text in today's encoding (UTF-8) and drops, with
// no more than a remark, each one that is not: a film put together from an
// old subtitle file lost its lines with accented letters that way, and
// when too few of a track's captions could be read ffmpeg gave up on the
// whole film, its other tracks included. A caption that does not say how
// long it stays it drops without even a remark.
//
// So the WebVTT file is written here, from ffmpeg's copy of the track (see
// copies.go). Nothing is lost on the way: a caption in the old Western
// European encoding is read as that, and one that does not say how long it
// stays is shown until the next one comes, or for a few seconds.

const (
	// maxTextBytes is the most a text track is read for. A film's whole
	// dialogue is a few hundred thousand bytes; this is what the program
	// has always allowed one subtitle.
	maxTextBytes = 32 << 20
	// openEndMs is the longest that a caption stays that does not say how
	// long it is to.
	openEndMs = 5000
)

// textTrack writes the WebVTT file for a text track from ffmpeg's copy of
// it. count is how many bytes of words it has taken so far.
type textTrack struct {
	cues  []vttCaption
	count int64
	lost  int
}

// add takes in a caption whose words are these lines.
func (t *textTrack) add(c caption, lines []string) error {
	if t.count += int64(len(c.data)); t.count > maxTextBytes {
		return errNotUsable
	}
	switch {
	case len(lines) == 0: // nothing to show
	case c.startMs == noTime:
		t.lost++
	default:
		t.cues = append(t.cues, vttCaption{startMs: c.startMs, endMs: c.startMs + c.lengthMs, lines: lines})
	}
	return nil
}

// writeTo writes the file.
func (t *textTrack) writeTo(path string) (facts, error) {
	// Those that do not say how long they stay do so until the next one
	// comes.
	starts := make([]int64, len(t.cues))
	for i, c := range t.cues {
		starts[i] = c.startMs
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })
	for i := range t.cues {
		if c := &t.cues[i]; c.endMs <= c.startMs {
			c.endMs = c.startMs + openEndMs
			if next := sort.Search(len(starts), func(k int) bool { return starts[k] > c.startMs }); next < len(starts) {
				c.endMs = min(c.endMs, starts[next])
			}
		}
	}
	file, firstMs := vttFile(t.cues)
	out, err := makeFile(path)
	if err != nil {
		return noFacts, err
	}
	_, err = out.Write(file)
	made := noFacts
	if made.size, err = out.finish(err); err != nil {
		return noFacts, err
	}
	made.FirstMs, made.lost = firstMs, t.lost
	return made, nil
}

// writeText writes the WebVTT file for a text track of an MKV file, or of
// any other but an MP4 file.
func writeText(from, to string) (facts, error) {
	in, length, err := openCopy(from)
	if err != nil {
		return noFacts, err
	}
	defer in.Close()
	// Which format it is in decides how its words are read.
	formats := map[string]func([]byte) []string{"S_TEXT/UTF8": srtLines, "S_TEXT/ASCII": srtLines,
		"D_WEBVTT/SUBTITLES": vttLines, "S_TEXT/WEBVTT": vttLines}
	var t textTrack
	about, err := readCopy(in, length, func(about *mksAbout, c caption) error {
		lines := formats[about.codec]
		if lines == nil {
			return errNotUsable
		}
		return t.add(c, lines(c.data))
	})
	if err != nil {
		return noFacts, err
	}
	if formats[about.codec] == nil {
		return noFacts, errNotUsable // the same, for a track without captions
	}
	return t.writeTo(to)
}

// writeMovText writes the WebVTT file for the text track of an MP4 file,
// from the two files it is copied out as: raw holds the captions, list
// their times (see readRaw).
func writeMovText(raw, list, to string) (facts, error) {
	in, length, err := openCopy(raw)
	if err != nil {
		return noFacts, err
	}
	defer in.Close()
	times, _, err := openCopy(list)
	if err != nil {
		return noFacts, err
	}
	defer times.Close()
	var t textTrack
	if err := readRaw(in, length, times, func(c caption) error {
		lines, whole := movLines(c.data)
		if !whole {
			t.lost++
		}
		return t.add(c, lines)
	}); err != nil {
		return noFacts, err
	}
	return t.writeTo(to)
}

// movLines turns one caption of an MP4 file's text track into the lines of
// a WebVTT caption. The caption is the length of its words, the words, and
// after them perhaps a few boxes about how they are to look; the one that
// says which of them are bold, italic or underlined is gone by. It is not
// whole if its words are not all there; what is there of them is still
// returned.
//
// (A caption without words stands for a stretch of the film without one.
// But one that says it has no words, and then has something that is not a
// box either, is what an empty place in a film's file looks like: zeros
// where its words were.)
func movLines(b []byte) (lines []string, whole bool) {
	if len(b) == 0 {
		return nil, true
	}
	if len(b) < 2 {
		return nil, false
	}
	n := int(binary.BigEndian.Uint16(b))
	words := b[2:]
	if n > len(words) {
		return srtLines(words), false
	}
	words, rest := words[:n], words[n:]
	whole = !bytes.Contains(bytes.TrimSuffix(words, []byte{0}), []byte{0, 0})
	text := []rune(string(captionText(words)))
	// Each entry of the box: from which character to before which one, a
	// font's number, the marks, a size and a colour.
	at := map[int]string{}
	for len(rest) >= 8 {
		size := int(binary.BigEndian.Uint32(rest))
		if size < 8 || size > len(rest) {
			break
		}
		box := rest[8:size]
		if string(rest[4:8]) == "styl" && len(box) >= 2 {
			for box = box[2:]; len(box) >= 12; box = box[12:] {
				from, to := int(binary.BigEndian.Uint16(box)), int(binary.BigEndian.Uint16(box[2:]))
				if from >= to || to > len(text) {
					continue
				}
				for i, tag := range []string{"b", "i", "u"} {
					if box[6]&(1<<i) != 0 {
						// One tag inside the other, so those that end where
						// others begin come first there.
						at[from] += "<" + tag + ">"
						at[to] = "</" + tag + ">" + at[to]
					}
				}
			}
		}
		rest = rest[size:]
	}
	if n == 0 && len(rest) > 0 {
		return nil, false
	}
	if len(at) == 0 {
		return srtLines([]byte(string(text))), whole
	}
	var out strings.Builder
	for i, r := range text {
		out.WriteString(at[i])
		out.WriteRune(r)
	}
	out.WriteString(at[len(text)])
	return srtLines([]byte(out.String())), whole
}

// srtLines turns the words of one caption of a SubRip or plain text track
// into the lines of a WebVTT caption.
//
// Such text is mostly just text. It may mark words as italic, bold or
// underlined the way web pages do, which WebVTT does too; anything else
// written that way (a colour, a font) is left out, as are the instructions
// borrowed from styled tracks ("{\an8}" puts a line at the top). Some of it
// was taken from web pages with single characters written by their names
// ("&amp;"), and those are read as what they stand for. What is left is
// written so that no "<" or "&" in it means anything to WebVTT.
func srtLines(words []byte) []string {
	text := string(captionText(words))
	var b strings.Builder
	for i := 0; i < len(text); {
		switch c := text[i]; c {
		case '{':
			if end := strings.IndexByte(text[i:], '}'); end > 0 && strings.HasPrefix(text[i:], `{\`) {
				i += end + 1
				continue
			}
			b.WriteByte(c)
		case '<':
			if name, n := markupTag(text[i:]); n > 0 {
				switch name {
				case "i", "b", "u", "/i", "/b", "/u":
					b.WriteString("<" + name + ">")
				case "br", "br/":
					b.WriteByte('\n')
				}
				i += n
				continue
			}
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '&':
			if sign, n := namedSign(text[i:]); n > 0 {
				b.WriteString(meantAsIs.Replace(sign))
				i += n
				continue
			}
			b.WriteString("&amp;")
		default:
			b.WriteByte(c)
		}
		i++
	}
	return ownLines(b.String())
}

// meantAsIs writes the characters that mean something to WebVTT so that they
// are shown.
var meantAsIs = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// namedSign looks at text that begins with "&" and says whether it begins
// with a character written by its name or its number, as web pages write
// them ("&amp;", "&nbsp;", "&#39;", "&#x27;"). It returns the character, and
// how much of the text its name takes up; that is 0 if this "&" is just an
// "&", as in "Q&A" or "Tom & Jerry;".
func namedSign(text string) (sign string, length int) {
	end := strings.IndexByte(text[:min(len(text), 40)], ';')
	if end < 2 {
		return "", 0
	}
	sign = html.UnescapeString(text[:end+1])
	// A name stands for one character, now and then for two. If more came of
	// it, it is not one that is known. (Of "&copyright;" the first half is.)
	// Nor is a number that no character has.
	if utf8.RuneCountInString(sign) > 2 || strings.ContainsRune(sign, utf8.RuneError) {
		return "", 0
	}
	return sign, end + 1
}

// markupTag looks at text that begins with "<" and says whether it begins
// with a tag as web pages write them ("<i>", "</font>", "<font
// color=red>"). It returns the tag's name in small letters, with the stroke
// in front if it has one, and how much of the text the tag takes up; that
// is 0 if this "<" is just a "<", as in "1 < 2" or "<3".
func markupTag(text string) (name string, length int) {
	end := strings.IndexAny(text[1:], "<>\r\n")
	if end < 0 || text[1+end] != '>' || end > 200 {
		return "", 0
	}
	inside := text[1 : 1+end]
	name, _, _ = strings.Cut(inside, " ")
	letters := strings.TrimPrefix(strings.TrimSuffix(name, "/"), "/")
	if letters == "" || !isLetter(letters[0]) {
		return "", 0
	}
	for i := 0; i < len(letters); i++ {
		if !isLetter(letters[i]) && (letters[i] < '0' || letters[i] > '9') {
			return "", 0
		}
	}
	return strings.ToLower(name), end + 2
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// vttLines turns one caption of a WebVTT track, as ffmpeg copies it out of
// an MKV file, into the lines of a WebVTT caption. The caption begins with
// two lines that are not words (a name for it, and where on the screen to
// put it), and the rest is written as WebVTT already.
func vttLines(words []byte) []string {
	text := string(captionText(words))
	for skip := 0; skip < 2; skip++ {
		_, rest, found := strings.Cut(text, "\n")
		if !found {
			break
		}
		text = rest
	}
	// The one thing that may not stand in a caption is the arrow that
	// separates a caption's two times.
	return ownLines(strings.ReplaceAll(text, "-->", "--&gt;"))
}

// ownLines splits text into its lines and leaves out the empty ones: in
// WebVTT an empty line ends the caption. Characters that stand for no
// letter are left out too.
func ownLines(text string) []string {
	var lines []string
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(oneLine(line)); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
