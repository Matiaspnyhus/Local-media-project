package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// Whose a route is. Every route has its line in the table below, and the
// line says what the answer may hold.
const (
	// anyone: nobody has to be signed in. The answer says nothing about
	// the household.
	anyone = "anyone"
	// newPC: the PC itself, until somebody has set the program up.
	newPC = "the PC, before setup"
	// atThePC: whoever sits at the PC and was sent there by the program
	// itself, for setting a new password when the old one is forgotten.
	atThePC = "whoever sits at the PC, with a code"
	// films: what there is to watch, the same for everybody who is signed
	// in, with the asker's own places and marks in it and nobody else's.
	films = "everybody: the films"
	// own: the asker's own places, marks, languages, password and devices.
	// Nobody reaches anybody else's by it.
	own = "everybody: their own"
	// aboutPC: the little that everybody may know about the PC: the
	// addresses other devices reach it by, and whether it can convert.
	aboutPC = "everybody: about the PC"
	// owners: folders, the PC's settings, updates, the support file and
	// the other people.
	owners = "the owner"
	// handedOut: whoever holds an address that was made for one film and
	// one sign-in, and that ends with it.
	handedOut = "the holder of a link"
)

var whose = map[string]string{
	"GET /health":     anyone,
	"GET /api/state":  anyone, // to somebody signed in, their own name and role
	"POST /api/login": anyone,

	"GET /api/setup/folders": newPC,
	"POST /api/setup":        newPC,

	"POST /api/new-password/code":  atThePC, // for another copy of the program
	"POST /api/new-password/check": atThePC,
	"POST /api/new-password":       atThePC,

	"GET /api/home":                           films, // also how many files the PC has yet to look at
	"GET /api/movies":                         films,
	"GET /api/shows":                          films,
	"GET /api/shows/{id}":                     films,
	"GET /api/search":                         films,
	"POST /api/items/{id}/play":               films,
	"GET /api/items/{id}/poster":              films,
	"POST /api/items/{id}/open-local":         films, // on the PC itself only
	"GET /api/items/{id}/handoff":             films,
	"GET /api/items/{id}/handoff.xspf":        films,
	"GET /api/files/{fileID}/subtitles/{key}": films,

	"POST /api/logout":              own,
	"PUT /api/account/password":     own,
	"GET /api/sign-ins":             own,
	"PUT /api/sign-ins/{id}/name":   own,
	"DELETE /api/sign-ins/{id}":     own,
	"POST /api/sign-ins/end-others": own,
	"POST /api/capabilities":        own,
	"PUT /api/items/{id}/progress":  own,
	"PUT /api/items/{id}/choice":    own,
	"PUT /api/items/{id}/watched":   own,
	"DELETE /api/items/{id}/place":  own,
	"POST /api/hls/{token}/stop":    own,
	"GET /api/prefs":                own,
	"PUT /api/prefs":                own,
	"POST /api/client-events":       own, // it goes into the support file, which only the owner sees

	"GET /api/diagnostics":    aboutPC,
	"GET /api/connect":        aboutPC,
	"GET /api/connect/qr.png": aboutPC,

	"GET /api/people":                           owners,
	"POST /api/people":                          owners,
	"PUT /api/people/{id}/password":             owners,
	"DELETE /api/people/{id}":                   owners,
	"DELETE /api/people/{id}/sign-ins":          owners,
	"DELETE /api/people/{id}/sign-ins/{signIn}": owners,
	"GET /api/folders":                          owners,
	"GET /api/libraries":                        owners,
	"POST /api/libraries":                       owners,
	"POST /api/libraries/scan":                  owners,
	"GET /api/libraries/unreadable":             owners,
	"POST /api/libraries/unreadable":            owners,
	"DELETE /api/libraries/{id}":                owners,
	"POST /api/libraries/{id}/moved":            owners,
	"DELETE /api/notices/{id}":                  owners,
	"GET /api/support-bundle":                   owners,
	"GET /api/settings":                         owners,
	"PUT /api/settings/auto-update":             owners,
	"PUT /api/settings/tmdb":                    owners,
	"PUT /api/settings/online":                  owners,
	"GET /api/update":                           owners,
	"POST /api/update/check":                    owners,
	"POST /api/update/install":                  owners,
	"POST /api/update/undo":                     owners,

	"GET /stream/{fileID}":         handedOut,
	"GET /hls/{token}/index.m3u8":  handedOut,
	"GET /hls/{token}/init.mp4":    handedOut,
	"GET /hls/{token}/seg-{n}.m4s": handedOut,
}

// A route cannot be added without saying here whose it is, and its policy
// has to say the same.
func TestEveryRouteIsSomebodys(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	e.add(owner, "kid", "the kid's password")
	kid := e.signInAs("kid", "the kid's password", tv)
	policies := map[string]Policy{anyone: Public, newPC: SetupLocal, atThePC: ThisPC, films: Session, own: Session, aboutPC: Session, owners: Owner, handedOut: SignedLink}
	fill := strings.NewReplacer("{id}", ids.New(), "{fileID}", ids.New(), "{signIn}", ids.New(), "{key}", "x", "{token}", ids.New(), "{n}", "0")
	seen := map[string]bool{}
	for _, rt := range e.s.Routes() {
		key := rt.Method + " " + rt.Pattern
		seen[key] = true
		is, ok := whose[key]
		if !ok {
			t.Errorf("%s has no line in the table that says whose it is", key)
			continue
		}
		if want := policies[is]; rt.Policy != want {
			t.Errorf("%s is for %s, which takes the policy %s; it has %s", key, is, want, rt.Policy)
		}
		if key == "POST /api/logout" || key == "POST /api/login" {
			continue // the one would end the test, the other wants a password
		}
		// Asked by somebody who is signed in and is not the owner.
		w := e.do(rt.Method, fill.Replace(rt.Pattern), remote, kid, map[string]string{})
		if refused := w.Code == 401 || (w.Code == 403 && strings.Contains(w.Body.String(), "Only the owner")); refused != (is == owners) {
			t.Errorf("%s is for %s; to somebody who is not the owner it answers %d %s", key, is, w.Code, w.Body)
		}
	}
	for key := range whose {
		if !seen[key] {
			t.Errorf("%s is in the table but is no route", key)
		}
	}
}

// Everybody has places, marks and languages of their own, and is shown
// nothing of anybody else's, of the PC's folders, or of its settings.
func TestNobodyIsShownWhatIsNotTheirs(t *testing.T) {
	e := filmWith(t, []string{`0,'video','h264',1,0,0,0,'',''`, `1,'audio','aac',1,0,0,0,'eng',''`, `2,'audio','aac',0,0,0,0,'dan',''`},
		map[string]string{"Track Film (2019).en.srt": oneCue})
	e.pretendConverter(t) // without one, a device is given the first sound track whatever is picked
	owner := e.c
	if _, err := e.s.db.Exec(`UPDATE users SET name='Ingrid'`); err != nil {
		t.Fatal(err)
	}
	e.s.setSetting("tmdb_key", "the-secret-key")
	e.s.setSetting("online_lookups", "off")
	e.add(owner, "Sindre", "a first password")
	e.add(owner, "Third Person", "another password")
	kid := e.signInAs("Sindre", "a first password", tv)
	e.do("POST", "/api/capabilities", remote, kid, map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true},
		"video": map[string]bool{"h264": true}, "audio": map[string]bool{"aac": true}, "hls": true})
	film := "/api/items/" + e.film
	languages := []string{"en", "da"} // of the film's sound tracks
	put := func(c *http.Cookie, at int64, track int) {
		t.Helper()
		e.want("a place", 200, e.do("PUT", film+"/progress", remote, c, map[string]int64{"positionMs": at, "durationMs": 5400000}))
		lang := languages[track]
		e.want("a choice", 200, e.do("PUT", film+"/choice", remote, c, map[string]any{"audioLang": lang, "subLang": "", "subsOn": false, "audioIndex": track, "subKey": ""}))
		e.want("languages", 200, e.do("PUT", "/api/prefs", remote, c, map[string]string{"audioLang": lang, "subLang": lang, "subs": "always"}))
	}
	put(owner, 4242424, 1)
	e.want("a name for a device", 200, e.do("PUT", "/api/sign-ins/"+e.deviceOf(owner).ID+"/name", remote, owner, map[string]string{"name": "Desk upstairs"}))

	// Everything Sindre can ask for, before having watched anything.
	shown := map[string]string{}
	ask := func(method, target string, body any) string {
		t.Helper()
		w := e.do(method, target, remote, kid, body)
		if w.Code != 200 && !strings.HasPrefix(target, film+"/poster") && !strings.HasPrefix(target, "/api/connect/qr") {
			t.Errorf("%s %s: %d %s", method, target, w.Code, w.Body)
		}
		shown[method+" "+target] = w.Body.String()
		return w.Body.String()
	}
	var p playAnswer
	if err := json.Unmarshal([]byte(ask("POST", film+"/play", nil)), &p); err != nil || len(p.Subtitles) != 1 {
		t.Fatalf("Play: %v %+v", err, p)
	}
	for _, rt := range e.s.Routes() {
		if rt.Method != "GET" || rt.Policy != Session || strings.Contains(rt.Pattern, "/shows/{id}") {
			continue
		}
		target := strings.NewReplacer("{id}", e.film, "/api/files/{fileID}/subtitles/{key}", p.Subtitles[0].URL).Replace(rt.Pattern)
		if strings.HasSuffix(target, "/search") {
			target += "?q=" + url.QueryEscape("track film")
		}
		ask("GET", target, nil)
	}
	ask("GET", "/api/state", nil)
	ask("GET", p.URL, nil)
	folder, _ := json.Marshal(e.media)
	data, _ := json.Marshal(e.s.dataDir)
	for what, secret := range map[string]string{
		"where the films are": e.media, "where the films are, as JSON": strings.Trim(string(folder), `"`),
		"where the program keeps its data": e.s.dataDir, "where the program keeps its data, as JSON": strings.Trim(string(data), `"`),
		"the owner's name": "Ingrid", "somebody else's name": "Third Person", "the owner's place in the film": "4242424",
		"the owner's language": `"da","selected":true`, "the owner's device": "Desk upstairs", "a key saved on the PC": "the-secret-key",
	} {
		for asked, body := range shown {
			if strings.Contains(body, secret) {
				t.Errorf("%s shows somebody who is not the owner %s: %.300s", asked, what, body)
			}
		}
	}
	if len(shown) < 14 {
		t.Errorf("only %d things were asked for: %v", len(shown), shown)
	}
	// The same words are what the owner is shown, so they would have been
	// found.
	theirs := ""
	for _, target := range []string{"/api/libraries", "/api/people", "/api/home", "/api/sign-ins"} {
		theirs += e.do("GET", target, remote, owner, nil).Body.String()
	}
	theirs += e.do("POST", film+"/play", remote, owner, nil).Body.String()
	for _, secret := range []string{strings.Trim(string(folder), `"`), "Ingrid", "Third Person", "4242424", `"da","selected":true`, "Desk upstairs"} {
		if !strings.Contains(theirs, secret) {
			t.Errorf("not even the owner is shown %q", secret)
		}
	}

	// Each has their own, and one does not move the other's.
	put(kid, 1111000, 0)
	for _, who := range []struct {
		name, lang string
		c          *http.Cookie
		at         int64
	}{{"Ingrid", "da", owner, 4242424}, {"Sindre", "en", kid, 1111000}} {
		var home struct{ Continue []itemView }
		decode(t, e.do("GET", "/api/home", remote, who.c, nil), &home)
		if len(home.Continue) != 1 || home.Continue[0].PositionMs != who.at {
			t.Errorf("%s goes on watching %+v, want one film at %d", who.name, home.Continue, who.at)
		}
		if body := e.do("GET", "/api/prefs", remote, who.c, nil).Body.String(); !strings.Contains(body, `"audioLang":"`+who.lang+`"`) {
			t.Errorf("%s's languages: %s", who.name, body)
		}
		var p playAnswer
		decode(t, e.do("POST", film+"/play", remote, who.c, nil), &p)
		for _, a := range p.Audio {
			if a.Selected != (a.Language == who.lang) {
				t.Errorf("%s's film starts with this sound: %+v", who.name, p.Audio)
			}
		}
	}
}

// Another program of the owner's signs in, looks at the folders and has
// them gone through. It is not a browser, and sends what is here and no
// more. This must go on working as it is.
func TestTheOwnersOtherProgramCanStillAskForAScan(t *testing.T) {
	for _, from := range []string{local, remote} {
		e := newEnv(t)
		e.setup()
		headers := map[string]string{"X-Requested-With": "localmedia", "Content-Type": "application/json", "User-Agent": "Courier/1.4"}
		host := phoneHost
		if from == local {
			host = pcHost
		}
		for run := 0; run < 3; run++ { // it signs in anew each time
			w := e.ask("POST", "/api/login", from, host, nil, headers, `{"name":"owner","password":"a good password"}`)
			c := sessionCookie(w)
			if w.Code != 200 || w.Body.String() != "{\"ok\":true}\n" || c == nil {
				t.Fatalf("signing in from %s: %d %s", from, w.Code, w.Body)
			}
			c = &http.Cookie{Name: c.Name, Value: c.Value} // a program keeps the name and the value
			if state := e.ask("GET", "/api/state", from, host, c, nil, ""); !strings.Contains(state.Body.String(), `"role":"owner"`) {
				t.Errorf("who the program is signed in as: %s", state.Body)
			}
			w = e.ask("GET", "/api/libraries", from, host, c, nil, "")
			var libraries struct {
				Libraries []struct {
					ID, Name, Path string
					Files          int
				}
			}
			decode(t, w, &libraries)
			if w.Code != 200 || len(libraries.Libraries) != 1 || libraries.Libraries[0].Path != e.media || libraries.Libraries[0].Files != 2 {
				t.Errorf("the folders: %d %s", w.Code, w.Body)
			}
			w = e.ask("POST", "/api/libraries/scan", from, host, c, headers, "")
			var scan struct {
				OK   bool
				Scan struct{ Total int }
			}
			decode(t, w, &scan)
			if w.Code != 200 || !scan.OK || scan.Scan.Total != 2 {
				t.Errorf("the scan: %d %s", w.Code, w.Body)
			}
		}
	}
}
