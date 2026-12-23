package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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
		if w := e.login(remote, "owner", "another guess"); w.Code != 401 {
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
	// Whoever hangs up stops waiting.
	leave()
	for i := 1; i < turnsWaiting; i++ {
		if <-got {
			t.Error("a turn was given to somebody who has left, while another still has it")
		}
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
					e.login(fmt.Sprintf("192.168.%d.%d:1", 10+i, n%250), "owner", "a guess")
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
		want("a guess at the owner's", 401, e.login(remote, "owner", "a guess"))
	}
	want("the kid's own", 200, e.login(remote, "kid", "the kid's password"))
	want("the fifth guess at the owner's", 401, e.login(remote, "owner", "a guess"))
	want("the sixth", 429, e.login(remote, "owner", "a guess"))
	// Your own mistakes are forgiven as before.
	for round := 0; round < 3; round++ {
		for i := 0; i < 4; i++ {
			want("the kid mistyping", 401, e.login("192.168.1.60:1", "kid", "teh kid's password"))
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
		e.login(remote, "nobody", "a guess")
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
		l.wrong(from, "")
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
