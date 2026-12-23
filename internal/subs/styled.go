package subs

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// A styled track is kept as the kind of text file such subtitles are made
// as, a script: first what goes for all of it (among that the styles its
// lines are written in), then its lines. A film holds the same in two
// places, the first part once and each line where it is spoken, so the
// script is put together again here.
//
// The file is what the converter is later given to draw with, and it is
// particular about what it takes (tried on both versions this program is
// used with):
//
//   - The file has to begin with "[Script Info]", spelt just so. Without
//     it the converter refuses the file, and a film that is to be converted
//     with it does not play at all. (With the words in small letters it
//     takes the file and draws nothing.)
//   - Every line has to be in today's encoding (UTF-8), or the whole file is
//     refused in the same way.
//   - The fields of a line have to be in the usual order, whatever the
//     script says about their order, and the first of them must not be
//     empty.
//
// So a script is always written in that form here, whatever the film's was
// like.

// scriptHead is all of a script but its lines.
type scriptHead struct {
	info   []string // what is under "[Script Info]"
	others []string // every other section but the lines', each beginning with its name
	// events is what stood among the lines without being one of the film's:
	// the maker's notes ("Comment:"), and now and then a line that was left
	// there.
	events []string
	old    bool // it is of the older form of such scripts, SSA
}

// readHead reads the part of a script that comes before its lines, as a
// film keeps it. If the script is whole, its lines are among events.
//
// Lines, and the notes among them, are taken wherever they stand, as the
// converter does: scripts turn up with their headings missing or misspelt.
func readHead(raw []byte) scriptHead {
	var h scriptHead
	in := &h.info // whatever comes before the first section is taken for its beginning
	order := usualOrder
	plus, packed := false, false
	eachLine(string(decodeText(raw)), func(line string) {
		line = strings.TrimRight(oneLine(line), " \t")
		bare := strings.TrimSpace(line)
		switch {
		case bare == "":
			return
		case bare[0] == '[' && bare[len(bare)-1] == ']':
			in, packed = &h.others, false
			switch strings.ToLower(bare) {
			case "[script info]":
				in = &h.info
				return
			case "[events]":
				in = &h.events
				return
			case "[fonts]", "[graphics]":
				// Files kept inside the script, written as text that means
				// nothing.
				packed = true
			case "[v4+ styles]":
				plus = true
			case "[v4 styles]":
				h.old = true
			}
			if len(h.others) > 0 {
				bare = "\n" + bare // an empty line between two sections
			}
			h.others = append(h.others, bare)
			return
		case packed:
			*in = append(*in, line)
			return
		}
		key, value, _ := strings.Cut(line, ":")
		name := map[string]string{"dialogue": "Dialogue: ", "comment": "Comment: "}[strings.ToLower(strings.TrimSpace(key))]
		if name != "" {
			if fields, ok := order.usual(value); ok {
				h.events = append(h.events, name+fields)
				return
			}
		} else if strings.EqualFold(strings.TrimSpace(key), "format") {
			// What the script's own lines are like. A line saying what they
			// are like as they are written here takes its place.
			if o, ok := readOrder(value); ok {
				order = o
				return
			}
		}
		*in = append(*in, line)
	})
	h.old = h.old && !plus
	return h
}

// writeTo writes the beginning of the script file, down to where its lines
// begin.
func (h scriptHead) writeTo(w io.Writer) error {
	var b strings.Builder
	b.WriteString("[Script Info]\n")
	for _, line := range h.info {
		b.WriteString(line + "\n")
	}
	if len(h.others) > 0 {
		b.WriteString("\n" + strings.Join(h.others, "\n") + "\n")
	}
	first := "Layer"
	if h.old {
		first = "Marked"
	}
	b.WriteString("\n[Events]\nFormat: " + first + ", Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for _, line := range h.events {
		b.WriteString(line + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// firstMs is when the first of the lines that stand in the heading is
// shown, or -1.
func (h scriptHead) firstMs() int64 {
	first := int64(-1)
	for _, line := range h.events {
		if value, ok := strings.CutPrefix(line, "Dialogue: "); ok {
			if parts := strings.SplitN(value, ",", 3); len(parts) == 3 {
				if ms, ok := assTime(parts[1]); ok && (first < 0 || ms < first) {
					first = ms
				}
			}
		}
	}
	return first
}

// writeStyled writes the script of a styled track from ffmpeg's copy of it.
//
// A line is in the film where it is spoken, with its place in the script
// beside it, and that is where it is put back: of two lines shown at once,
// the later in the script is drawn over the earlier. (Numbers that are used
// twice are no hindrance; films joined from two parts have them.)
//
// A line with no time to be shown in is kept as it is: makers of scripts
// leave themselves marks that way. One that does not have the nine fields a
// line has cannot be told what it is, and is counted as lost.
func writeStyled(from, to string) (facts, error) {
	in, length, err := openCopy(from)
	if err != nil {
		return noFacts, err
	}
	defer in.Close()
	// A heavily styled script runs to hundreds of thousands of lines and a
	// hundred megabytes. Only where each line lies is kept in mind.
	type place struct{ order, at, size, start, end int64 }
	var lines []place
	made := noFacts
	var last int64
	about, err := readCopy(in, length, func(_ *mksAbout, c caption) error {
		order, _, ok := blockFields(c.data)
		if !ok {
			if len(bytes.TrimSpace(c.data)) > 0 {
				made.lost++
			}
			return nil
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(order), 10, 64); err == nil {
			last = n
		}
		start := max(c.startMs, 0)
		lines = append(lines, place{order: last, at: c.at, size: int64(len(c.data)), start: start, end: max(c.startMs+c.lengthMs, start)})
		if made.FirstMs < 0 || start < made.FirstMs {
			made.FirstMs = start
		}
		return nil
	})
	if err != nil {
		return noFacts, err
	}
	if about.codec != "S_TEXT/ASS" && about.codec != "S_TEXT/SSA" {
		return noFacts, errNotUsable
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].order < lines[j].order })

	head := readHead(about.private)
	if ms := head.firstMs(); ms >= 0 && (made.FirstMs < 0 || ms < made.FirstMs) {
		made.FirstMs = ms
	}
	out, err := makeFile(to)
	if err != nil {
		return noFacts, err
	}
	err = head.writeTo(out)
	var b []byte
	for _, l := range lines {
		if err != nil {
			break
		}
		if int64(cap(b)) < l.size {
			b = make([]byte, l.size)
		}
		b = b[:l.size]
		if _, rerr := in.ReadAt(b, l.at); rerr != nil {
			err = errNotWhole
			break
		}
		_, fields, _ := blockFields(b)
		_, err = fmt.Fprintf(out, "Dialogue: %s,%s,%s,%s\n", fields[0], assClock(l.start), assClock(l.end), strings.Join(fields[1:], ","))
	}
	made.size, err = out.finish(err)
	if err != nil {
		return noFacts, err
	}
	return made, nil
}

// blockFields takes a line apart as a film holds it: its place in the
// script, and then its fields but for the two times, which the film keeps
// for itself: layer, style, name, three margins, effect, and all the rest
// is text.
func blockFields(block []byte) (order string, fields []string, ok bool) {
	parts := strings.SplitN(string(captionText(block)), ",", 9)
	if len(parts) < 9 {
		return "", nil, false
	}
	return parts[0], tidyFields(parts[1:]), true
}

// tidyFields makes a line's fields fit to be written: each on one line, the
// first a number, and nothing in any that the converter would refuse.
func tidyFields(fields []string) []string {
	for i, f := range fields {
		if i < len(fields)-1 {
			fields[i] = strings.TrimSpace(oneLine(f))
			continue
		}
		// A line break within the text is written as an instruction.
		f = strings.TrimRight(f, "\r\n")
		if strings.ContainsAny(f, "\r\n") {
			f = strings.NewReplacer("\r\n", `\N`, "\r", `\N`, "\n", `\N`).Replace(f)
		}
		fields[i] = oneLine(f)
	}
	if fields[0] == "" {
		fields[0] = "0"
	}
	return fields
}

// oneLine leaves out of a text what cannot stand in a line of a script:
// line breaks and the other characters that stand for no letter, and the
// one that the converter does not take for a character (U+FFFE).
func oneLine(s string) string {
	bad := func(r rune) bool { return r < 0x20 && r != '\t' || r == 0x7F || r == 0xFFFE }
	if strings.IndexFunc(s, bad) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if bad(r) {
			return -1
		}
		return r
	}, s)
}

// eachLine calls fn for every line of a text. A line ends the Unix way, the
// Windows way or the old Mac way. (A heavily styled script runs to tens of
// megabytes, so it is gone through as it lies and not copied about.)
func eachLine(text string, fn func(line string)) {
	for len(text) > 0 {
		var line string
		if i := strings.IndexAny(text, "\r\n"); i < 0 {
			line, text = text, ""
		} else {
			line = text[:i]
			if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			text = text[i+1:]
		}
		fn(line)
	}
}

// assClock writes a time as scripts have it, to the nearest hundredth of a
// second: "1:02:03.45".
func assClock(ms int64) string {
	c := (max(ms, 0) + 5) / 10
	return fmt.Sprintf("%d:%02d:%02d.%02d", c/360000, c/6000%60, c/100%60, c%100)
}

// fieldOrder says where in a script's lines each of the ten usual fields
// is, for a script that has them in an order of its own.
type fieldOrder struct {
	count int     // how many fields a line has
	at    [10]int // where each usual field is; -1 for one the script does not have
}

// The usual fields, in their usual order, by the names scripts give them.
var usualFields = [10][]string{{"layer", "marked"}, {"start"}, {"end"}, {"style"}, {"name", "actor"},
	{"marginl"}, {"marginr"}, {"marginv"}, {"effect"}, {"text"}}

var usualOrder = fieldOrder{count: 10, at: [10]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}}

// readOrder reads the line in which a script says what its fields are. It
// is not ok if there is no telling when a line is shown, or if the text is
// not the last field: the text can have commas in it, so nothing could be
// found after it.
func readOrder(format string) (fieldOrder, bool) {
	names := strings.Split(format, ",")
	o := fieldOrder{count: len(names)}
	for i, called := range usualFields {
		o.at[i] = -1
		for j, name := range names {
			for _, c := range called {
				if strings.EqualFold(strings.TrimSpace(name), c) {
					o.at[i] = j
				}
			}
		}
	}
	return o, o.at[1] >= 0 && o.at[2] >= 0 && o.at[9] == len(names)-1
}

// usual returns the fields of a line, given in this order, in the usual
// one, with its times written the usual way.
func (o fieldOrder) usual(value string) (string, bool) {
	parts := strings.SplitN(value, ",", o.count)
	if len(parts) < o.count {
		return "", false
	}
	var fields [10]string
	for i, at := range o.at {
		if at >= 0 {
			fields[i] = parts[at]
		}
	}
	start, ok1 := assTime(fields[1])
	end, ok2 := assTime(fields[2])
	if !ok1 || !ok2 {
		return "", false
	}
	for i := 0; i < 9; i++ {
		fields[i] = strings.TrimSpace(fields[i])
	}
	if fields[0] == "" {
		fields[0] = "0"
	}
	for i := 5; i <= 7; i++ {
		if fields[i] == "" {
			fields[i] = "0"
		}
	}
	fields[1], fields[2] = assClock(start), assClock(end)
	return strings.Join(fields[:], ","), true
}

// Script puts a styled script (an ".ass" or ".ssa" file, in whatever
// encoding) into the form Extract writes those of a film in, which is the
// only one the converter can be relied on to draw with: see the beginning
// of this file. It is for the files that lie beside a film. A film that is
// converted with one of those as it is does not play if a single line of it
// is in an old encoding.
//
// A file that is no such script gives one without lines.
func Script(raw []byte) []byte {
	var b bytes.Buffer
	if err := readHead(raw).writeTo(&b); err != nil {
		return nil // writing to memory does not fail
	}
	return b.Bytes()
}
