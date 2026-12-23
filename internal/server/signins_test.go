package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// usesWritten waits until every use of a sign-in that was noted has been
// written down (which is done beside the requests, see noteUse).
func (e *env) usesWritten() {
	e.t.Helper()
	for i := 0; i < 1000; i++ {
		e.s.uses.mu.Lock()
		done := !e.s.uses.writing && len(e.s.uses.waiting) == 0
		e.s.uses.mu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("ten seconds on, the uses of the sign-ins are still not written down")
}

// lastUsed sets when every sign-in was last used, as long before now as
// given, and forgets what was noted lately, as if that time had passed.
func (e *env) lastUsed(ago time.Duration) {
	e.t.Helper()
	e.usesWritten()
	if _, err := e.s.db.Exec(`UPDATE sessions SET last_seen_at=?`, time.Now().Add(-ago).Unix()); err != nil {
		e.t.Fatal(err)
	}
	e.s.uses = newUseNotes()
}

func (e *env) lastSeen() (at int64) {
	e.t.Helper()
	if err := e.s.db.QueryRow(`SELECT last_seen_at FROM sessions`).Scan(&at); err != nil {
		e.t.Fatal(err)
	}
	return at
}

const aDay = 24 * time.Hour

func TestASignInLastsFromItsLastUse(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	// Made years ago, last used half a year ago less a day.
	if _, err := e.s.db.Exec(`UPDATE sessions SET created_at=?`, time.Now().Add(-1000*aDay).Unix()); err != nil {
		t.Fatal(err)
	}
	e.lastUsed(179 * aDay)
	if w := e.do("GET", "/api/movies", remote, c, nil); w.Code != 200 {
		t.Fatalf("a sign-in used 179 days ago: %d %s", w.Code, w.Body)
	}
	e.usesWritten()
	if ago := time.Now().Unix() - e.lastSeen(); ago < 0 || ago > 60 {
		t.Fatalf("after a use, the last use is %d seconds ago", ago)
	}
	// Another 179 days later that use still counts.
	e.lastUsed(179 * aDay)
	if w := e.do("GET", "/api/movies", remote, c, nil); w.Code != 200 {
		t.Errorf("used every 179 days: %d %s", w.Code, w.Body)
	}
	e.usesWritten()

	e.lastUsed(181 * aDay)
	for _, ask := range []string{"/api/movies", "/api/state"} { // the second is answered to anybody, and must not bring it back
		w := e.do("GET", ask, remote, c, nil)
		if sessionCookie(w) != nil || (ask == "/api/movies" && w.Code != 401) {
			t.Errorf("GET %s with a sign-in last used 181 days ago: %d %s, cookie %v", ask, w.Code, w.Body, sessionCookie(w))
		}
	}
	e.usesWritten()
	if ago := time.Now().Unix() - e.lastSeen(); ago < int64((180*aDay)/time.Second) {
		t.Errorf("asking with a sign-in that has run out counted as a use of it")
	}
}

// A TV that signed in long ago and is used every evening is as good as one
// that signed in today, for everything that asks. One of those is the
// updater, which must not restart the program while a film is on.
func TestASignInMadeLongAgoIsAsGoodAsANewOne(t *testing.T) {
	e := newEnv(t)
	e.setup()
	telly := e.signIn(tv)
	if _, err := e.s.db.Exec(`UPDATE sessions SET created_at=?`, time.Now().Add(-1000*aDay).Unix()); err != nil {
		t.Fatal(err)
	}
	var p playOut
	decode(t, e.do("POST", "/api/items/"+e.firstItem(telly, "clip")+"/play", remote, telly, nil), &p)
	e.want("the film's link", 200, e.do("GET", p.URL, remote, nil, nil))
	e.wantWatching("a film was opened on a TV that signed in 1000 days ago", "owner on a TV")
	if v := e.deviceOf(telly); !v.Watching || time.Now().Unix()-v.LastUsedAt > 60 {
		t.Errorf("the TV in the list of devices: %+v, want one that is watching, last used just now", v)
	}
}

func TestAUseIsWrittenDownOnceAnHourAtMost(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	for _, q := range []string{
		`CREATE TABLE test_writes(at INTEGER)`,
		`CREATE TRIGGER test_count AFTER UPDATE OF last_seen_at ON sessions BEGIN INSERT INTO test_writes VALUES(new.last_seen_at); END`,
	} {
		if _, err := e.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	writes := func() (n int) {
		e.usesWritten()
		e.s.db.QueryRow(`SELECT count(*) FROM test_writes`).Scan(&n)
		e.s.db.Exec(`DELETE FROM test_writes`)
		return n
	}
	ask := func() int {
		for _, w := range together(40, func(int) *httptest.ResponseRecorder { return e.do("GET", "/api/home", remote, c, nil) }) {
			if w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
		}
		return writes()
	}
	if n := ask(); n != 0 {
		t.Errorf("a sign-in made a moment ago: %d writes", n)
	}
	e.lastUsed(59 * time.Minute)
	writes()
	if n := ask(); n != 0 {
		t.Errorf("last used 59 minutes ago: %d writes", n)
	}
	e.lastUsed(61 * time.Minute)
	writes()
	if n := ask(); n != 1 {
		t.Errorf("last used 61 minutes ago, 40 requests at once: %d writes, want 1", n)
	}
	if n := ask(); n != 0 {
		t.Errorf("40 more straight after: %d writes", n)
	}
}

// A page does not wait while something else has the database to itself, as
// the scan of a large library does for a while.
func TestNotingAUseKeepsNobodyWaiting(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	e.lastUsed(48 * time.Hour)
	before := e.lastSeen()
	busy, err := e.s.db.Begin() // takes the one turn there is for writing
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	for i := 0; i < 5; i++ {
		if w := e.do("GET", "/api/movies", remote, c, nil); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("five pages took %v while the database was taking no writes", took)
	}
	if at := e.lastSeen(); at != before {
		t.Fatalf("the use was written while the database was taking no writes: %d, %d", before, at)
	}
	busy.Rollback()
	e.usesWritten()
	if ago := time.Now().Unix() - e.lastSeen(); ago < 0 || ago > 60 {
		t.Errorf("the use was not written down afterwards: last used %d seconds ago", ago)
	}
}

// A PC that thought it was next year, and was put right, must not leave
// sign-ins behind that last a year longer than they should.
func TestALastUseStillToComeIsPutRight(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	e.lastUsed(-365 * aDay)
	if w := e.do("GET", "/api/movies", remote, c, nil); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	e.usesWritten()
	if ago := time.Now().Unix() - e.lastSeen(); ago < 0 || ago > 60 {
		t.Errorf("last used %d seconds ago", ago)
	}
}

// A PC whose battery is flat starts with its clock years behind, until
// somebody or the network puts it right. Whoever watches in the meantime
// must not be signed out for good when it is.
func TestAClockThatIsFarBehindSignsNobodyOut(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	phone := e.signIn(iPhone)
	// The other way round for the test: the clock stands still, and what the
	// database holds is moved by as much.
	move := func(by time.Duration) {
		t.Helper()
		e.usesWritten()
		if _, err := e.s.db.Exec(`UPDATE sessions SET created_at=created_at+?1, last_seen_at=last_seen_at+?1`, int64(by/time.Second)); err != nil {
			t.Fatal(err)
		}
		e.s.uses = newUseNotes() // the program was started again
	}
	dates := func() (out string) {
		t.Helper()
		rows, err := e.s.db.Query(`SELECT created_at, last_seen_at FROM sessions ORDER BY rowid`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var made, used int64
			rows.Scan(&made, &used)
			out += fmt.Sprintf("made %d, last used %d; ", made, used)
		}
		return out
	}
	const behind = 7 * 365 * aDay
	was := dates()
	move(behind)
	e.want("the phone, while the clock is seven years behind", 200, e.do("GET", "/api/movies", remote, phone, nil))
	move(-behind)
	if now := dates(); now != was {
		t.Errorf("a use at a moment before the sign-in was made was written down:\n%s\nwas\n%s", now, was)
	}
	e.want("the phone, with the clock put right", 200, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("the owner's browser, which was not used in between", 200, e.do("GET", "/api/movies", remote, owner, nil))
}

// The browser throws the cookie away 180 days after it was last sent it,
// so it has to be sent it again, whatever the page is used for.
func TestTheBrowserKeepsTheCookieAsLong(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	id := e.firstItem(c, "clip")
	again := func(method, target string, body any) *http.Cookie {
		t.Helper()
		e.s.uses = newUseNotes() // an hour later
		w := e.do(method, target, remote, c, body)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, target, w.Code, w.Body)
		}
		return sessionCookie(w)
	}
	for _, r := range []struct {
		method, target string
		body           any
	}{
		{"GET", "/api/state", nil},
		{"POST", "/api/items/" + id + "/play", nil},
		{"PUT", "/api/items/" + id + "/progress", map[string]int64{"positionMs": 1000, "durationMs": 100000}},
	} {
		got := again(r.method, r.target, r.body)
		if got == nil {
			t.Errorf("%s %s does not send the cookie again", r.method, r.target)
			continue
		}
		if got.Value != c.Value || got.MaxAge != int(sessionLife.Seconds()) || !got.HttpOnly || got.SameSite != http.SameSiteLaxMode || got.Path != "/" || got.Secure {
			t.Errorf("%s %s sent the cookie %+v, first sent as %+v", r.method, r.target, got, c)
		}
	}
	// Once an hour is enough.
	if got := sessionCookie(e.do("GET", "/api/state", remote, c, nil)); got != nil {
		t.Errorf("the cookie was sent twice in a row")
	}
	// What is merely fetched carries none: some of it is kept by the
	// browser and shown again later.
	if got := again("GET", "/api/movies", nil); got != nil {
		t.Errorf("a list came with a cookie")
	}
	// Nobody signed in, no cookie.
	e.s.uses = newUseNotes()
	if got := e.do("GET", "/api/state", remote, nil, nil).Result().Cookies(); len(got) != 0 {
		t.Errorf("a stranger was sent %v", got)
	}
	// Signing out is the last word, whatever was sent along with it.
	w := e.do("POST", "/api/logout", remote, c, nil)
	last := w.Result().Cookies()
	if len(last) == 0 || last[len(last)-1].MaxAge >= 0 || last[len(last)-1].Value != "" {
		t.Errorf("signing out left the browser with %v", last)
	}
}
