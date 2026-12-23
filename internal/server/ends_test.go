package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// opens has a device open a film that has to be repackaged for it, and
// returns the film's token (see hls.Manager.Owner).
func (e trackEnv) opens(t *testing.T, on *http.Cookie) string {
	t.Helper()
	e.want("what the device plays", 200, e.do("POST", "/api/capabilities", remote, on, map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true},
		"video": map[string]bool{"h264": true}, "audio": map[string]bool{"aac": true, "ac3": true}, "hls": true}))
	e.c = on
	token, ok := strings.CutSuffix(strings.TrimPrefix(e.play(t).URL, "/hls/"), "/index.m3u8")
	if !ok || e.s.hls.Owner(token) == "" {
		t.Fatalf("the film is not open for conversion (%q)", token)
	}
	return token
}

// There are many ways to end a sign-in. Whichever is used, the film that is
// open on that device is let go of at once, and the PC stops working on it.
// Nothing is asked for on the device afterwards in this test: a request with
// the old address would have the film closed as well, and a TV that has been
// switched off sends none.
func TestHoweverASignInEndsItsFilmEndsWithIt(t *testing.T) {
	e := filmWith(t, []string{`0,'video','h264',1,0,0,0,'',''`, `1,'audio','dts',1,0,0,0,'eng',''`}, nil)
	e.pretendConverter(t)
	send := func(method, target string, by *http.Cookie, body any) *httptest.ResponseRecorder {
		return e.do(method, target, remote, by, body)
	}
	const kids = "the kid's password"
	for _, way := range []struct {
		what   string
		owners bool // the TV is the owner's, not the kid's
		// end ends the TV's sign-in. phone is another device of the same person.
		end func(owner, phone, telly *http.Cookie, kid string) *httptest.ResponseRecorder
	}{
		{"signing out on the TV itself", false, func(_, _, telly *http.Cookie, _ string) *httptest.ResponseRecorder {
			return send("POST", "/api/logout", telly, nil)
		}},
		{"signing the TV out from the phone", false, func(_, phone, telly *http.Cookie, _ string) *httptest.ResponseRecorder {
			return send("DELETE", "/api/sign-ins/"+e.deviceOf(telly).ID, phone, nil)
		}},
		{"signing out all others from the phone", false, func(_, phone, _ *http.Cookie, _ string) *httptest.ResponseRecorder {
			return send("POST", "/api/sign-ins/end-others", phone, nil)
		}},
		{"changing the password on the phone", false, func(_, phone, _ *http.Cookie, _ string) *httptest.ResponseRecorder {
			return send("PUT", "/api/account/password", phone, map[string]string{"current": kids, "new": "one of the kid's own"})
		}},
		{"the owner signing the TV out", false, func(owner, _, telly *http.Cookie, kid string) *httptest.ResponseRecorder {
			return send("DELETE", "/api/people/"+kid+"/sign-ins/"+e.deviceOf(telly).ID, owner, nil)
		}},
		{"the owner signing the kid out everywhere", false, func(owner, _, _ *http.Cookie, kid string) *httptest.ResponseRecorder {
			return send("DELETE", "/api/people/"+kid+"/sign-ins", owner, nil)
		}},
		{"the owner setting a new password for the kid", false, func(owner, _, _ *http.Cookie, kid string) *httptest.ResponseRecorder {
			return send("PUT", "/api/people/"+kid+"/password", owner, map[string]string{"password": "a new password"})
		}},
		{"the owner taking the kid out", false, func(owner, _, _ *http.Cookie, kid string) *httptest.ResponseRecorder {
			return send("DELETE", "/api/people/"+kid, owner, nil)
		}},
		{"a new password set on the PC", true, func(_, _, _ *http.Cookie, _ string) *httptest.ResponseRecorder {
			return e.setNewPassword(e.newCode(), "a good password")
		}},
	} {
		t.Run(way.what, func(t *testing.T) {
			owner := e.signInAs("owner", "a good password", laptop)
			kid := e.add(owner, "the kid, "+way.what, kids)
			whose, password := "the kid, "+way.what, kids
			if way.owners {
				whose, password = "owner", "a good password"
			}
			telly, phone := e.signInAs(whose, password, tv), e.signInAs(whose, password, iPhone)
			onTelly, onLaptop := e.opens(t, telly), e.opens(t, owner)
			if w := way.end(owner, phone, telly, kid); w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			if e.s.hls.Owner(onTelly) != "" {
				t.Error("the film on the TV is still open for conversion")
			}
			// On the owner's laptop it goes on. (A new password set on the PC
			// signs the owner out there too.)
			if !way.owners && e.s.hls.Owner(onLaptop) == "" {
				t.Error("the film on the owner's laptop was closed as well")
			}
			var kept int
			if err := e.s.db.QueryRow(`SELECT count(*) FROM device_reports r JOIN sessions s ON s.id = r.session_id WHERE s.revoked_at IS NOT NULL`).Scan(&kept); err != nil || kept != 0 {
				t.Errorf("what %d signed-out devices can play is still kept (%v)", kept, err)
			}
			e.want("the TV after that", 401, send("GET", "/api/movies", telly, nil))
		})
	}
}

// A new password that cannot be saved changes nothing: nobody is signed out,
// and no film stops, for a password that is not there.
func TestAPasswordThatCannotBeSavedChangesNothing(t *testing.T) {
	e := filmWith(t, []string{`0,'video','h264',1,0,0,0,'',''`, `1,'audio','dts',1,0,0,0,'eng',''`}, nil)
	e.pretendConverter(t)
	owner := e.c
	kid := e.add(owner, "kid", "the kid's password")
	telly := e.signInAs("kid", "the kid's password", tv)
	film := e.opens(t, telly)
	// The database takes every step, and refuses all of it at the last one.
	for _, q := range []string{
		`CREATE TABLE test_nobody(who TEXT REFERENCES users(id) DEFERRABLE INITIALLY DEFERRED)`,
		`CREATE TRIGGER test_refuse AFTER UPDATE OF revoked_at ON sessions BEGIN INSERT INTO test_nobody VALUES('nobody'); END`,
	} {
		if _, err := e.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	set := func() *httptest.ResponseRecorder {
		return e.do("PUT", "/api/people/"+kid+"/password", remote, owner, map[string]string{"password": "a new password"})
	}
	e.want("a new password that cannot be saved", 500, set())
	if e.s.hls.Owner(film) == "" {
		t.Error("the film on the kid's TV was closed for it")
	}
	e.want("the kid's TV", 200, e.do("GET", "/api/movies", remote, telly, nil))
	e.want("the password the kid had", 200, e.login(remote, "kid", "the kid's password"))
	if _, err := e.s.db.Exec(`DROP TRIGGER test_refuse`); err != nil {
		t.Fatal(err)
	}
	e.want("the same once it can be saved", 200, set())
	e.want("the kid's TV, now", 401, e.do("GET", "/api/movies", remote, telly, nil))
}
