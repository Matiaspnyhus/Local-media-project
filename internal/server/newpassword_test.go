package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

func (e *env) newCode() string {
	e.t.Helper()
	code, err := e.s.NewPasswordCode()
	if err != nil || !ids.Valid(code) {
		e.t.Fatalf("the code for a new password: %q %v", code, err)
	}
	return code
}

// setNewPassword is what the page sends, from the PC itself.
func (e *env) setNewPassword(code, password string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do("POST", "/api/new-password", local, nil, map[string]string{"code": code, "password": password})
}

func TestAForgottenPasswordIsReplacedOnThePC(t *testing.T) {
	e := newEnv(t)
	phone := e.setup()
	e.add(phone, "kid", "the kid's password")
	kid := e.signInAs("kid", "the kid's password", tv)
	code := e.newCode()

	// The page is the program's own, and anybody may be shown it.
	if w := e.do("GET", "/new-password?code="+code, local, nil, nil); w.Code != 200 || w.Body.String() != "<html>app</html>" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("the page: %d %s", w.Code, w.Body)
	}
	w := e.do("POST", "/api/new-password/check", local, nil, map[string]string{"code": code})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"owner"`) || sessionCookie(w) != nil {
		t.Errorf("asking whether the code is good: %d %s", w.Code, w.Body)
	}
	e.want("a password that is too short", 400, e.setNewPassword(code, "short"))
	e.want("the owner's phone, while nothing has been changed", 200, e.do("GET", "/api/movies", remote, phone, nil))

	w = e.setNewPassword(code, "a brand new password")
	browser := sessionCookie(w)
	var out struct {
		OK    bool
		Name  string
		Ended int
	}
	decode(t, w, &out)
	if w.Code != 200 || !out.OK || out.Name != "owner" || out.Ended != 1 || browser == nil {
		t.Fatalf("setting a new password: %d %s, cookie %v", w.Code, w.Body, browser)
	}
	e.want("the browser it was set in", 200, e.do("GET", "/api/people", local, browser, nil))
	e.want("the owner's phone", 401, e.do("GET", "/api/movies", remote, phone, nil))
	e.want("the kid's TV, which has nothing to do with it", 200, e.do("GET", "/api/movies", remote, kid, nil))
	e.want("the old password", 401, e.login(remote, "owner", "a good password"))
	e.want("the new password", 200, e.login(remote, "owner", "a brand new password"))
	e.want("the kid, with the password they had", 200, e.login(remote, "kid", "the kid's password"))

	// It was good for one new password.
	w = e.setNewPassword(code, "yet another password")
	if w.Code != 403 || !strings.Contains(w.Body.String(), "beside the clock") || sessionCookie(w) != nil {
		t.Errorf("the same code again: %d %s", w.Code, w.Body)
	}
	e.want("asking about it again", 403, e.do("POST", "/api/new-password/check", local, nil, map[string]string{"code": code}))
	e.want("the browser after that", 200, e.do("GET", "/api/people", local, browser, nil))
	if log := string(e.s.log.tail(1 << 20)); strings.Contains(log, code) {
		t.Errorf("the code is in the log:\n%s", log)
	}
}

func TestTheCodeForANewPasswordIsGoodForAQuarterOfAnHour(t *testing.T) {
	e := newEnv(t)
	e.setup()
	now := time.Now()
	e.s.reset.now = func() time.Time { return now }
	code := e.newCode()
	made := now
	check := func(code string) int {
		return e.do("POST", "/api/new-password/check", local, nil, map[string]string{"code": code}).Code
	}
	for after, want := range map[time.Duration]int{
		0: 200, 14*time.Minute + 59*time.Second: 200, 15 * time.Minute: 403, 24 * time.Hour: 403,
		-time.Second: 403, // the clock was put back: how old it is, nobody knows
	} {
		now = made.Add(after)
		if got := check(code); got != want {
			t.Errorf("%v after it was made the code is answered %d, want %d", after, got, want)
		}
	}
	now = made.Add(16 * time.Minute)
	e.want("setting a password too late", 403, e.setNewPassword(code, "a brand new password"))
	now = made
	// The PC slept: the clock that counts how long it was awake says one
	// second, the clock on the wall says a night.
	morning := time.Now()
	e.s.reset.now = func() time.Time { return morning.Add(time.Second) }
	if got := check(e.newCode()); got != 200 {
		t.Errorf("a fresh code is answered %d", got)
	}
	e.s.reset.made = e.s.reset.made.Add(-8 * time.Hour)
	if got := check(e.s.reset.code); got != 403 {
		t.Errorf("a code from last night is answered %d", got)
	}

	// There is one at a time.
	first, second := e.newCode(), e.newCode()
	if first == second || check(first) != 403 || check(second) != 200 {
		t.Errorf("after a second code was made, the first is answered %d and the second %d", check(first), check(second))
	}
}

func TestTheCodeForANewPasswordIsWorthNothingElsewhere(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	pcName = func() (string, error) { return "mediapc", nil }
	t.Cleanup(func() { pcName = os.Hostname })
	e.s.names = namesOf("mediapc")
	code := e.newCode()
	page := map[string]string{"X-Requested-With": "localmedia", "Content-Type": "application/json"}
	with := func(extra map[string]string) map[string]string {
		out := map[string]string{}
		for _, m := range []map[string]string{page, extra} {
			for k, v := range m {
				if v != "" {
					out[k] = v
				} else {
					delete(out, k)
				}
			}
		}
		return out
	}
	for what, ask := range map[string]struct {
		from, host string
		headers    map[string]string
	}{
		"another device":                                {remote, phoneHost, page},
		"another device that says it is the PC":         {remote, "localhost:8177", page},
		"another device through the PC's name":          {remote, "mediapc:8177", page},
		"the PC, through the name other devices use":    {local, "mediapc:8177", page},
		"the PC, through the address other devices use": {local, phoneHost, page},
		"a name on the internet that leads to the PC":   {local, "films.example.com:8177", page},
		"a program that passes requests on":             {local, "localhost:8177", with(map[string]string{"X-Forwarded-For": "203.0.113.9"})},
		"another page in the PC's browser":              {local, "localhost:8177", with(map[string]string{"Origin": "http://films.example.com"})},
		"a form on another page":                        {local, "localhost:8177", with(map[string]string{"X-Requested-With": ""})},
	} {
		for _, target := range []string{"/api/new-password/check", "/api/new-password"} {
			body, _ := json.Marshal(map[string]string{"code": code, "password": "a brand new password"})
			w := e.ask("POST", target, ask.from, ask.host, nil, ask.headers, string(body))
			if w.Code != 403 || sessionCookie(w) != nil || strings.Contains(w.Body.String(), "owner") {
				t.Errorf("%s from %s: %d %s", target, what, w.Code, w.Body)
			}
		}
	}
	e.want("the owner after all that", 200, e.do("GET", "/api/movies", remote, c, nil))
	for _, host := range []string{"localhost:8177", "127.0.0.1:8177", "[::1]:8177"} {
		body, _ := json.Marshal(map[string]string{"code": code})
		from := local
		if strings.HasPrefix(host, "[") {
			from = "[::1]:50000"
		}
		e.want("the code on the PC itself, at "+host, 200, e.ask("POST", "/api/new-password/check", from, host, nil, page, string(body)))
	}
}

// Whatever anybody does to the sign-in page, the way back in stays open,
// and works at once.
func TestWrongTriesNeverStandInTheWayOfANewPassword(t *testing.T) {
	e := newEnv(t)
	e.setup()
	waitsAtMost(t, 50*time.Millisecond)
	for i := 0; i < 20; i++ {
		e.login(local, "owner", fmt.Sprintf("a guess %d", i))
		e.login(remote, "owner", fmt.Sprintf("a guess %d", i))
	}
	e.want("the right password at the PC after twenty wrong ones", 429, e.login(local, "owner", "a good password"))
	// Wrong codes are not counted at all.
	for i := 0; i < 50; i++ {
		e.want("a made-up code", 403, e.setNewPassword(ids.New(), "a brand new password"))
	}
	for _, code := range []string{"", "x", strings.Repeat("0", 32), strings.Repeat("x", 5000)} {
		e.want("nonsense", 403, e.setNewPassword(code, "a brand new password"))
	}
	// Both turns are taken, and stay taken.
	if !e.s.limiter.here.take(context.Background()) || !e.s.limiter.elsewhere.take(context.Background()) {
		t.Fatal("no turn to take")
	}
	e.want("signing in while the turns are taken", 503, e.login("192.168.1.77:1", "owner", "a good password"))
	e.want("a new password while the turns are taken", 200, e.setNewPassword(e.newCode(), "a brand new password"))
	e.s.limiter.here.give()
	e.s.limiter.elsewhere.give()
	// And nobody waits ten minutes for the tries they made before.
	e.want("the new password at the PC", 200, e.login(local, "owner", "a brand new password"))
	e.want("the new password on the phone", 200, e.login(remote, "owner", "a brand new password"))
}

func TestAButtonPressedTwiceSetsOnePassword(t *testing.T) {
	e := newEnv(t)
	e.setup()
	code := e.newCode()
	codes := map[int]int{}
	var signedIn []*http.Cookie
	for _, w := range together(8, func(i int) *httptest.ResponseRecorder {
		return e.setNewPassword(code, "new password number "+strconv.Itoa(i))
	}) {
		codes[w.Code]++
		if c := sessionCookie(w); c != nil {
			signedIn = append(signedIn, c)
		}
	}
	if codes[200] != 1 || codes[403] != 7 || len(signedIn) != 1 {
		t.Fatalf("eight at once: %v, %d signed in", codes, len(signedIn))
	}
	e.want("the one that came first", 200, e.do("GET", "/api/people", local, signedIn[0], nil))
}

func TestThereIsNoPasswordToReplaceBeforeSetup(t *testing.T) {
	e := newEnv(t)
	if code, err := e.s.NewPasswordCode(); err == nil || code != "" {
		t.Errorf("before setup there is a code: %q %v", code, err)
	}
	for _, target := range []string{"/api/new-password", "/api/new-password/check", "/api/new-password/code"} {
		e.want(target+" before setup", 409, e.do("POST", target, local, nil, map[string]string{}))
	}
}

// serve lets the server be asked over the network, as another copy of the
// program does, and returns the port.
func (e *env) serve(h http.Handler) int {
	e.t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		e.t.Fatal(err)
	}
	srv := &http.Server{Handler: h}
	go srv.Serve(ln)
	e.t.Cleanup(func() { srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

func (e *env) filesInDataFolder() string {
	e.t.Helper()
	list, err := os.ReadDir(e.s.dataDir)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, f := range list {
		if !strings.HasPrefix(f.Name(), "localmedia.db") {
			out = append(out, f.Name())
		}
	}
	return strings.Join(out, " ")
}

// A second copy of the program, started with --new-password, gets the code
// from the one that is running, because it can write into its data folder.
func TestAnotherCopyCanAskForTheCode(t *testing.T) {
	e := newEnv(t)
	e.setup()
	port := e.serve(e.s)
	before := e.filesInDataFolder()
	code, err := AskForNewPassword(e.s.dataDir, port)
	if err != nil {
		t.Fatal(err)
	}
	e.want("the code", 200, e.do("POST", "/api/new-password/check", local, nil, map[string]string{"code": code}))
	if now := e.filesInDataFolder(); now != before {
		t.Errorf("left in the data folder: %s, was %s", now, before)
	}
	if page := NewPasswordPage(8177, code); page != "http://localhost:8177/new-password?code="+code {
		t.Errorf("the page: %s", page)
	}

	// With somebody else's data folder there is no code.
	elsewhere := t.TempDir()
	if code, err := AskForNewPassword(elsewhere, port); code != "" || err == nil || !strings.Contains(err.Error(), "another folder") {
		t.Errorf("asked from another data folder: %q %v", code, err)
	}
	if left, _ := os.ReadDir(elsewhere); len(left) != 0 {
		t.Errorf("left in the other data folder: %v", left)
	}
	if code, err := AskForNewPassword(filepath.Join(elsewhere, "nowhere"), port); code != "" || err == nil {
		t.Errorf("asked with a data folder that is not there: %q %v", code, err)
	}
	e.want("the first code after that", 200, e.do("POST", "/api/new-password/check", local, nil, map[string]string{"code": code}))

	// The proof is a file of this one kind, is used up, and is taken from
	// the PC itself only.
	ask := func(from, proof string) int {
		return e.do("POST", "/api/new-password/code", from, nil, map[string]string{"proof": proof}).Code
	}
	proof := ids.New()
	leave := func() {
		if err := os.WriteFile(proofFile(e.s.dataDir, proof), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	leave()
	if got := ask(remote, proof); got != 403 {
		t.Errorf("from another device: %d", got)
	}
	if got := ask(local, proof); got != 200 {
		t.Errorf("with a file left in the data folder: %d", got)
	}
	if got := ask(local, proof); got != 403 {
		t.Errorf("with the same file again: %d", got)
	}
	log := filepath.Join(e.s.dataDir, "logs")
	for _, bad := range []string{"", "x", ids.New(), "../logs", "../" + proof[3:], proof + ".ask", strings.ToUpper(proof)} {
		if got := ask(local, bad); got != 403 {
			t.Errorf("with %q: %d", bad, got)
		}
	}
	if _, err := os.Stat(log); err != nil {
		t.Errorf("the log folder: %v", err)
	}

	// Nor can the proof lead to a file that is really there. The program
	// would take it for the proof, and delete it.
	for file, proofs := range map[string][]string{
		filepath.Join(e.s.dataDir, "other.ask"):               {"/../other", `\..\other`, "x/../other"},
		filepath.Join(e.s.dataDir, "logs", "other.ask"):       {"/../logs/other", `\..\logs\other`},
		filepath.Join(filepath.Dir(e.s.dataDir), "other.ask"): {"/../../other", `\..\..\other`, "x/../../other"},
		filepath.Join(e.s.dataDir, "new-password-x.ask"):      {"x"},
	} {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, bad := range proofs {
			if got := ask(local, bad); got != 403 {
				t.Errorf("with %q, where %s is: %d", bad, filepath.Base(file), got)
			}
			if _, err := os.Stat(file); err != nil {
				t.Fatalf("%q had a file deleted that is no proof: %v", bad, err)
			}
		}
	}
}

func TestAskingForTheCodeWhereThereIsNone(t *testing.T) {
	e := newEnv(t)
	data := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if code, err := AskForNewPassword(data, free); code != "" || err != ErrNotRunning {
		t.Errorf("with nothing running: %q %v", code, err)
	}
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); fmt.Fprint(w, body) }
	}
	old := http.NewServeMux()
	old.HandleFunc("GET /health", reply(200, `{"status":"ok","version":"v0.3.1"}`))
	old.HandleFunc("/", reply(404, `{"error":"Not found."}`))
	wild := http.NewServeMux()
	wild.HandleFunc("GET /health", reply(200, `{"status":"ok","version":"v9"}`))
	wild.HandleFunc("/", reply(200, `{"code":"@films.example.com/"}`))
	for what, c := range map[string]struct {
		port int
		says string
	}{
		"a copy that has not been set up": {e.serve(e.s), "has not been set up"},
		"an earlier version":              {e.serve(old), "earlier version"},
		"another program":                 {e.serve(reply(200, "<html>hello</html>")), "Another program is using port"},
		"a program that sends one elsewhere": {e.serve(http.RedirectHandler("http://films.example.com/", http.StatusFound)),
			"Another program is using port"},
		"a program with an address for an answer": {e.serve(wild), "earlier version"},
	} {
		folder := data
		if strings.Contains(what, "set up") {
			folder = e.s.dataDir
		}
		code, err := AskForNewPassword(folder, c.port)
		if code != "" || err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %q %v, want words with %q", what, code, err, c.says)
		}
	}
	// Something that takes the call and hangs up.
	ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if code, err := AskForNewPassword(data, ln.Addr().(*net.TCPAddr).Port); code != "" || err == nil || err == ErrNotRunning {
		t.Errorf("with a program that hangs up: %q %v", code, err)
	}
	if left, _ := os.ReadDir(data); len(left) != 0 {
		t.Errorf("left in the data folder: %v", left)
	}
}

// Whoever has forgotten a password may have the name wrong as well. A phone
// that was turned away for that gets in as soon as there is a new password.
func TestANewPasswordOnThePCForgivesWrongNamesToo(t *testing.T) {
	e := newEnv(t)
	e.setup()
	for i := 0; i < loginMaxFails; i++ {
		e.want("a name that nobody has", 401, e.login(remote, fmt.Sprintf("ovner %d", i), "a good password"))
	}
	e.want("the right name after that", 429, e.login(remote, "owner", "a good password"))
	e.want("a new password on the PC", 200, e.setNewPassword(e.newCode(), "a brand new password"))
	e.want("the phone, with the new password", 200, e.login(remote, "owner", "a brand new password"))
}
