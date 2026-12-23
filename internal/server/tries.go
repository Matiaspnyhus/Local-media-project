package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
)

// Checking a password is slow on purpose: it takes a few hundredths of a
// second and 19 MB of memory every time (see package auth). That makes
// guessing slow. It also means that every try costs this PC something, and
// anybody who can reach the sign-in page can send tries. So everything that
// checks a password, or makes a new one ready to be stored, goes through
// this file, which holds four rules:
//
//   - After five wrong passwords from one place within ten minutes, that
//     place is turned away until the first of them is ten minutes old. A
//     try counts from the moment it is made, not from when it is found to
//     be wrong. Counted afterwards, any number of tries sent all at once
//     would be let in before the first of them was known to be wrong.
//   - The same wrong password for the same name counts once, however often
//     it comes. It is no new guess. And a program that goes on with the old
//     password after it has been changed would otherwise keep everybody out
//     who uses the same device, for as long as it runs.
//   - One password is worked on at a time for the PC itself, and one for
//     everybody else together. A few more wait for their turn, briefly;
//     the rest are asked to come back in a moment.
//   - The PC itself is a place of its own with a turn of its own, so that
//     nothing sent from elsewhere can keep the household out at the PC.
//
// Setting a new password on the PC itself (newpassword.go) is not held up
// by any of this.

const (
	loginWindow   = 10 * time.Minute
	loginMaxFails = 5
)

// loginLimiter counts wrong passwords by the place they came from, and
// says whose turn it is to have one checked.
type loginLimiter struct {
	mu     sync.Mutex
	now    func() time.Time
	places map[string]*triesOf
	key    []byte // for marks, see markOf; another one each time the program starts
	// The turn of the PC itself, and that of everybody else.
	here, elsewhere *turns
}

// triesOf is what is remembered about one place.
type triesOf struct {
	wrong []wrongTry
	open  int // tries that are being checked, or wait to be
}

// wrongTry is a password that turned out to be wrong: when it was first
// tried, for whom ("" for a name nobody has), and the mark of the try.
type wrongTry struct {
	at   time.Time
	whom string
	mark tryMark
	// again says that the next time it comes it is looked at once more,
	// slowly, as if it had not been known (see forgetFor). It goes on
	// counting all the same.
	again bool
}

func newLoginLimiter() *loginLimiter {
	key := make([]byte, 32)
	rand.Read(key) // cannot fail (it stops the program instead)
	return &loginLimiter{places: map[string]*triesOf{}, now: time.Now, key: key, here: newTurns(), elsewhere: newTurns()}
}

// passwordTry is one password given for one person.
type passwordTry struct {
	name  string // the name it was given with, just as it was typed
	whom  string // the id of the person who has that name, "" if nobody does
	hash  string // that person's password as it is stored
	given string // the password that was given
}

// tryMark is what a wrong try is known by when the same one comes again. It
// is made of everything that the answer depends on:
//
//   - the name just as it was typed, whether anybody has it or not. Going by
//     the person instead, all the names that nobody has would be one, and a
//     quick answer to the second would tell that neither is anybody's.
//   - the password that is stored for that name at the time: what was wrong
//     before a password was changed may be right after it.
//   - the password that was given.
//
// Only a keyed hash of these is kept. What people mistype is often nearly
// their password, and should not lie about in the program's memory as it is.
type tryMark [sha256.Size]byte

func (l *loginLimiter) markOf(t passwordTry) tryMark {
	h := hmac.New(sha256.New, l.key)
	fmt.Fprintf(h, "%q %q %q", t.name, t.hash, t.given)
	return tryMark(h.Sum(nil))
}

// tidy drops the wrong tries of a place that are too old to count, and the
// place with them if nothing else is known about it. The caller holds mu.
func (l *loginLimiter) tidy(from string) *triesOf {
	p := l.places[from]
	if p == nil {
		return &triesOf{}
	}
	cut := l.now().Add(-loginWindow)
	kept := p.wrong[:0]
	for _, t := range p.wrong {
		if t.at.After(cut) {
			kept = append(kept, t)
		}
	}
	p.wrong = kept
	if len(p.wrong) == 0 && p.open == 0 {
		delete(l.places, from)
	}
	return p
}

// known reports whether this very try has been found wrong within the last
// ten minutes, from the same place, so that the answer is clear without
// looking at it again. A place that is turned away is not told even that.
func (l *loginLimiter) known(from string, mark tryMark) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.tidy(from)
	i := p.find(mark)
	return len(p.wrong) < loginMaxFails && i >= 0 && !p.wrong[i].again
}

// find says where among the wrong tries the one with this mark is, or -1.
func (p *triesOf) find(mark tryMark) int {
	return slices.IndexFunc(p.wrong, func(t wrongTry) bool { return t.mark == mark })
}

// begin asks whether a password may be tried from a place now. If so, the
// try counts from this moment, and the caller says how it ended with one of
// wrong, right and unchecked. If not, wait is how long the place is turned
// away for; it is 0 when nothing is wrong yet, but so many tries from there
// are still being checked that no more can be let in.
func (l *loginLimiter) begin(from string) (wait time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.tidy(from)
	if n := len(p.wrong); n >= loginMaxFails {
		return max(p.wrong[n-loginMaxFails].at.Add(loginWindow).Sub(l.now()), time.Second), false
	}
	if len(p.wrong)+p.open >= loginMaxFails {
		return 0, false
	}
	p.open++
	l.places[from] = p
	if len(l.places) > 1000 {
		for other := range l.places {
			l.tidy(other)
		}
	}
	return 0, true
}

// wrong ends a try with a wrong password. One that was sent several times at
// once counts once.
func (l *loginLimiter) wrong(from, whom string, mark tryMark) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.places[from]
	p.open--
	if i := p.find(mark); i >= 0 {
		p.wrong[i].again = false
	} else {
		p.wrong = append(p.wrong, wrongTry{at: l.now(), whom: whom, mark: mark})
	}
}

// right ends a try with the right password, and forgets the wrong ones
// tried for the same person from the same place. Those tried for others
// stay: somebody with a password of their own must not be able to guess at
// another person's without end by signing in as themselves in between.
func (l *loginLimiter) right(from, whom string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.places[from]
	p.open--
	kept := p.wrong[:0]
	for _, t := range p.wrong {
		if t.whom != whom {
			kept = append(kept, t)
		}
	}
	p.wrong = kept
	l.tidy(from)
}

// unchecked ends a try that was turned away before its password was looked
// at: it told nobody anything, and counts for nothing.
func (l *loginLimiter) unchecked(from string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.places[from].open--
	l.tidy(from)
}

// forgetFor forgets the wrong tries for one person, or, with "", those with
// names that nobody has, from everywhere. It is called when there is a new
// password. Whoever has forgotten theirs tries a few on the device they want
// to use, and then asks for a new one, which has to work there at once.
//
// Tries at anybody else's password stay. With a phone that is signed in as
// the owner, the others' passwords can be set as often as one likes, and
// whoever finds that phone must not get five new guesses at the owner's own
// each time.
//
// But each of them is looked at once more before it is answered at once
// again. Otherwise the same tries, sent before and after, would be slow for
// the names whose tries are forgotten here and quick for the others, and
// that would tell the names that somebody has from those that nobody has.
//
// How many tries are left does differ between the two from then on. That
// cannot be helped: a mistyped name is to be forgiven, and nobody is to get
// new guesses at somebody else's password.
func (l *loginLimiter) forgetFor(whom string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for from, p := range l.places {
		p.wrong = slices.DeleteFunc(p.wrong, func(t wrongTry) bool { return t.whom == whom })
		for i := range p.wrong {
			p.wrong[i].again = true
		}
		l.tidy(from)
	}
}

// forget forgets every wrong try from everywhere.
func (l *loginLimiter) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for from, p := range l.places {
		p.wrong = nil
		l.tidy(from)
	}
}

// madeHere reports whether a request was made on the PC the server runs on,
// whichever of the PC's addresses it was sent to, and not passed on for
// somebody else. It decides only where a wrong password is counted. What
// may be done from the PC alone is decided by onThisPC, which asks for more.
func madeHere(r *http.Request) bool {
	if passedOn(r) {
		return false
	}
	if isLoopback(r) {
		return true
	}
	// A connection that comes from the very address it goes to was made on
	// this PC: its answers would not reach any other.
	here, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	a, err1 := netip.ParseAddrPort(here.String())
	b, err2 := netip.ParseAddrPort(r.RemoteAddr)
	return err1 == nil && err2 == nil && a.Addr().Unmap() == b.Addr().Unmap()
}

// triesFrom names the place a request comes from, for counting. One IPv6
// network (a /64, the smallest a home is given) is one place: any device in
// it can take as many addresses as it likes.
func triesFrom(r *http.Request) string {
	if madeHere(r) {
		return "this PC"
	}
	ip, err := netip.ParseAddr(clientIP(r))
	if err != nil {
		return "unknown"
	}
	ip = ip.Unmap()
	switch {
	case ip.IsLoopback():
		return "a program on this PC that passes requests on"
	case ip.Is6():
		network, _ := ip.Prefix(64)
		return network.String()
	}
	return ip.String()
}

// turns lets one thing be done at a time, and a few more wait for their
// turn.
type turns struct {
	turn    chan struct{}
	waiting chan struct{}
}

const turnsWaiting = 20

// turnWait is how long somebody waits for their turn before they are asked
// to come back. It is a variable so that tests need not wait as long.
var turnWait = 5 * time.Second

func newTurns() *turns {
	return &turns{turn: make(chan struct{}, 1), waiting: make(chan struct{}, turnsWaiting)}
}

// take waits for a turn and reports whether it came. If it did, the caller
// gives it back with give.
func (t *turns) take(ctx context.Context) bool {
	select {
	case t.waiting <- struct{}{}:
	default:
		return false
	}
	defer func() { <-t.waiting }()
	timer := time.NewTimer(turnWait)
	defer timer.Stop()
	select {
	case t.turn <- struct{}{}:
		return true
	case <-timer.C:
	case <-ctx.Done():
	}
	return false
}

func (t *turns) give() { <-t.turn }

// inTurn does the slow part of checking or making a password when its turn
// comes. If the turn does not come soon enough it answers the request
// itself, and returns false.
func (s *Server) inTurn(w http.ResponseWriter, r *http.Request, work func()) bool {
	t := s.limiter.elsewhere
	if madeHere(r) {
		t = s.limiter.here
	}
	if !t.take(r.Context()) {
		s.busySigningIn(w)
		return false
	}
	defer t.give()
	work()
	return true
}

func (s *Server) busySigningIn(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	writeErr(w, http.StatusServiceUnavailable, "Local Media is busy with several sign-ins at once. Wait a few seconds and try again.")
}

// nobodysPassword is checked against when there is nobody by the name that
// was given, so that a wrong name takes as long as a wrong password and the
// two look the same from outside. No password fits it.
const nobodysPassword = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// tryEnd is how a try ended.
type tryEnd int

const (
	tryAnswered   tryEnd = iota // the rules turned it away, and the request has been answered
	tryWrong                    // the password is wrong
	tryWrongAgain               // the same, and it was found so a moment ago
	tryRight
)

// tryPassword checks a password by the rules at the top of this file. from
// is the place the try counts for.
//
// A try that is known to be wrong is answered without looking at it again. A
// program that sends the same one over and over would otherwise take up the
// turn that everybody else has to wait for.
func (s *Server) tryPassword(w http.ResponseWriter, r *http.Request, from string, t passwordTry) tryEnd {
	mark := s.limiter.markOf(t)
	if s.limiter.known(from, mark) {
		return tryWrongAgain
	}
	wait, ok := s.limiter.begin(from)
	if !ok && wait == 0 {
		s.busySigningIn(w)
		return tryAnswered
	}
	if !ok {
		minutes := int((wait + time.Minute - 1) / time.Minute)
		words := fmt.Sprintf("%d minutes", minutes)
		if minutes == 1 {
			words = "one minute"
		}
		w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
		writeErr(w, http.StatusTooManyRequests, "Too many wrong tries. Wait "+words+" and try again.")
		return tryAnswered
	}
	hash := t.hash
	if t.whom == "" {
		hash = nobodysPassword
	}
	right := false
	if !s.inTurn(w, r, func() { right = auth.VerifyPassword(hash, t.given) && t.whom != "" }) {
		s.limiter.unchecked(from)
		return tryAnswered
	}
	if !right {
		s.limiter.wrong(from, t.whom, mark)
		return tryWrong
	}
	s.limiter.right(from, t.whom)
	return tryRight
}

// readyPassword makes a new password ready to be stored. A password that
// cannot be used, or a PC that is too busy, is answered here, and ok is
// false.
func (s *Server) readyPassword(w http.ResponseWriter, r *http.Request, password string) (hash string, ok bool) {
	if err := auth.ValidatePassword(password); err != nil {
		writeErr(w, http.StatusBadRequest, sentence(err))
		return "", false
	}
	var err error
	if !s.inTurn(w, r, func() { hash, err = auth.HashPassword(password) }) {
		return "", false
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the password.")
		return "", false
	}
	return hash, true
}

// sentence makes a sentence for the page out of an error's words.
func sentence(err error) string {
	words := err.Error()
	first, size := utf8.DecodeRuneInString(words)
	return strings.TrimSuffix(string(unicode.ToUpper(first))+words[size:], ".") + "."
}
