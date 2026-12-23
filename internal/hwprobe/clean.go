package hwprobe

import (
	"fmt"
	"net/netip"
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
//
// It takes out what it recognises, and nobody can promise that this is all there
// is. The sentence beside the download says so too.

var (
	// ffmpeg writes "[h264_nvenc @ 0x561c1ae74480]", on Windows without the 0x.
	atAddress  = regexp.MustCompile(` @ (0x)?[0-9A-Fa-f]{8,16}`)
	addressHex = regexp.MustCompile(`\b0x[0-9A-Fa-f]{9,16}\b`)
	bareHex    = regexp.MustCompile(`\b[0-9A-Fa-f]{12,16}\b`)
	hexLetter  = regexp.MustCompile(`[A-Fa-f]`)
	// A serial number, or one of Windows' long names for a device.
	longNumber = regexp.MustCompile(`\b[0-9A-Fa-f][0-9A-Fa-f-]{23,}\b`)
	// Addresses in a network: the older kind, what may be one of the newer kind
	// (two colons and more; whether it is one is for netip to say), and the number
	// of a network card. Then those of people and of pages.
	netAddress  = regexp.MustCompile(`\b(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}\b`)
	withColons  = regexp.MustCompile(`[\w.%-]*:[\w.%-]*:[\w.%:-]*`)
	cardAddress = regexp.MustCompile(`\b[0-9A-Fa-f]{2}([:-][0-9A-Fa-f]{2}){5,7}\b`)
	mailAddress = regexp.MustCompile(`[^\s@<>"'()\[\]]+@[^\s@<>"'()\[\]]+\.\pL{2,}`)
	webAddress  = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*)://[^\s"'<>]+|\bwww\.[^\s"'<>]+`)

	// A path begins with a drive ("C:\", also right after "file:"), with two
	// strokes and the name of another PC, or with one stroke and a folder. The
	// folder of somebody is known by its name or by "~", wherever a piece of a path
	// begins.
	pathStart = regexp.MustCompile(`(?:^|[^A-Za-z0-9])([A-Za-z]:[\\/]|(?i:Users)[\\/]|~[^\\/\s]*[\\/])` +
		`|(?:^|[^A-Za-z0-9/])(//+[^/\s]|/[^/\s]+/)` +
		`|(?:^|[^A-Za-z0-9\\])(\\\\+[^\\\s]|\\[\pL\pN_.$][^\\"<>|*?]*\\)`)
	pathStop = regexp.MustCompile(`["'<>|*?]|: |$`)
	// Names at the end of a path that may say something: a program or a part of a
	// driver, and one of the test's own files, which are known by their names.
	driverFile = regexp.MustCompile(`(?i)([^\\/]+\.(dll|exe|sys))([^A-Za-z0-9.]|$)`)
	testFile   = regexp.MustCompile(`([^\\/\s]+\.(mkv|mp4|ts|json))([^A-Za-z0-9.]|$)`)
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
	files   map[string]bool // what the test itself calls its files
	// unsearchable is how many private words could not be looked for.
	unsearchable int
}

// newCleaner is told the names a report must not hold. Every word in them is
// looked for by itself, if it has two letters at least. A PC may be called
// "OMEN-15" or "RTX-3060". A number names nobody, and looking for it would take
// away what a driver says of 15 frames, and the name of the card.
func newCleaner(names []string) *cleaner {
	c := &cleaner{own: ownWords(), files: map[string]bool{newName: true}}
	for _, f := range append(everyFile(usualFilms()), reportNames[:]...) {
		c.files[f] = true
	}
	seen := map[string]bool{}
	for _, n := range names {
		for _, w := range wordsOf(n) {
			if seen[w] {
				continue
			}
			seen[w] = true
			if lettersIn(w) < 2 || c.own[w] {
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

func lettersIn(w string) (n int) {
	for _, r := range w {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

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
	s = webAddress.ReplaceAllStringFunc(s, func(x string) string {
		if kind, _, _ := strings.Cut(x, ":"); strings.EqualFold(kind, "file") {
			return x // that is a path, and it may go on after a space
		}
		return "[address]"
	})
	s = mailAddress.ReplaceAllString(s, "[address]")
	s = atAddress.ReplaceAllString(s, "")
	s = addressHex.ReplaceAllString(s, "[address]")
	s = longNumber.ReplaceAllString(s, "[number]")
	s = bareHex.ReplaceAllStringFunc(s, func(x string) string {
		if hexLetter.MatchString(x) {
			return "[address]"
		}
		return x // a plain number
	})
	s = c.withoutPaths(s)
	s = withColons.ReplaceAllStringFunc(s, func(x string) string {
		for _, y := range []string{x, strings.TrimRight(x, ".:-")} {
			if a, err := netip.ParseAddr(y); err == nil && a.Is6() && strings.Trim(y, ":") != "" {
				return "[address]" + x[len(y):]
			}
		}
		return x // a time, or a name out of a program
	})
	s = cardAddress.ReplaceAllString(s, "[address]")
	s = netAddress.ReplaceAllString(s, "[address]")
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
// end of one is kept if it says something: a driver's part, or one of the test's
// own films. Any other film's name goes with the rest. Where a path ends cannot
// always be told, because names of folders may have spaces in them. Then too much
// goes rather than too little.
func (c *cleaner) withoutPaths(s string) string {
	var out strings.Builder
	for {
		m := pathStart.FindStringSubmatchIndex(s)
		if m == nil {
			out.WriteString(s)
			return out.String()
		}
		at := max(m[2], m[4], m[6]) // where the path itself begins: only one of them is there
		out.WriteString(s[:at])
		out.WriteString("[path]")
		rest := s[at:]
		from := 2 // a drive has a colon too
		if strings.HasPrefix(rest, `\\?\`) {
			from = 4 // how Windows writes very long ones
		}
		end := from + pathStop.FindStringIndex(rest[from:])[0]
		if f := testFile.FindStringSubmatchIndex(rest[:end]); f != nil && c.files[rest[f[2]:f[3]]] {
			out.WriteString(rest[f[2]:f[3]])
			end = f[3]
		} else if f := driverFile.FindStringSubmatchIndex(rest[:end]); f != nil {
			out.WriteString(rest[f[2]:f[3]])
			end = f[3]
		}
		s = rest[end:]
	}
}

// names reports whether a private word is in the text, as a word by itself.
func (c *cleaner) names(s string) bool {
	s = strings.ToLower(s)
	simple := simplified(s)
	for _, w := range c.private {
		// Where its letters could not be read there is a question mark for each
		// one that is not English, or for each byte of it.
		letters := strings.Map(func(r rune) rune {
			if r >= utf8.RuneSelf {
				return '?'
			}
			return r
		}, w)
		if hasWord(s, w) || hasWord(s, letters) || hasWord(s, string(masked([]byte(w)))) {
			return true
		}
		// (An account called "Mäx" is no reason to lose every line with "max".)
		if plain := simplified(w); !c.own[plain] && hasWord(simple, plain) {
			return true
		}
	}
	return false
}

func hasWord(s, w string) bool {
	for at := 0; ; at++ {
		i := strings.Index(s[at:], w)
		if i < 0 {
			return false
		}
		at += i
		before, _ := utf8.DecodeLastRuneInString(s[:at])
		after, _ := utf8.DecodeRuneInString(s[at+len(w):])
		if !inWord(before) && !inWord(after) {
			return true
		}
	}
}

// simplified writes small letters the way a program does that knows only the
// English ones: without their accents, and with the letter that looks most like
// it in the place of one that another language has for itself. Windows hands
// names over like that to programs that ask for nothing better.
func simplified(s string) string {
	return latin.Replace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1 // an accent that is written by itself
		}
		return r
	}, s))
}

var latin = func() *strings.Replacer {
	var pairs []string
	for _, l := range strings.Fields(`aàáâãäåāăąǎ cçćĉċč dďđð eèéêëēĕėęě gĝğġģ hĥħ iìíîïĩīĭįı jĵ kķ lĺļľŀł nñńņňŉ oòóôõöøōŏő rŕŗř
		sśŝşšș tţťŧț uùúûüũūŭůűų wŵ yýÿŷ zźżž`) {
		for _, r := range l[1:] {
			pairs = append(pairs, string(r), l[:1])
		}
	}
	return strings.NewReplacer(append(pairs, "æ", "ae", "œ", "oe", "ß", "ss", "þ", "th")...)
}()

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
	if c.names(s) {
		return "" // (asked before letters are taken out of it)
	}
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
