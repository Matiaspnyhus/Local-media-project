package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// add has the owner add somebody, and returns their id.
func (e *env) add(owner *http.Cookie, name, password string) string {
	e.t.Helper()
	w := e.do("POST", "/api/people", remote, owner, map[string]string{"name": name, "password": password})
	var out struct{ ID string }
	if w.Code != 200 {
		e.t.Fatalf("adding %s: %d %s", name, w.Code, w.Body)
	}
	decode(e.t, w, &out)
	return out.ID
}

// signInAs signs somebody in on a device that calls itself userAgent.
func (e *env) signInAs(name, password, userAgent string) *http.Cookie {
	e.t.Helper()
	body, _ := json.Marshal(map[string]string{"name": name, "password": password})
	w := e.ask("POST", "/api/login", remote, phoneHost, nil, map[string]string{"X-Requested-With": "localmedia", "User-Agent": userAgent}, string(body))
	c := sessionCookie(w)
	if w.Code != 200 || c == nil {
		e.t.Fatalf("%s signing in: %d %s", name, w.Code, w.Body)
	}
	return c
}

func (e *env) everybody(owner *http.Cookie) []personView {
	e.t.Helper()
	w := e.do("GET", "/api/people", remote, owner, nil)
	if w.Code != 200 {
		e.t.Fatalf("the list of people: %d %s", w.Code, w.Body)
	}
	var out struct{ People []personView }
	decode(e.t, w, &out)
	return out.People
}

func (e *env) want(what string, code int, w *httptest.ResponseRecorder) {
	e.t.Helper()
	if w.Code != code {
		e.t.Errorf("%s: %d %s, want %d", what, w.Code, w.Body, code)
	}
}

func TestChangingYourOwnPassword(t *testing.T) {
	e := newEnv(t)
	here := e.setup()
	phone := e.signIn(iPhone)
	e.add(here, "kid", "the kid's password")
	kid := e.signInAs("kid", "the kid's password", tv)
	change := func(current, wanted string) *httptest.ResponseRecorder {
		t.Helper()
		return e.do("PUT", "/api/account/password", remote, here, map[string]string{"current": current, "new": wanted})
	}
	w := change("not the password", "a better password")
	if w.Code != 403 || !strings.Contains(w.Body.String(), "nothing was changed") {
		t.Errorf("with the wrong present password: %d %s", w.Code, w.Body)
	}
	e.want("with a password that is too short", 400, change("a good password", "short"))
	e.want("the phone, while nothing has been changed", 200, e.do("GET", "/api/movies", remote, phone, nil))

	w = change("a good password", "a better password")
	var out struct{ Ended int }
	decode(t, w, &out)
	if w.Code != 200 || out.Ended != 1 {
		t.Fatalf("changing the password: %d %s; want the one other sign-in ended", w.Code, w.Body)
	}
	e.want("the browser it was changed in", 200, e.do("GET", "/api/movies", remote, here, nil))
	e.want("the phone", 401, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("somebody else's TV", 200, e.do("GET", "/api/movies", remote, kid, nil))
	e.want("signing in with the old password", 401, e.login(remote, "owner", "a good password"))
	e.want("signing in with the new one", 200, e.login(remote, "owner", "a better password"))
	e.want("somebody without a sign-in", 401, e.do("PUT", "/api/account/password", remote, nil, map[string]string{"current": "a better password", "new": "a good password"}))
}

// Whoever finds a phone that is signed in must not be able to guess at the
// password with it.
func TestGuessingAtThePresentPasswordIsSlowedDown(t *testing.T) {
	e := newEnv(t)
	e.setup()
	phone, tablet := e.signIn(iPhone), e.signIn(tv)
	for i := 0; i < loginMaxFails; i++ {
		with := phone
		if i%2 == 1 {
			with = tablet // another device of the same person's does not help
		}
		e.want("a guess", 403, e.do("PUT", "/api/account/password", fmt.Sprintf("192.168.1.%d:1", 60+i), with, map[string]string{"current": fmt.Sprintf("a guess %d", i), "new": "a better password"}))
	}
	e.want("the right one after five guesses", 429, e.do("PUT", "/api/account/password", remote, phone, map[string]string{"current": "a good password", "new": "a better password"}))
	e.want("signing in elsewhere, meanwhile", 200, e.login("192.168.1.70:1", "owner", "a good password"))
}

// A sign-in that was checked against a password which was replaced while it
// was being checked would otherwise outlive the change that was meant to
// end it.
func TestNoSignInIsMadeWithAPasswordThatHasJustBeenReplaced(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	id, old, err := e.s.personNamed("owner")
	if err != nil || id == "" || !auth.VerifyPassword(old, "a good password") {
		t.Fatal("the owner is not found by name")
	}
	e.want("changing the password", 200, e.do("PUT", "/api/account/password", remote, c, map[string]string{"current": "a good password", "new": "a better password"}))
	r := httptest.NewRequest("POST", "/api/login", nil)
	w := httptest.NewRecorder()
	if err := e.s.startSession(w, r, id, old); err == nil || sessionCookie(w) != nil {
		t.Errorf("a sign-in was made with the old password (%v, cookie %v)", err, sessionCookie(w))
	}
	if n, err := e.s.setPassword(id, "x", old, `TRUE`); err != errPasswordMoved || n != 0 {
		t.Errorf("the password was replaced a second time on the strength of the old one: %d %v", n, err)
	}
	e.want("the browser it was changed in", 200, e.do("GET", "/api/movies", remote, c, nil))
}

func TestTheOwnerAddsPeople(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kid := e.add(owner, "  Åsa Lind ", "the kid's password")
	for _, name := range []string{"Åsa Lind", "åsa lind", "ÅSA LIND", " åsa Lind "} {
		e.want("signing in as "+name, 200, e.login(remote, name, "the kid's password"))
	}
	for name, code := range map[string]int{
		"åsa lind": 409, "Åsa Lind": 409, "OWNER": 409, " owner ": 409, // taken, whatever the capitals
		"": 400, "   ": 400, "two\nlines": 400, "left\u202eright": 400, strings.Repeat("x", 65): 400,
	} {
		w := e.do("POST", "/api/people", remote, owner, map[string]string{"name": name, "password": "a good password"})
		if w.Code != code || !strings.Contains(w.Body.String(), "user name") {
			t.Errorf("adding %q: %d %s, want %d", name, w.Code, w.Body, code)
		}
	}
	e.want("a first password that is too short", 400, e.do("POST", "/api/people", remote, owner, map[string]string{"name": "new", "password": "short"}))
	people := e.everybody(owner)
	if len(people) != 2 || people[0].Name != "owner" || people[0].Role != "owner" || !people[0].You ||
		people[1].Name != "Åsa Lind" || people[1].Role != "member" || people[1].You || people[1].ID != kid || len(people[1].SignIns) != 1 || people[1].SignIns[0].SignIns != 4 {
		t.Errorf("people: %+v", people)
	}
	// Two presses of the same button make one person.
	codes := map[int]int{}
	for _, w := range together(6, func(int) *httptest.ResponseRecorder {
		return e.do("POST", "/api/people", remote, owner, map[string]string{"name": "twin", "password": "a good password"})
	}) {
		codes[w.Code]++
	}
	if codes[200] != 1 || codes[409] != 5 {
		t.Errorf("the same person added six times at once: %v", codes)
	}
}

func TestTheOwnerSetsANewPasswordForSomebody(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kid := e.add(owner, "kid", "the kid's password")
	telly, phone := e.signInAs("kid", "the kid's password", tv), e.signInAs("kid", "the kid's password", iPhone)
	set := func(id, password string) *httptest.ResponseRecorder {
		return e.do("PUT", "/api/people/"+id+"/password", remote, owner, map[string]string{"password": password})
	}
	e.want("too short", 400, set(kid, "short"))
	e.want("the kid's TV, while nothing has been changed", 200, e.do("GET", "/api/movies", remote, telly, nil))
	e.want("a new password", 200, set(kid, "a new password"))
	e.want("the kid's TV", 401, e.do("GET", "/api/movies", remote, telly, nil))
	e.want("the kid's phone", 401, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("the owner's browser", 200, e.do("GET", "/api/movies", remote, owner, nil))
	e.want("the old password", 401, e.login(remote, "kid", "the kid's password"))
	e.want("the new password", 200, e.login(remote, "kid", "a new password"))
	// The owner's own takes the present one (or the PC itself).
	me := e.everybody(owner)[0].ID
	e.want("the owner's own password", 409, set(me, "a new password"))
	e.want("the owner's password after that", 200, e.login(remote, "owner", "a good password"))
	e.want("nobody's", 404, set(ids.New(), "a new password"))
	e.want("nonsense", 404, set("nonsense", "a new password"))
}

// Whoever has forgotten their password tries a few before they ask the owner
// for a new one. That one has to work at once, on the very device they tried
// on, and so has changing it.
func TestANewPasswordIsNotHeldUpByTriesAtTheOldOne(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kim := e.add(owner, "Kim", "the first password")
	set := func(password string) {
		t.Helper()
		e.want("a new password for Kim", 200, e.do("PUT", "/api/people/"+kim+"/password", remote, owner, map[string]string{"password": password}))
	}
	turnedAway := func(what, from, name, right string) {
		t.Helper()
		for i := 0; i < loginMaxFails; i++ {
			e.want(what, 401, e.login(from, name, fmt.Sprintf("was it this one, number %d", i)))
		}
		e.want(what+", once more", 429, e.login(from, name, right))
	}
	const tablet, telly = "192.168.1.60:1", "192.168.1.61:1"
	turnedAway("a password Kim half remembers", tablet, "Kim", "the first password")
	turnedAway("the name mistyped", telly, "Kimm", "the first password")
	set("the second password")
	e.want("the new password on the tablet Kim tried on", 200, e.login(tablet, "Kim", "the second password"))
	e.want("the new password on the TV Kim tried on", 200, e.login(telly, "Kim", "the second password"))

	// The same where Kim changes the password that was set.
	change := func(c *http.Cookie, current, wanted string) *httptest.ResponseRecorder {
		return e.do("PUT", "/api/account/password", tablet, c, map[string]string{"current": current, "new": wanted})
	}
	phone := e.signInAs("Kim", "the second password", iPhone)
	for i := 0; i < loginMaxFails; i++ {
		e.want("a wrong present password", 403, change(phone, fmt.Sprintf("not this one %d", i), "one of Kim's own"))
	}
	e.want("the right one after five wrong ones", 429, change(phone, "the second password", "one of Kim's own"))
	set("the third password")
	phone = e.signInAs("Kim", "the third password", iPhone)
	e.want("changing the password the owner has just set", 200, change(phone, "the third password", "one of Kim's own"))

	// Changed by Kim on the phone, the new one works on the TV that was
	// turned away with the old one.
	turnedAway("Kim's password mistyped on the TV", telly, "Kim", "one of Kim's own")
	e.want("changing it on the phone", 200, change(phone, "one of Kim's own", "another of Kim's own"))
	e.want("the new one on the TV", 200, e.login(telly, "Kim", "another of Kim's own"))

	// And for somebody who tried before the owner had added them.
	turnedAway("before Robin has been added", tablet, "Robin", "Robin's first password")
	robin := e.add(owner, "Robin", "Robin's first password")
	e.want("Robin, added now", 200, e.login(tablet, "Robin", "Robin's first password"))

	// Some owners will rather take somebody out and add them again.
	turnedAway("a password Robin half remembers", tablet, "Robin", "Robin's first password")
	e.want("taking Robin out", 200, e.do("DELETE", "/api/people/"+robin, remote, owner, nil))
	e.add(owner, "Robin", "Robin's second password")
	e.want("Robin, added again", 200, e.login(tablet, "Robin", "Robin's second password"))
}

// A new password for one person must not give anybody new guesses at another
// person's: whoever finds a phone that is signed in as the owner can set the
// others' passwords with it as often as they like, and guess at the owner's
// own in between.
func TestANewPasswordGivesNoNewGuessesAtAnybodyElses(t *testing.T) {
	e := newEnv(t)
	found := e.setup()
	kid := e.add(found, "kid", "the kid's password")
	guess := func(i int) *httptest.ResponseRecorder {
		return e.do("PUT", "/api/account/password", remote, found, map[string]string{"current": fmt.Sprintf("a guess %d", i), "new": "taken over by somebody"})
	}
	const tablet, telly = "192.168.1.60:1", "192.168.1.61:1"
	for i := 0; i < loginMaxFails; i++ {
		e.want("a guess at the owner's present password", 403, guess(i))
		e.want("a guess at the owner's password on the kid's tablet", 401, e.login(tablet, "owner", fmt.Sprintf("a guess %d", i)))
	}
	still := func(after string) {
		t.Helper()
		e.want("guessing on at the present password after "+after, 429, guess(loginMaxFails))
		e.want("guessing on, on the tablet, after "+after, 429, e.login(tablet, "owner", "a good password"))
	}
	still("five guesses")
	e.want("a new password for the kid", 200, e.do("PUT", "/api/people/"+kid+"/password", remote, found, map[string]string{"password": "the kid's new password"}))
	still("setting the kid's password")
	other := e.add(found, "other", "another password")
	still("adding somebody")
	e.want("taking them out", 200, e.do("DELETE", "/api/people/"+other, remote, found, nil))
	still("taking somebody out")
	// Nor may anybody but the owner find out in this way who has a name here:
	// tries with names that nobody has go on counting as well.
	for i := 0; i < loginMaxFails; i++ {
		e.want("a name that nobody has", 401, e.login(telly, fmt.Sprintf("somebody %d", i), "a guess"))
	}
	phone := e.signInAs("kid", "the kid's new password", iPhone)
	e.want("the kid's own change", 200, e.do("PUT", "/api/account/password", remote, phone, map[string]string{"current": "the kid's new password", "new": "one of the kid's own"}))
	still("the kid changed their own")
	e.want("one more name on the TV after that", 429, e.login(telly, "somebody else", "a guess"))
}

// Taking somebody out leaves nothing of theirs behind, and takes nothing
// of anybody else's.
func TestTakingSomebodyOut(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kid := e.add(owner, "kid", "the kid's password")
	telly := e.signInAs("kid", "the kid's password", tv)
	film := e.firstItem(owner, "clip")
	for _, c := range []*http.Cookie{owner, telly} {
		e.want("saving a place", 200, e.do("PUT", "/api/items/"+film+"/progress", remote, c, map[string]int64{"positionMs": 42000, "durationMs": 100000}))
		e.want("a choice", 200, e.do("PUT", "/api/items/"+film+"/choice", remote, c, map[string]any{"audioLang": "eng", "subLang": "dan", "subsOn": true}))
		e.want("languages", 200, e.do("PUT", "/api/prefs", remote, c, map[string]string{"audioLang": "eng", "subLang": "dan", "subs": "always"}))
		e.want("what it plays", 200, e.do("POST", "/api/capabilities", remote, c, map[string]any{"containers": map[string]bool{"mp4": true}}))
	}
	var p playOut
	decode(t, e.do("POST", "/api/items/"+film+"/play", remote, telly, nil), &p)
	e.want("the kid's film", 200, e.do("GET", p.URL, remote, nil, nil))

	left := func() map[string][2]int {
		out := map[string][2]int{}
		me := e.everybody(owner)[0].ID
		for _, table := range tablesOfPeople(t, e) {
			var mine, theirs int
			if err := e.s.db.QueryRow(`SELECT count(*) FILTER (WHERE user_id=?), count(*) FILTER (WHERE user_id<>?) FROM `+table, me, me).Scan(&mine, &theirs); err != nil {
				t.Fatal(err)
			}
			out[table] = [2]int{mine, theirs}
		}
		return out
	}
	before := left()
	for _, table := range []string{"progress", "prefs", "track_memory", "sessions"} {
		if n := before[table]; n[0] != 1 || n[1] != 1 {
			t.Fatalf("%s holds %v rows of the owner's and the kid's, want one each", table, n)
		}
	}
	me := e.everybody(owner)[0].ID
	e.want("the owner", 409, e.do("DELETE", "/api/people/"+me, remote, owner, nil))
	e.want("the kid", 200, e.do("DELETE", "/api/people/"+kid, remote, owner, nil))
	for table, n := range left() {
		if n[1] != 0 || n[0] != before[table][0] {
			t.Errorf("%s holds %v rows of the owner's and of others, was %v", table, n, before[table])
		}
	}
	var reports int
	e.s.db.QueryRow(`SELECT count(*) FROM device_reports`).Scan(&reports)
	if reports != 1 {
		t.Errorf("%d devices' reports are kept, want the owner's alone", reports)
	}
	e.want("the kid's TV", 401, e.do("GET", "/api/movies", remote, telly, nil))
	e.want("the kid's film", 403, e.do("GET", p.URL, remote, nil, nil))
	e.want("the kid signing in", 401, e.login(remote, "kid", "the kid's password"))
	e.want("taking the kid out again", 404, e.do("DELETE", "/api/people/"+kid, remote, owner, nil))
	if people := e.everybody(owner); len(people) != 1 {
		t.Errorf("people: %+v", people)
	}
	// The name is free again.
	e.add(owner, "kid", "another kid's password")
}

// tablesOfPeople lists the tables that keep something for a person.
func tablesOfPeople(t *testing.T, e *env) []string {
	t.Helper()
	rows, err := e.s.db.Query(`SELECT m.name FROM sqlite_schema m JOIN pragma_table_info(m.name) c WHERE m.type='table' AND c.name='user_id' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		rows.Scan(&name)
		out = append(out, name)
	}
	if len(out) < 4 {
		t.Fatalf("only these tables keep something for a person: %v", out)
	}
	return out
}

// Whatever is kept for a person must go when they do, in tables made later
// too.
func TestEveryTableOfAPersonsGoesWithThem(t *testing.T) {
	e := newEnv(t)
	for _, table := range tablesOfPeople(t, e) {
		var to, onDelete string
		err := e.s.db.QueryRow(`SELECT "table", on_delete FROM pragma_foreign_key_list(?) WHERE "from"='user_id'`, table).Scan(&to, &onDelete)
		if err != nil || to != "users" || onDelete != "CASCADE" {
			t.Errorf("%s.user_id refers to %q and on deletion does %q (%v); it must be REFERENCES users(id) ON DELETE CASCADE", table, to, onDelete, err)
		}
	}
}
