package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// login sends one try to sign in, from a given address.
func (e *env) login(from, name, password string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do("POST", "/api/login", from, nil, map[string]string{"name": name, "password": password})
}

// waitsAtMost makes nobody wait long for their turn while a test runs.
func waitsAtMost(t *testing.T, d time.Duration) {
	was := turnWait
	turnWait = d
	t.Cleanup(func() { turnWait = was })
}

// Sixty tries sent at the same moment used to be let in together, before
// the first of them was known to be wrong: sixty guesses instead of five,
// and more than a gigabyte of memory.
func TestTriesSentAllAtOnceAreCounted(t *testing.T) {
	e := newEnv(t)
	e.setup()
	codes := map[int]int{}
	for _, w := range together(60, func(i int) *httptest.ResponseRecorder {
		return e.login("192.168.1.50:"+strconv.Itoa(40000+i), "owner", fmt.Sprintf("a guess %d", i))
	}) {
		codes[w.Code]++
		if w.Code != 401 && w.Header().Get("Retry-After") == "" {
			t.Errorf("%d without saying when to come back: %s", w.Code, w.Body)
		}
	}
	if codes[401] == 0 || codes[401] > loginMaxFails || codes[401]+codes[429]+codes[503] != 60 {
		t.Errorf("sixty guesses at once were answered %v; at most %d may be looked at (401)", codes, loginMaxFails)
	}
	for codes[401] < loginMaxFails { // those that were not looked at counted for nothing
		if w := e.login(remote, "owner", fmt.Sprintf("another guess %d", codes[401])); w.Code != 401 {
			t.Fatalf("a guess after the flood, with %d looked at so far: %d %s", codes[401], w.Code, w.Body)
		}
		codes[401]++
	}
	if w := e.login(remote, "owner", "a good password"); w.Code != 429 {
		t.Errorf("after five wrong guesses the next try from there got %d %s", w.Code, w.Body)
	}
	if w := e.login("192.168.1.51:1", "owner", "a good password"); w.Code != 200 {
		t.Errorf("another device: %d %s", w.Code, w.Body)
	}
}

func TestPasswordsAreCheckedInTurn(t *testing.T) {
	e := newEnv(t)
	e.setup()
	waitsAtMost(t, 50*time.Millisecond)
	if !e.s.limiter.elsewhere.take(context.Background()) {
		t.Fatal("the first to ask got no turn")
	}
	for i := 0; i < loginMaxFails+2; i++ {
		w := e.login(remote, "owner", "a wrong guess")
		if w.Code != 503 || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "Wait a few seconds and try again") {
			t.Fatalf("while another password is being checked: %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body)
		}
	}
	// The PC itself has a turn of its own.
	if w := e.login(local, "owner", "a good password"); w.Code != 200 {
		t.Errorf("on the PC itself, at the same time: %d %s", w.Code, w.Body)
	}
	e.s.limiter.elsewhere.give()
	// None of those was looked at, so none of them counts.
	if w := e.login(remote, "owner", "a good password"); w.Code != 200 {
		t.Errorf("after being turned away %d times unheard: %d %s", loginMaxFails+2, w.Code, w.Body)
	}
}

// Only a few wait; whoever comes after them is told at once.
func TestTheQueueForATurnIsShort(t *testing.T) {
	waitsAtMost(t, time.Minute)
	turn := newTurns()
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	if !turn.take(ctx) {
		t.Fatal("no turn")
	}
	got := make(chan bool, turnsWaiting)
	for i := 0; i < turnsWaiting; i++ {
		go func() { got <- turn.take(ctx) }()
	}
	for i := 0; len(turn.waiting) < turnsWaiting; i++ {
		if i > 1000 {
			t.Fatalf("only %d are waiting", len(turn.waiting))
		}
		time.Sleep(10 * time.Millisecond)
	}
	began := time.Now()
	if turn.take(ctx) || time.Since(began) > 5*time.Second {
		t.Errorf("one more than may wait was let in, or kept waiting for %v", time.Since(began))
	}
	// Given back, the turn goes to one of those who wait, and to one only.
	turn.give()
	if !<-got {
		t.Error("the turn was given back and nobody got it")
	}
	select {
	case ok := <-got:
		t.Errorf("a second one stopped waiting while the first has the turn (%v)", ok)
	case <-time.After(50 * time.Millisecond):
	}
	// Whoever hangs up stops waiting, and at once: their place in the queue
	// is for somebody who is still there.
	leave()
	left := time.Now()
	for i := 1; i < turnsWaiting; i++ {
		if <-got {
			t.Error("a turn was given to somebody who has left, while another still has it")
		}
	}
	if took := time.Since(left); took > 20*time.Second {
		t.Errorf("those who had left kept their places for %v", took)
	}
	turn.give()
	if !turn.take(context.Background()) {
		t.Error("the turn was lost on the way")
	}
}

// One device on the network does its worst, from as many addresses as it
// can take. The PC itself must go on letting its people in.
func TestAFloodFromElsewhereLeavesThePCAlone(t *testing.T) {
	e := newEnv(t)
	e.setup()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		together(40, func(i int) *httptest.ResponseRecorder {
			for n := 0; ; n++ {
				select {
				case <-stop:
					return nil
				default:
					e.login(fmt.Sprintf("192.168.%d.%d:1", 10+i, n%250), "owner", fmt.Sprintf("a guess %d", n))
				}
			}
		})
	}()
	time.Sleep(200 * time.Millisecond)
	for i := 0; i < 3; i++ {
		began := time.Now()
		if w := e.login(local, "owner", "a good password"); w.Code != 200 {
			t.Errorf("on the PC, in the middle of it: %d %s", w.Code, w.Body)
		}
		if took := time.Since(began); took > 10*time.Second {
			t.Errorf("signing in on the PC took %v", took)
		}
	}
	close(stop)
	<-done
}

func TestWhichPlaceATryCountsFor(t *testing.T) {
	ask := func(from, to string, headers ...string) *http.Request {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.RemoteAddr = from
		if to != "" {
			addr, err := net.ResolveTCPAddr("tcp", to)
			if err != nil {
				t.Fatal(err)
			}
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.Addr(addr)))
		}
		for _, h := range headers {
			r.Header.Set(h, "x")
		}
		return r
	}
	const here = "this PC"
	for _, c := range []struct {
		what string
		r    *http.Request
		want string
	}{
		{"the PC, to localhost", ask("127.0.0.1:50000", "127.0.0.1:8177"), here},
		{"the PC, to localhost, IPv6", ask("[::1]:50000", "[::1]:8177"), here},
		{"the PC, to its own network address", ask("192.168.1.10:50000", "192.168.1.10:8177"), here},
		{"the PC, to its own network address, written the other way", ask("192.168.1.10:50000", "[::ffff:192.168.1.10]:8177"), here},
		{"the PC, to its own IPv6 address", ask("[2001:db8:1:2::10]:50000", "[2001:db8:1:2::10]:8177"), here},
		{"another device", ask("192.168.1.50:50000", "192.168.1.10:8177"), "192.168.1.50"},
		{"the same device, written the other way", ask("[::ffff:192.168.1.50]:50000", "[::]:8177"), "192.168.1.50"},
		{"another device that says it is the PC", ask("192.168.1.50:50000", "192.168.1.10:8177", "X-Forwarded-For"), "192.168.1.50"},
		{"a device by IPv6", ask("[2001:db8:1:2::a1]:50000", "[2001:db8:1:2::10]:8177"), "2001:db8:1:2::/64"},
		{"the same device with a made-up address", ask("[2001:db8:1:2:dead:beef:1:2]:50000", "[2001:db8:1:2::10]:8177"), "2001:db8:1:2::/64"},
		{"a device on another network", ask("[2001:db8:1:3::a1]:50000", "[2001:db8:1:2::10]:8177"), "2001:db8:1:3::/64"},
		{"a device by its address on the cable", ask("[fe80::a1%eth0]:50000", "[fe80::10%eth0]:8177"), "fe80::/64"},
		{"let in by a program on the PC", ask("127.0.0.1:50000", "127.0.0.1:8177", "X-Forwarded-For"), "a program on this PC that passes requests on"},
		{"let in by a program on the PC, IPv6", ask("[::1]:50000", "[::1]:8177", "Forwarded"), "a program on this PC that passes requests on"},
		{"nonsense", ask("nonsense", ""), "unknown"},
	} {
		if got := triesFrom(c.r); got != c.want {
			t.Errorf("%s counts for %q, want %q", c.what, got, c.want)
		}
	}
}

// Somebody with a password of their own must not get five new guesses at
// the owner's every time they sign in as themselves.
func TestSigningInAsYourselfForgivesOnlyYourOwnMistakes(t *testing.T) {
	e := newEnv(t)
	e.setup()
	hash, _ := auth.HashPassword("the kid's password")
	e.s.db.Exec(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,?,?,?,0)`, ids.New(), "kid", hash, "member")
	want := func(what string, code int, w *httptest.ResponseRecorder) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("%s: %d %s, want %d", what, w.Code, w.Body, code)
		}
	}
	for i := 0; i < 4; i++ {
		want("a guess at the owner's", 401, e.login(remote, "owner", fmt.Sprintf("a guess %d", i)))
	}
	want("the kid's own", 200, e.login(remote, "kid", "the kid's password"))
	want("the fifth guess at the owner's", 401, e.login(remote, "owner", "a fifth guess"))
	want("the sixth", 429, e.login(remote, "owner", "a sixth guess"))
	// Your own mistakes are forgiven as before.
	for round := 0; round < 3; round++ {
		for i := 0; i < 4; i++ {
			want("the kid mistyping", 401, e.login("192.168.1.60:1", "kid", fmt.Sprintf("teh kid's password%d", i)))
		}
		want("the kid getting it right", 200, e.login("192.168.1.60:1", "kid", "the kid's password"))
	}
}

func TestHowLongToWaitIsSaidInWords(t *testing.T) {
	e := newEnv(t)
	e.setup()
	at := time.Now()
	e.s.limiter.now = func() time.Time { return at }
	for i := 0; i < loginMaxFails; i++ {
		e.login(remote, "nobody", fmt.Sprintf("a guess %d", i))
		at = at.Add(time.Minute)
	}
	for _, c := range []struct {
		later   time.Duration
		seconds string
		words   string
	}{
		{0, "300", "Too many wrong tries. Wait 5 minutes and try again."},
		{3*time.Minute + 30*time.Second, "90", "Too many wrong tries. Wait 2 minutes and try again."},
		{4*time.Minute + 1*time.Second, "59", "Too many wrong tries. Wait one minute and try again."},
	} {
		was := at
		at = at.Add(c.later)
		w := e.login(remote, "owner", "a good password")
		if w.Code != 429 || w.Header().Get("Retry-After") != c.seconds || !strings.Contains(w.Body.String(), c.words) {
			t.Errorf("%v on: %d, after %s s, %s; want after %s s, %q", c.later, w.Code, w.Header().Get("Retry-After"), w.Body, c.seconds, c.words)
		}
		at = was
	}
	at = at.Add(5 * time.Minute)
	if w := e.login(remote, "owner", "a good password"); w.Code != 200 {
		t.Errorf("when the first is ten minutes old: %d %s", w.Code, w.Body)
	}
}

// What is remembered about places goes when it no longer matters.
func TestPlacesAreForgotten(t *testing.T) {
	l := newLoginLimiter()
	at := time.Now()
	l.now = func() time.Time { return at }
	for i := 0; i < 3000; i++ {
		from := strconv.Itoa(i)
		if _, ok := l.begin(from); !ok {
			t.Fatalf("place %d was turned away", i)
		}
		l.wrong(from, "", tryMark{})
		at = at.Add(time.Second)
	}
	if n := len(l.places); n > 1001 {
		t.Errorf("%d places are remembered, at most ten minutes' worth (600) should matter", n)
	}
	l.begin("open")
	l.forget()
	if len(l.places) != 1 || l.places["open"].open != 1 {
		t.Errorf("after forgetting, %d places are left (want the one with a try under way)", len(l.places))
	}
	l.right("open", "someone")
	if len(l.places) != 0 {
		t.Errorf("%d places are left", len(l.places))
	}
}

// A program that signs in by itself goes on with the old password after it
// has been changed, for as long as it runs. That must not keep the people at
// the PC it runs on from signing in there with the new one.
func TestAProgramWithTheOldPasswordKeepsNobodyOut(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	e.want("changing the password on the phone", 200, e.do("PUT", "/api/account/password", remote, owner, map[string]string{"current": "a good password", "new": "a better password"}))
	failures := func() int { return strings.Count(string(e.s.log.tail(1<<20)), "failed sign-in") }
	for round := 1; round <= 3; round++ {
		for i := 0; i < 4*loginMaxFails; i++ {
			e.want("the program, with the old password", 401, e.login(local, "owner", "a good password"))
		}
		if n := failures(); n != round {
			t.Errorf("round %d: the log tells of %d failed sign-ins; the program's should be told once, not each time", round, n)
		}
		e.want("a browser on the same PC, with the new password", 200, e.login(local, "owner", "a better password"))
	}
}

// Trying the same wrong password again is no new guess. A different one is,
// whatever is repeated in between.
func TestOnlyDifferentGuessesCount(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	for i := 0; i < loginMaxFails-1; i++ {
		for range 3 {
			e.want("a guess, three times over", 401, e.login(remote, "owner", fmt.Sprintf("a guess %d", i)))
		}
		e.want("the first guess once more", 401, e.login(remote, "owner", "a guess 0"))
	}
	e.want("the last guess that is looked at", 401, e.login(remote, "owner", "a fifth guess"))
	e.want("the first guess after that", 429, e.login(remote, "owner", "a guess 0"))
	e.want("the right password after that", 429, e.login(remote, "owner", "a good password"))

	// The same password for five different people is five guesses.
	for i := 0; i < loginMaxFails; i++ {
		e.want("one password for everybody", 401, e.login("192.168.1.60:1", fmt.Sprintf("somebody %d", i), "12345678"))
	}
	e.want("the right password after that", 429, e.login("192.168.1.60:1", "owner", "a good password"))

	// All the same for the present password when it is to be changed.
	change := func(current string) *httptest.ResponseRecorder {
		return e.do("PUT", "/api/account/password", remote, owner, map[string]string{"current": current, "new": "a better password"})
	}
	for i := 0; i < 3*loginMaxFails; i++ {
		e.want("the same slip of the finger", 403, change("a good passwrod"))
	}
	e.want("the right one after it", 200, change("a good password"))
}

func TestOneWrongPasswordSentManyTimesAtOnceCountsOnce(t *testing.T) {
	e := newEnv(t)
	e.setup()
	codes := map[int]int{}
	for _, w := range together(20, func(i int) *httptest.ResponseRecorder {
		return e.login("192.168.1.50:"+strconv.Itoa(40000+i), "owner", "the same slip of the finger")
	}) {
		codes[w.Code]++
	}
	if codes[401] == 0 || codes[401]+codes[503] != 20 {
		t.Errorf("the same wrong password twenty times at once was answered %v; want 401, or 503 while it is being looked at", codes)
	}
	for i := 1; i < loginMaxFails; i++ {
		e.want("another guess after that", 401, e.login(remote, "owner", fmt.Sprintf("a guess %d", i)))
	}
	e.want("the right password after five in all", 429, e.login(remote, "owner", "a good password"))
}

// A try that is known to be wrong is answered at once, so that a program
// which sends the same one over and over takes up nobody's turn. That must
// not tell who has a name here and who has not.
func TestAKnownWrongPasswordTakesUpNobodysTurn(t *testing.T) {
	e := newEnv(t)
	e.setup()
	waitsAtMost(t, 50*time.Millisecond)
	for _, name := range []string{"owner", "nobody"} {
		e.want("a wrong password for "+name, 401, e.login(remote, name, "a guess"))
	}
	if !e.s.limiter.elsewhere.take(context.Background()) {
		t.Fatal("no turn to take")
	}
	defer e.s.limiter.elsewhere.give()
	for range 4 * loginMaxFails {
		for _, name := range []string{"owner", "nobody"} {
			e.want("the same for "+name+", while the turn is taken", 401, e.login(remote, name, "a guess"))
		}
	}
	// Whatever is not quite the same has to wait to be looked at, for a name
	// that somebody has and for one that nobody has.
	for _, name := range []string{"OWNER", "NOBODY", "nobody else"} {
		e.want("the same password for "+name, 503, e.login(remote, name, "a guess"))
	}
	e.want("another password", 503, e.login(remote, "owner", "another guess"))
	e.want("the same from another device", 503, e.login("192.168.1.60:1", "owner", "a guess"))
}

// A name that nobody has must take as long as a wrong password, or the
// sign-in page would tell who has a name here and who has not. How long
// something takes cannot be told on a busy machine. How much memory it takes
// can, and every check of a password takes plenty.
func TestANameNobodyHasCostsAsMuchAsAWrongPassword(t *testing.T) {
	e := newEnv(t)
	e.setup()
	fresh, err := auth.HashPassword("a good password")
	if err != nil {
		t.Fatal(err)
	}
	stored, standIn := strings.Split(fresh, "$"), strings.Split(nobodysPassword, "$")
	if len(standIn) != len(stored) || !slices.Equal(standIn[:4], stored[:4]) || len(standIn[4]) != len(stored[4]) || len(standIn[5]) != len(stored[5]) {
		t.Errorf("what a name that nobody has is checked against is made differently (%s) from what is stored for people (%s)", strings.Join(standIn[:4], "$"), strings.Join(stored[:4], "$"))
	}
	var kilobytes uint64
	if _, err := fmt.Sscanf(stored[3], "m=%d,", &kilobytes); err != nil || kilobytes < 1024 {
		t.Fatalf("how much memory a check takes: %q %v", stored[3], err)
	}
	for _, name := range []string{"owner", "nobody"} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		w := e.login(remote, name, "a guess")
		runtime.ReadMemStats(&after)
		e.want("a wrong password for "+name, 401, w)
		if took := after.TotalAlloc - before.TotalAlloc; took < kilobytes<<10 {
			t.Errorf("signing in as %q took %d bytes of memory; a check of a password takes %d and more", name, took, kilobytes<<10)
		}
	}
	for _, password := range []string{"", "a good password"} {
		e.want("nobody, with the password "+strconv.Quote(password), 401, e.login("192.168.1.60:1", "nobody", password))
	}
}

// Ten minutes on, or once it is somebody's password after all, a password
// that was wrong is looked at as if it had never been tried.
func TestAWrongPasswordIsNotHeldAgainstItForLong(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	e.want("a password before it is the owner's", 401, e.login(remote, "owner", "a better password"))
	e.want("a password before there is anybody by that name", 401, e.login(remote, "Kim", "a password for Kim"))
	e.want("making it the owner's", 200, e.do("PUT", "/api/account/password", remote, owner, map[string]string{"current": "a good password", "new": "a better password"}))
	e.add(owner, "Kim", "a password for Kim")
	e.want("the owner's, now", 200, e.login(remote, "owner", "a better password"))
	e.want("Kim's, now", 200, e.login(remote, "Kim", "a password for Kim"))

	// It may become the right one while it is being looked at.
	id, old, err := e.s.personNamed("owner")
	if err != nil {
		t.Fatal(err)
	}
	e.want("changing it", 200, e.do("PUT", "/api/account/password", remote, owner, map[string]string{"current": "a better password", "new": "the best password"}))
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.RemoteAddr = remote
	if end := e.s.tryPassword(httptest.NewRecorder(), r, triesFrom(r), passwordTry{name: "owner", whom: id, hash: old, given: "the best password"}); end != tryWrong {
		t.Errorf("the new password held against the old one: %d", end)
	}
	e.want("the owner's, a moment later", 200, e.login(remote, "owner", "the best password"))

	// The ten minutes run from the first time, however often it is repeated
	// in between. So a program that never stops trying shows in the log every
	// ten minutes.
	at := time.Now()
	e.s.limiter.now = func() time.Time { return at }
	guess := func(i int) *httptest.ResponseRecorder { return e.login(remote, "owner", fmt.Sprintf("a guess %d", i)) }
	told := func() int { return strings.Count(string(e.s.log.tail(1<<20)), "failed sign-in") }
	before := told()
	e.want("a guess", 401, guess(0))
	at = at.Add(loginWindow / 2)
	e.want("the same, five minutes on", 401, guess(0))
	if n := told() - before; n != 1 {
		t.Errorf("the log tells %d times of one guess that was made twice", n)
	}
	at = at.Add(loginWindow/2 + time.Second)
	for i := 0; i < loginMaxFails; i++ { // the first of them is ten minutes old, and counts again
		e.want("a guess, ten minutes on", 401, guess(i))
	}
	if n := told() - before; n != 1+loginMaxFails {
		t.Errorf("the log tells of %d wrong passwords in ten minutes and a second, want %d", n, 1+loginMaxFails)
	}
	e.want("a sixth", 429, guess(loginMaxFails))
}

// looksAtIt reports whether a password was checked while something was done.
// How long that takes cannot be told on a busy machine, but every check takes
// 19 MB of memory.
func looksAtIt(do func()) bool {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	do()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc-before.TotalAlloc > 19<<20
}

// A new password for one person, or a new person, forgives the tries with
// mistyped names. The next time each of the tries made before then comes, it
// must take as long for a name that somebody has as for one that nobody has:
// otherwise that would tell the names of those who live here.
func TestANewPasswordDoesNotTellWhoLivesHere(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kim := e.add(owner, "Kim", "the first password")
	e.add(owner, "Signe", "signes password")
	names := []string{"owner", "Signe", "Kim", "Ola", "Kari"}
	from := func(i int) string { return fmt.Sprintf("192.168.1.%d:1", 60+i) }
	tries := func(when string, looked bool) {
		t.Helper()
		for i, name := range names {
			if got := looksAtIt(func() { e.want("a wrong password for "+name, 401, e.login(from(i), name, "a guess")) }); got != looked {
				t.Errorf("%s: the password tried for %s was looked at: %v, want %v", when, name, got, looked)
			}
		}
	}
	tries("the first time", true)
	tries("the same again", false)
	e.want("a new password for Kim", 200, e.do("PUT", "/api/people/"+kim+"/password", local, owner, map[string]string{"password": "the second password"}))
	tries("after a new password for Kim", true)
	tries("the same again after that", false)
	e.add(owner, "Robin", "robins password")
	tries("after somebody was added", true)
	tries("the same again after that", false)

	// All of this was one try each. Four more are looked at where the name is
	// somebody's: being looked at once more does not count twice, and does
	// not count for nothing.
	for n := 2; n <= loginMaxFails; n++ {
		e.want("another guess at Signe's", 401, e.login(from(1), "Signe", fmt.Sprintf("guess %d", n)))
	}
	e.want("one too many", 429, e.login(from(1), "Signe", "signes password"))
}

// A password is set for somebody at the very moment they try one. That try
// finds its place as it left it.
func TestAPasswordIsSetWhileOneIsBeingTried(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kim := e.add(owner, "Kim", "the first password")
	waitsAtMost(t, time.Minute)
	turn := e.s.limiter.elsewhere
	if !turn.take(context.Background()) {
		t.Fatal("no turn")
	}
	tried := make(chan *httptest.ResponseRecorder)
	go func() { tried <- e.login(remote, "Kim", "a half remembered one") }()
	for i := 0; len(turn.waiting) == 0; i++ {
		if i > 1000 {
			t.Fatal("the try does not wait for its turn")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// (On the PC, which has a turn of its own.)
	e.want("a new password for Kim", 200, e.do("PUT", "/api/people/"+kim+"/password", local, owner, map[string]string{"password": "the second password"}))
	turn.give()
	e.want("the try that was under way", 401, <-tried)
	e.want("the new password", 200, e.login(remote, "Kim", "the second password"))
	if n := len(e.s.limiter.places); n != 0 {
		t.Errorf("%d places are still remembered: %+v", n, e.s.limiter.places)
	}
}
