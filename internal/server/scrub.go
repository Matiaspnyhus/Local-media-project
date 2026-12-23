package server

import (
	"net/netip"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The support file leaves the house: the owner sends it to whoever is
// helping them. So what says who lives there, or how to reach them, is taken
// out of everything that goes into it: the addresses of devices, whatever is
// long enough to be a secret, and the names of the people who sign in. What
// stays is what helps: the times, the names of the films, what went wrong.

// reColons finds what could be an address of the longer kind (IPv6): numbers
// written with the digits 0 to 9 and a to f, and at least two colons.
var reColons = regexp.MustCompile(`[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*`)

// reCard is what may stand behind such an address: which of the device's own
// connections it goes by, "%eth0" or "%Wi-Fi".
var reCard = regexp.MustCompile(`^%[^\s\[\]()<>"',;]*`)

// withoutIPv6 puts a placeholder where text has an address of the longer
// kind. What only looks like one stays: the time of day ("20:15:00"), and
// the names of things in programs ("std::string").
func withoutIPv6(text string) string {
	var out strings.Builder
	for {
		at := reColons.FindStringIndex(text)
		if at == nil {
			break
		}
		run, from := text[at[0]:at[1]], at[0]
		// Where a word goes on before or after, its part in here belongs to
		// the word and not to an address, and so do the colons next to it.
		if inWord(lastRune(text[:at[0]])) {
			run = strings.TrimLeft(run[strings.IndexByte(run, ':'):], ":")
			from = at[1] - len(run)
		}
		if inWord(firstRune(text[at[1]:])) {
			run = strings.TrimRight(run[:strings.LastIndexByte(run, ':')+1], ":")
		}
		a, b, found := addressIn(run)
		if !found {
			out.WriteString(text[:at[1]])
			text = text[at[1]:]
			continue
		}
		out.WriteString(text[:from+a] + "[address]")
		text = text[from+b:]
		text = text[len(reCard.FindString(text)):]
	}
	return out.String() + text
}

// addressIn finds the first address in a run of digits and colons, and says
// from where to where it goes. A colon that ends a sentence, or separates
// the address from what comes before it, is not part of it.
func addressIn(run string) (from, to int, found bool) {
	const longest = len("ffff:ffff:ffff:ffff:ffff:ffff:255.255.255.255")
	edge := func(i int) bool {
		return i == 0 || i == len(run) || run[i] == ':' || run[i] == '.' || run[i-1] == ':' || run[i-1] == '.'
	}
	for from = 0; from < len(run); from++ {
		for to = min(len(run), from+longest); edge(from) && to > from+2; to-- {
			if !edge(to) {
				continue
			}
			if a, err := netip.ParseAddr(run[from:to]); err == nil && a.Is6() {
				return from, to, true
			}
		}
	}
	return 0, 0, false
}

// inWord reports whether r is part of a word: a letter of any alphabet, the
// marks that go on letters, or a digit.
func inWord(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r))
}

// firstRune and lastRune are utf8.RuneError for a text that is empty.
func firstRune(text string) rune {
	r, _ := utf8.DecodeRuneInString(text)
	return r
}

func lastRune(text string) rune {
	r, _ := utf8.DecodeLastRuneInString(text)
	return r
}

// scrubber takes out of a text what must not leave the house.
type scrubber struct {
	names map[string]bool // each word of everybody's name, in small letters
}

// scrubber knows the names of the people who can sign in now. Without them
// it is of no use, so when they cannot be read there is no scrubber, and no
// support file. (What the program itself writes into its log has nobody's
// name in it, so those who have been taken out are not in there either.)
func (s *Server) scrubber() (scrubber, error) {
	c := scrubber{names: map[string]bool{}}
	rows, err := s.db.Query(`SELECT name FROM users`)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return c, err
		}
		for _, word := range strings.FieldsFunc(name, func(r rune) bool { return !inWord(r) }) {
			// One letter by itself says nobody's name, and is all over any
			// text.
			if utf8.RuneCountInString(word) > 1 {
				c.names[strings.ToLower(word)] = true
			}
		}
	}
	return c, rows.Err()
}

// text is for what the program or its helpers wrote: it may hold anything.
func (c scrubber) text(t string) string {
	return c.name(reAccount.ReplaceAllString(string(redact([]byte(t))), "$1[name]$2"))
}

// name takes only the names out: for what is made of the names of files,
// which can be as long as a secret and have dots in them like an address.
//
// A name goes wherever it stands as a word, in large or small letters and
// with an s at its end ("Kims film"). So the word goes too when it is not
// meant as a name, which costs little.
func (c scrubber) name(t string) string {
	if len(c.names) == 0 {
		return t
	}
	var out strings.Builder
	for len(t) > 0 {
		end := strings.IndexFunc(t, func(r rune) bool { return !inWord(r) })
		if end == 0 { // not a word: on to where the next one begins
			if end = strings.IndexFunc(t, inWord); end < 0 {
				end = len(t)
			}
			out.WriteString(t[:end])
			t = t[end:]
			continue
		}
		if end < 0 {
			end = len(t)
		}
		word := strings.ToLower(t[:end])
		if c.names[word] || c.names[strings.TrimSuffix(word, "s")] {
			out.WriteString("[name]")
		} else {
			out.WriteString(t[:end])
		}
		t = t[end:]
	}
	return out.String()
}

// reAccount finds the folder of somebody's account on this PC
// ("C:\Users\Kim Example\Videos", "/home/kim"), which is a name as a rule,
// and not always one they sign in here with. A name of up to three words is
// told from the words that follow it by the next folder.
var reAccount = regexp.MustCompile(`(?i)([\\/](?:users|home)[\\/]+)(?:[^\\/:*?"<>|\s]+(?: [^\\/:*?"<>|\s]+){0,2}([\\/])|[^\\/:*?"<>|\s]+)`)
