package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

func (e *env) devices(c *http.Cookie) []signInView {
	e.t.Helper()
	w := e.do("GET", "/api/sign-ins", remote, c, nil)
	if w.Code != 200 {
		e.t.Fatalf("the list of devices: %d %s", w.Code, w.Body)
	}
	var out struct{ SignIns []signInView }
	decode(e.t, w, &out)
	return out.SignIns
}

// deviceOf finds the line of the list that is the device a cookie is on.
func (e *env) deviceOf(c *http.Cookie) signInView {
	e.t.Helper()
	for _, v := range e.devices(c) {
		if v.ThisDevice {
			return v
		}
	}
	e.t.Fatal("the list of devices does not say which one is asking")
	return signInView{}
}

func TestWhatADeviceIsCalled(t *testing.T) {
	const apple = " AppleWebKit/605.1.15 (KHTML, like Gecko)"
	const chrome = " AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0"
	for userAgent, want := range map[string]string{
		iPhone: "iPhone, Safari",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)" + apple + " Mobile/15E148":                                                "iPhone, from the Home Screen",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)" + apple + " CriOS/130.0.6723.90 Mobile/15E148 Safari/604.1":               "iPhone, Chrome",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)" + apple + " FxiOS/132.0 Mobile/15E148 Safari/605.1.15":                    "iPhone, Firefox",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)" + apple + " Version/18.0 EdgiOS/130.0.2849.80 Mobile/15E148 Safari/604.1": "iPhone, Edge",
		"Mozilla/5.0 (iPad; CPU OS 16_7 like Mac OS X)" + apple + " Version/16.6 Mobile/15E148 Safari/604.1":                               "iPad, Safari",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" + apple + " Version/18.1 Safari/605.1.15":                                        "Mac, Safari",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:132.0) Gecko/20100101 Firefox/132.0":                                             "Mac, Firefox",
		laptop: "Windows PC, Chrome",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64)" + chrome + " Safari/537.36 Edg/130.0.0.0":                                                                "Windows PC, Edge",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64)" + chrome + " Safari/537.36 OPR/115.0.0.0":                                                                "Windows PC, Opera",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:132.0) Gecko/20100101 Firefox/132.0":                                                                   "Windows PC, Firefox",
		"Mozilla/5.0 (Linux; Android 10; K)" + chrome + " Mobile Safari/537.36":                                                                              "Android phone, Chrome",
		"Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S911B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36": "Android phone, Samsung Internet",
		"Mozilla/5.0 (Linux; Android 10; K)" + chrome + " Safari/537.36":                                                                                     "Android tablet, Chrome",
		"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0)" + chrome + " Safari/537.36":                                                                               "Chromebook, Chrome",
		"Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0":                                                                             "Linux PC, Firefox",
		tv: "TV",
		"Mozilla/5.0 (Web0S; Linux/SmartTV) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/108.0.5359.211 Safari/537.36 WebAppManager": "TV",
		"Mozilla/5.0 (something new)":   "Another device",
		"python-requests/2.32.3":        "A program (python-requests)",
		"Courier/1.4 (Windows NT 10.0)": "A program (Courier)",
		"curl/8.5.0":                    "A program (curl)",
		"node":                          "A program (node)",
		"Go-http-client/1.1":            "A program (Go-http-client)",
		"Mozilla/5.0 (Windows NT; Windows NT 10.0; en-US) WindowsPowerShell/5.1.19041.1682": "A program (PowerShell)",
		"":                                 "A program",
		"<script>alert(1)</script>/1":      "A program (scriptalert1)",
		strings.Repeat("long", 100) + "/1": "A program (" + strings.Repeat("long", 10) + ")",
	} {
		if got := deviceName(userAgent); got != want {
			t.Errorf("%.90q is called %q, want %q", userAgent, got, want)
		}
	}
}

func TestTheListOfYourDevices(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	phone := e.signIn(iPhone)
	e.add(owner, "kid", "the kid's password")
	kid := e.signInAs("kid", "the kid's password", tv)

	list := e.devices(phone)
	if len(list) != 2 {
		t.Fatalf("the owner is signed in on two devices, the list says %+v", list)
	}
	me := e.deviceOf(phone)
	if me.Name != "iPhone, Safari" || me.Kind != me.Name || me.SignIns != 1 || me.Watching || me.SignedInAt == 0 || me.LastUsedAt < me.SignedInAt {
		t.Errorf("the phone: %+v", me)
	}
	if mine := e.deviceOf(owner); mine.ID == me.ID {
		t.Errorf("two devices are told that they are the same one: %+v", mine)
	}
	if theirs := e.devices(kid); len(theirs) != 1 || theirs[0].Name != "TV" || !theirs[0].ThisDevice {
		t.Errorf("the kid's list: %+v", theirs)
	}

	// A name of one's own, and back.
	name := func(c *http.Cookie, id, to string) int {
		return e.do("PUT", "/api/sign-ins/"+id+"/name", remote, c, map[string]string{"name": to}).Code
	}
	if code := name(owner, me.ID, "  Kitchen phone "); code != 200 { // from another of the same person's devices
		t.Fatalf("giving the phone a name: %d", code)
	}
	if got := e.deviceOf(phone); got.Name != "Kitchen phone" || got.Kind != "iPhone, Safari" {
		t.Errorf("after giving it a name: %+v", got)
	}
	for what, bad := range map[string]string{"a line break": "one\ntwo", "an invisible sign": "a\u202eb", "65 letters": strings.Repeat("x", 65)} {
		if code := name(phone, me.ID, bad); code != 400 {
			t.Errorf("a name with %s: %d", what, code)
		}
	}
	if code := name(phone, me.ID, " "); code != 200 || e.deviceOf(phone).Name != "iPhone, Safari" {
		t.Errorf("taking the name away: %d, %+v", code, e.deviceOf(phone))
	}

	// Nobody but the owner reaches anybody else's devices, and nobody at
	// all by the routes for one's own.
	telly := e.deviceOf(kid).ID
	for _, c := range []struct {
		what string
		who  *http.Cookie
		id   string
	}{{"the kid, the owner's phone", kid, me.ID}, {"the owner, the kid's TV", owner, telly}, {"a made-up id", owner, ids.New()}, {"nonsense", owner, "nonsense"}} {
		if code := name(c.who, c.id, "taken over"); code != 404 {
			t.Errorf("%s: giving a name answered %d", c.what, code)
		}
		if w := e.do("DELETE", "/api/sign-ins/"+c.id, remote, c.who, nil); w.Code != 404 {
			t.Errorf("%s: signing out answered %d", c.what, w.Code)
		}
	}
	e.want("the phone after all that", 200, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("the TV after all that", 200, e.do("GET", "/api/movies", remote, kid, nil))
}

// Signing a device out ends its film at once, whichever way the film
// reaches it, and nobody else's.
func TestSigningADeviceOutEndsWhatItPlays(t *testing.T) {
	e := filmWith(t, []string{`0,'video','h264',1,0,0,0,'',''`, `1,'audio','dts',1,0,0,0,'eng',''`}, nil)
	e.pretendConverter(t)
	owner := e.c
	clip := e.firstItem(owner, "clip")
	type watched struct{ list, stream string }
	watch := func(c *http.Cookie) (w watched) {
		t.Helper()
		e.c = c
		e.do("POST", "/api/capabilities", remote, c, map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true},
			"video": map[string]bool{"h264": true}, "audio": map[string]bool{"aac": true, "ac3": true}, "hls": true})
		w.list = e.play(t).URL
		var original playOut
		decode(t, e.do("POST", "/api/items/"+clip+"/play", remote, c, nil), &original)
		w.stream = original.URL
		if !strings.HasPrefix(w.list, "/hls/") || !strings.HasPrefix(w.stream, "/stream/") {
			t.Fatalf("addresses: %+v", w)
		}
		return w
	}
	check := func(when string, w watched, on bool) {
		t.Helper()
		list, stream := e.do("GET", w.list, remote, nil, nil).Code, e.do("GET", w.stream, remote, nil, nil).Code
		if on && (list != 200 || stream != 200) || !on && (list < 400 || stream != 403) {
			t.Errorf("%s: the repackaged film answers %d, the original file %d", when, list, stream)
		}
	}
	phone, tablet := e.signIn(iPhone), e.signIn(laptop)
	onPhone, onTablet := watch(phone), watch(tablet)
	check("the phone, before", onPhone, true)
	if v := e.deviceOf(phone); !v.Watching {
		t.Errorf("the phone has a film open, the list says %+v", v)
	}
	if v := e.deviceOf(owner); v.Watching {
		t.Errorf("the owner's browser has no film open, the list says %+v", v)
	}
	open := e.s.hls.Sessions()
	e.want("signing the phone out from another device", 200, e.do("DELETE", "/api/sign-ins/"+e.deviceOf(phone).ID, remote, owner, nil))
	check("the phone, after", onPhone, false)
	check("the tablet, after", onTablet, true)
	if n := e.s.hls.Sessions(); n != open-1 {
		t.Errorf("%d films were open for conversion, %d are now", open, n)
	}
	e.want("the phone asking for its list", 401, e.do("GET", "/api/sign-ins", remote, phone, nil))
	var reports int
	e.s.db.QueryRow(`SELECT count(*) FROM device_reports`).Scan(&reports)
	if reports != 2 { // the owner's browser and the tablet
		t.Errorf("what %d devices can play is still kept", reports)
	}

	// All others at once.
	again := e.signIn(iPhone)
	onAgain := watch(again)
	w := e.do("POST", "/api/sign-ins/end-others", remote, tablet, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ended":2`) {
		t.Errorf("signing out everywhere else: %d %s", w.Code, w.Body)
	}
	check("the phone, signed in again, after", onAgain, false)
	check("the tablet, which asked", onTablet, true)
	e.want("the owner's browser", 401, e.do("GET", "/api/movies", remote, owner, nil))

	// And the device that asks itself.
	w = e.do("DELETE", "/api/sign-ins/"+e.deviceOf(tablet).ID, remote, tablet, nil)
	cookies := w.Result().Cookies()
	if w.Code != 200 || len(cookies) == 0 || cookies[len(cookies)-1].MaxAge >= 0 {
		t.Errorf("signing out the device that asks: %d %s, cookies %v", w.Code, w.Body, cookies)
	}
	check("the tablet, after signing itself out", onTablet, false)
	if n := e.s.hls.Sessions(); n != 0 {
		t.Errorf("%d films are still open for conversion with nobody signed in", n)
	}
}

// A program that signs in every time it runs is one line, however often
// that was. Browsers never share one, even two that look the same.
func TestAProgramIsOneLineInTheList(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	const program = "python-requests/2.32.3"
	first := e.signIn(program)
	e.want("naming it", 200, e.do("PUT", "/api/sign-ins/"+e.deviceOf(first).ID+"/name", remote, owner, map[string]string{"name": "Courier"}))
	for i := 0; i < 5; i++ {
		e.signIn(program)
	}
	e.signIn("python-requests/2.33.0") // it was updated
	e.add(owner, "kid", "the kid's password")
	kids := e.signInAs("kid", "the kid's password", program)
	phones := []*http.Cookie{e.signIn(iPhone), e.signIn(iPhone)}
	var line signInView
	list := e.devices(owner)
	for _, v := range list {
		if v.SignIns > 1 {
			line = v
		}
	}
	if len(list) != 4 || line.SignIns != 7 || line.Name != "Courier" || line.Kind != "A program (python-requests)" {
		t.Fatalf("a browser, a program that signed in seven times and two phones are listed as %+v", list)
	}
	if w := e.do("DELETE", "/api/sign-ins/"+line.ID, remote, owner, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"ended":7`) {
		t.Errorf("signing the program out: %d %s", w.Code, w.Body)
	}
	e.want("the program's first sign-in", 401, e.do("GET", "/api/libraries", remote, first, nil))
	e.want("the same program, signed in by somebody else", 200, e.do("GET", "/api/movies", remote, kids, nil))
	e.want("signing one phone out", 200, e.do("DELETE", "/api/sign-ins/"+e.deviceOf(phones[0]).ID, remote, owner, nil))
	e.want("the other phone", 200, e.do("GET", "/api/movies", remote, phones[1], nil))
}

// A program that signs in anew every time it runs never uses its old
// sign-ins again, so they run out one after the other. The name that its
// person gave it has to outlast them.
func TestAProgramKeepsTheNameItWasGiven(t *testing.T) {
	e := newEnv(t)
	e.setup()
	owner := e.signIn(laptop)
	const program = "Relay/1.0"
	kid := e.add(owner, "kid", "the kid's password")
	pass := func(days int) { // so many days go by, in which the owner's laptop is used and nothing else
		t.Helper()
		e.usesWritten()
		if _, err := e.s.db.Exec(`UPDATE sessions SET created_at=created_at-?1, last_seen_at=last_seen_at-?1 WHERE device_name<>?2`, int64(time.Duration(days)*aDay/time.Second), laptop); err != nil {
			t.Fatal(err)
		}
	}
	line := func() signInView {
		t.Helper()
		for _, v := range e.devices(owner) {
			if v.Kind == "A program (Relay)" {
				return v
			}
		}
		t.Fatal("the program is not in the list")
		return signInView{}
	}
	name := func(to string) {
		t.Helper()
		e.want("naming it", 200, e.do("PUT", "/api/sign-ins/"+line().ID+"/name", remote, owner, map[string]string{"name": to}))
	}
	e.signIn(program)
	e.signIn(iPhone)
	name("Courier")
	for _, agent := range []string{program, program, "Relay/1.1", "Relay/2.0"} { // updated now and then
		pass(100)
		e.signIn(agent)
		if v := line(); v.Name != "Courier" {
			t.Fatalf("100 days later, signed in anew as %s: %+v, want the name it was given", agent, v)
		}
	}
	// Also when none of its sign-ins stands any more.
	e.want("signing it out", 200, e.do("DELETE", "/api/sign-ins/"+line().ID, remote, owner, nil))
	e.signIn(program)
	if v := line(); v.Name != "Courier" || v.SignIns != 1 {
		t.Errorf("signed in again after being signed out: %+v", v)
	}
	pass(400)
	e.signIn(program)
	if v := line(); v.Name != "Courier" || v.SignIns != 1 {
		t.Errorf("signed in again after more than a year: %+v", v)
	}

	// Another name, or none, stays as well, whatever the sign-ins that have
	// ended were called. The last one made may be among those.
	newest := e.signIn(program)
	name("Messenger")
	e.want("the program signing itself out", 200, e.do("POST", "/api/logout", remote, newest, nil))
	name("Post")
	pass(1) // the line goes by the sign-in that was used last, which is the next one then
	e.signIn(program)
	if v := line(); v.Name != "Post" {
		t.Errorf("given another name, then signed in anew: %+v", v)
	}
	name("")
	pass(1)
	e.signIn(program)
	if v := line(); v.Name != v.Kind {
		t.Errorf("its name taken away, then signed in anew: %+v", v)
	}
	name("Courier")

	// It is this person's program that has the name: not another program,
	// not the same one signed in by somebody else, and no browser, since two
	// that look the same are two devices.
	e.signIn("Other/1.0")
	e.want("naming the phone", 200, e.do("PUT", "/api/sign-ins/"+e.deviceOf(e.signIn(iPhone)).ID+"/name", remote, owner, map[string]string{"name": "Kitchen phone"}))
	second := e.signIn(iPhone)
	if v := e.deviceOf(second); v.Name != "iPhone, Safari" {
		t.Errorf("another phone that looks the same: %+v", v)
	}
	silent := e.signIn("") // a program that does not say what it is
	e.want("naming it", 200, e.do("PUT", "/api/sign-ins/"+e.deviceOf(silent).ID+"/name", remote, owner, map[string]string{"name": "My script"}))
	if v := e.deviceOf(e.signIn(tv)); v.Name != v.Kind {
		t.Errorf("a TV that signs in after a program without a name of its own was: %+v", v)
	}
	names := map[string]int{}
	for _, v := range e.devices(owner) {
		names[v.Name]++
	}
	if names["Courier"] != 1 || names["A program (Other)"] != 1 || names["Kitchen phone"] != 1 {
		t.Errorf("the owner's list: %v", names)
	}
	e.signInAs("kid", "the kid's password", program)
	for _, p := range e.everybody(owner) {
		if p.ID == kid && (len(p.SignIns) != 1 || p.SignIns[0].Name != "A program (Relay)") {
			t.Errorf("the same program signed in by the kid: %+v", p.SignIns)
		}
	}
}

func TestTheOwnerSeesAndEndsEverybodysSignIns(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	kidID, otherID := e.add(owner, "kid", "the kid's password"), e.add(owner, "other", "another password")
	telly, phone := e.signInAs("kid", "the kid's password", tv), e.signInAs("kid", "the kid's password", iPhone)
	other := e.signInAs("other", "another password", laptop)
	people := e.everybody(owner)
	devices := map[string][]string{}
	for _, p := range people {
		for _, v := range p.SignIns {
			devices[p.Name] = append(devices[p.Name], v.Name)
			if v.ThisDevice != (p.Name == "owner") {
				t.Errorf("%s's %s: this device %v", p.Name, v.Name, v.ThisDevice)
			}
		}
	}
	if len(people) != 3 || len(devices["owner"]) != 1 || len(devices["kid"]) != 2 || len(devices["other"]) != 1 || devices["other"][0] != "Windows PC, Chrome" {
		t.Fatalf("everybody's devices: %v", devices)
	}
	tellyID := e.deviceOf(telly).ID
	e.want("the kid's TV as if it were somebody else's", 404, e.do("DELETE", "/api/people/"+otherID+"/sign-ins/"+tellyID, remote, owner, nil))
	e.want("the kid's TV", 200, e.do("DELETE", "/api/people/"+kidID+"/sign-ins/"+tellyID, remote, owner, nil))
	e.want("the kid's TV asking", 401, e.do("GET", "/api/movies", remote, telly, nil))
	e.want("the kid's phone asking", 200, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("the kid's TV once more", 404, e.do("DELETE", "/api/people/"+kidID+"/sign-ins/"+tellyID, remote, owner, nil))
	e.want("everything of the kid's", 200, e.do("DELETE", "/api/people/"+kidID+"/sign-ins", remote, owner, nil))
	e.want("the kid's phone asking", 401, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("the third person's PC", 200, e.do("GET", "/api/movies", remote, other, nil))
	// All of the owner's own, apart from the one that asks.
	second := e.signIn(iPhone)
	e.want("everything of the owner's", 200, e.do("DELETE", "/api/people/"+people[0].ID+"/sign-ins", remote, owner, nil))
	e.want("the owner's phone", 401, e.do("GET", "/api/movies", remote, second, nil))
	e.want("the owner's browser, which asked", 200, e.do("GET", "/api/movies", remote, owner, nil))
	e.want("nonsense", 404, e.do("DELETE", "/api/people/nonsense/sign-ins", remote, owner, nil))
	e.want("more nonsense", 404, e.do("DELETE", "/api/people/nonsense/sign-ins/nonsense", remote, owner, nil))
}

// Whoever is signed in when the program is updated stays signed in, and
// finds their devices in the list, whichever version they come from.
func TestSignInsOfEarlierVersionsCarryOn(t *testing.T) {
	samples, _ := filepath.Glob(filepath.Join("..", "db", "testdata", "schema-*.db"))
	if len(samples) < 6 {
		t.Fatalf("only %d sample databases", len(samples))
	}
	for _, sample := range samples {
		t.Run(filepath.Base(sample), func(t *testing.T) {
			data := t.TempDir()
			old, err := os.ReadFile(sample)
			if err == nil {
				err = os.WriteFile(filepath.Join(data, db.FileName), old, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			d, err := db.Open(data)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { d.Close() })
			// As the earlier versions wrote them: the last use is the moment
			// the sign-in was made, and was never moved.
			sign := func(userAgent string, ago time.Duration) *http.Cookie {
				t.Helper()
				secret, hash := auth.NewToken()
				at := time.Now().Add(-ago).Unix()
				if _, err := d.Exec(`INSERT INTO sessions(id, token_hash, user_id, device_name, created_at, last_seen_at) SELECT ?, ?, id, ?, ?, ? FROM users`,
					ids.New(), hash, userAgent, at, at); err != nil {
					t.Fatal(err)
				}
				return &http.Cookie{Name: cookieName, Value: secret}
			}
			phone, telly, gone := sign(iPhone, 100*aDay), sign(tv, 170*aDay), sign(laptop, 181*aDay)
			s, err := New(Config{DB: d, DataDir: data, Version: "test", Port: 8177, Assets: fstest.MapFS{"index.html": {Data: []byte("app")}}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			e := &env{t: t, s: s}
			e.want("a phone that signed in 100 days ago", 200, e.do("GET", "/api/movies", remote, phone, nil))
			e.want("a TV that signed in 170 days ago", 200, e.do("GET", "/api/movies", remote, telly, nil))
			e.want("a PC that signed in 181 days ago", 401, e.do("GET", "/api/movies", remote, gone, nil))
			e.usesWritten()
			list := e.devices(phone)
			if len(list) != 2 {
				t.Fatalf("the list: %+v", list)
			}
			for _, v := range list {
				if want := map[bool]string{true: "iPhone, Safari", false: "TV"}[v.ThisDevice]; v.Name != want || time.Now().Unix()-v.LastUsedAt > 60 {
					t.Errorf("after the update: %+v, want %s, used just now", v, want)
				}
			}
			var place int64
			d.QueryRow(`SELECT position_ms FROM progress`).Scan(&place)
			if place != 42000 {
				t.Errorf("the place in the film is %d after the update, was 42000", place)
			}
		})
	}
}
