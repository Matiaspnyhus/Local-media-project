package hwprobe

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The report is sent to whoever looks after the program, and may be looked at
// by others. It must not say whose PC it came from. What the drivers said is
// also the most telling part of it. So this file takes out what could name a
// person, and as little else as it can.
//
// Only free text is searched: what processes said, and the names Windows gives
// to things. Everything else in a report is a number or a word of this package.

const keptExtensions = `dll|exe|sys|mkv|mp4|ts|json`

var (
	// ffmpeg writes "[h264_nvenc @ 0x561c1ae74480]", on Windows without the 0x.
	atAddress  = regexp.MustCompile(` @ (0x)?[0-9A-Fa-f]{8,16}`)
	addressHex = regexp.MustCompile(`\b0x[0-9A-Fa-f]{9,16}\b`)
	bareHex    = regexp.MustCompile(`\b[0-9A-Fa-f]{12,16}\b`)
	hexLetter  = regexp.MustCompile(`[A-Fa-f]`)
	// A serial number, or one of Windows' long names for a device.
	longNumber = regexp.MustCompile(`\b[0-9A-Fa-f][0-9A-Fa-f-]{23,}\b`)
	netAddress = regexp.MustCompile(`\b(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}\b`)
	pathStart  = regexp.MustCompile(`(^|[^A-Za-z0-9:/])([A-Za-z]:[\\/]|\\\\[^\\\s]|/[^/\s]+/)`)
	pathStop   = regexp.MustCompile(`["'<>|*?]|: |$`)
	keptFile   = regexp.MustCompile(`(?i)[^\\/]+\.(` + keptExtensions + `)([^A-Za-z0-9.]|$)`)
)

// maxLine is where a line is cut off, and maxName a name.
const (
	maxLine = 300
	maxName = 80
)

// everyday are words that are not looked for although they may be part of a
// name: those the drivers and this package use themselves (beside the ones in
// its commands and lists), and those that name nobody. A PC that nobody ever
// named is called "LAPTOP-" and some letters by Windows itself, and "Laptop" is
// also a part of the name of the very card this test is for. And a sign-in may be
// called "The Kids", which is no reason to lose every line with "the" in it.
const everyday = `user users home temp test admin administrator guest default public owner windows win max min media film video movie
	nvidia intel amd geforce rtx gtx quadro tesla ti super mobile iris xe uhd hd plus pro arc radeon rx vega core gpu cpu graphics card display adapter driver
	laptop desktop notebook pc computer server workstation office family corporation inc system nt authority service local network microsoft
	a an the and of for with to in on or is it no not by from as at`

// cleaner knows the words that must not be in a report.
type cleaner struct {
	private []string
	own     map[string]bool
	// unsearchable is how many private words could not be looked for.
	unsearchable int
}

// newCleaner is told the names a report must not hold. Every word in them is
// looked for by itself.
func newCleaner(names []string) *cleaner {
	c := &cleaner{own: ownWords()}
	seen := map[string]bool{}
	for _, n := range names {
		for _, w := range wordsOf(n) {
			if seen[w] {
				continue
			}
			seen[w] = true
			if utf8.RuneCountInString(w) < 2 || c.own[w] {
				c.unsearchable++
			} else {
				c.private = append(c.private, w)
			}
		}
	}
	return c
}

// ownWords are the words of the report itself: those of every command, of the
// lists in this package, and everyday.
func ownWords() map[string]bool {
	own := map[string]bool{}
	add := func(s string) {
		for _, w := range wordsOf(s) {
			own[w] = true
		}
	}
	add(everyday)
	for _, words := range everyCommand() {
		for _, w := range words {
			add(w)
		}
	}
	for _, f := range failures {
		add(f.class)
		for _, w := range f.words {
			add(w)
		}
	}
	for _, w := range telling {
		add(w)
	}
	return own
}

// wordsOf splits text into words, in small letters.
func wordsOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !inWord(r) })
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// names returns what could name the person or the PC: the account the program
// runs under and the name shown for it, the folder of that account, and the
// name of the PC. What cannot be found out is left out.
func names() []string {
	all := namesAtHand()
	if u, err := user.Current(); err == nil {
		all = append(all, u.Username, u.Name, filepath.Base(u.HomeDir))
	}
	return all
}

// namesAtHand are those for which nobody has to be asked. (For the name that is
// shown for an account, Windows may ask another PC, which may be switched off.)
func namesAtHand() []string {
	all := []string{os.Getenv("USERNAME"), os.Getenv("USER"), os.Getenv("COMPUTERNAME"), os.Getenv("USERDOMAIN")}
	if h, err := os.UserHomeDir(); err == nil {
		all = append(all, filepath.Base(h))
	}
	if h, err := os.Hostname(); err == nil {
		all = append(all, h)
	}
	return all
}

// line cleans one line. ok is false when a private word was left in it: then
// the line has to go.
func (c *cleaner) line(b []byte) (clean string, ok bool) {
	s := readable(b)
	s = atAddress.ReplaceAllString(s, "")
	s = addressHex.ReplaceAllString(s, "[address]")
	s = longNumber.ReplaceAllString(s, "[number]")
	s = bareHex.ReplaceAllStringFunc(s, func(x string) string {
		if hexLetter.MatchString(x) {
			return "[address]"
		}
		return x // a plain number
	})
	s = netAddress.ReplaceAllString(s, "[address]")
	s = withoutPaths(s)
	if c.names(s) {
		return "", false
	}
	return shorten(s, maxLine), true
}

func shorten(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most])
	}
	return s
}

// readable makes text of what a process wrote. Programs on Windows do not agree
// on how letters outside English are written. Where they cannot be read, each
// becomes a question mark.
func readable(b []byte) string {
	if !utf8.Valid(b) {
		b = masked(b)
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, string(b))
}

// withoutPaths takes paths out and leaves "[path]". The name of a file at the
// end of one is kept if it ends like one that says something: a driver's part,
// or one of the test's own films. Where a path ends cannot always be told,
// because names of folders may have spaces in them. Then too much goes rather
// than too little.
func withoutPaths(s string) string {
	var out strings.Builder
	for {
		m := pathStart.FindStringSubmatchIndex(s)
		if m == nil {
			out.WriteString(s)
			return out.String()
		}
		at := m[4] // where the path itself begins
		out.WriteString(s[:at])
		out.WriteString("[path]")
		rest := s[at:]
		// (Looked for from the third character on: a drive has a colon too.)
		end := 2 + pathStop.FindStringIndex(rest[2:])[0]
		if f := keptFile.FindStringSubmatchIndex(rest[:end]); f != nil {
			out.WriteString(rest[f[0]:f[3]])
			end = f[3]
		}
		s = rest[end:]
	}
}

// names reports whether a private word is in the text, as a word by itself.
func (c *cleaner) names(s string) bool {
	s = strings.ToLower(s)
	for _, w := range c.private {
		// Where its letters could not be read there is a question mark for each
		// one that is not English, or for each byte of it.
		letters := strings.Map(func(r rune) rune {
			if r >= utf8.RuneSelf {
				return '?'
			}
			return r
		}, w)
		for _, looks := range []string{w, letters, string(masked([]byte(w)))} {
			for at := 0; ; at++ {
				i := strings.Index(s[at:], looks)
				if i < 0 {
					break
				}
				at += i
				before, _ := utf8.DecodeLastRuneInString(s[:at])
				after, _ := utf8.DecodeRuneInString(s[at+len(looks):])
				if !inWord(before) && !inWord(after) {
					return true
				}
			}
		}
	}
	return false
}

// masked has a question mark for every byte that is not plain English text.
func masked(b []byte) []byte {
	b = slices.Clone(b)
	for i := range b {
		if b[i] >= utf8.RuneSelf {
			b[i] = '?'
		}
	}
	return b
}

// name cleans a name that was read from the PC, such as a graphics card's. One
// that cannot be kept is empty.
func (c *cleaner) name(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, s)
	s, _ = c.line([]byte(strings.Join(strings.Fields(s), " ")))
	return shorten(s, maxName)
}

// number keeps a version or a date only if it is nothing else.
func number(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 40 || strings.Trim(s, "0123456789.-/") != "" {
		return ""
	}
	return s
}

// telling are parts of the lines worth keeping although nothing is wrong in
// them: where the drivers say what they really did. (Read in the source, the
// last three seen here.)
var telling = []string{"has Compute SM", "supports NVENC", "CUDA capable devices found", "Loaded Nvenc version", "Nvenc initialized", "mode enabled",
	"Lookahead enabled", "NVDEC capabilities", "format supported", "Using device ", "MFX session", "implementation version", "profile:", "GopPicSize",
	"IdrInterval", "TargetUsage", "RateControlMethod", "TargetKbps", "VDENC", "Using input frames context", "partial HW acceleration",
	"frames in, ", "frames decoded", "Stream mapping"}

// chatter marks the lines that are only kept when they are telling. A line
// without any mark did not come from ffmpeg itself, or came from an ffmpeg that
// was told to speak of errors only: both are worth keeping.
var chatter = []string{"[info]", "[verbose]", "[debug]", "[trace]"}

// How many lines are kept of a run that ended well, and of one that did not:
// so many from the beginning, and as many from the end.
const (
	keepGood = 12
	keepBad  = 20
)

// said cleans what a process said and keeps the lines worth keeping. Equal ones
// become one with a count. removed is how many had to go for a private word.
func (c *cleaner) said(lines [][]byte, well bool) (kept []string, removed int) {
	times := map[string]int{}
	for _, b := range lines {
		raw := string(b)
		has := func(w string) bool { return strings.Contains(raw, w) }
		if slices.ContainsFunc(chatter, has) && !slices.ContainsFunc(telling, has) {
			continue
		}
		s, ok := c.line(b)
		if !ok {
			removed++
			continue
		}
		if strings.TrimSpace(s) == "" {
			continue
		}
		if times[s]++; times[s] == 1 {
			kept = append(kept, s)
		}
	}
	if well && len(kept) > keepGood {
		kept = kept[:keepGood]
	}
	left := 0
	if len(kept) > 2*keepBad {
		left = len(kept) - 2*keepBad
		kept = append(kept[:keepBad:keepBad], kept[len(kept)-keepBad:]...)
	}
	for i, s := range kept {
		if n := times[s]; n > 1 {
			kept[i] = fmt.Sprintf("%s (%d times)", s, n)
		}
	}
	if left > 0 {
		kept = slices.Insert(kept, keepBad, fmt.Sprintf("(%d lines left out)", left))
	}
	return kept, removed
}
