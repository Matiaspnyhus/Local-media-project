package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// buildReleased builds a version as it was published, from the repository's
// history. Where that is not at hand (a copy without its history, as GitHub
// makes for its checks) the test is left out, unless LM_REQUIRE_RELEASED is
// set.
func buildReleased(t *testing.T, tag, out string) {
	t.Helper()
	missing := func(why string, args ...any) {
		t.Helper()
		if os.Getenv("LM_REQUIRE_RELEASED") != "" {
			t.Fatalf(why, args...)
		}
		t.Skipf(why, args...)
	}
	pack := exec.Command("git", "archive", "--format=tar", tag)
	pack.Dir = filepath.Join("..", "..") // from the top of the repository
	var packed, said bytes.Buffer
	pack.Stdout, pack.Stderr = &packed, &said
	if err := pack.Run(); err != nil {
		missing("the source of %s is not here: %v %s", tag, err, said.String())
	}
	src := t.TempDir()
	for r := tar.NewReader(&packed); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(src, filepath.FromSlash(h.Name))
		os.MkdirAll(filepath.Dir(to), 0o755)
		if err := os.WriteFile(to, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "build", "-ldflags", "-X main.version="+tag, "-o", out, "./cmd/localmedia")
	cmd.Dir, cmd.Env = src, append(os.Environ(), "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building %s: %v\n%s", tag, err, b)
	}
}

// What two browsers say they are. (Two devices that both say they are the
// same program would be one line in the list of devices.)
const (
	edge   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 Edg/130.0.0.0"
	iPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
)

// A household updates from the published v0.3.1 to this version, which has
// another layout of the database. It then signs out a lost phone, sets a new
// password and adds somebody, and goes back. The published version cannot be
// changed any more, so this version has to leave behind what that one needs.
func TestGoingBackToThePublishedVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the program twice")
	}
	const before, now = "v0.3.1", "v9.0.0"
	work := t.TempDir()
	install, data, media := filepath.Join(work, "install"), filepath.Join(work, "data"), filepath.Join(work, "media")
	for _, d := range []string{install, media} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(media, "Second Tide (2020).mp4"), []byte("not really a film"), 0o644)
	exe, newer := filepath.Join(install, exeName()), filepath.Join(work, "newer"+exeName())
	buildReleased(t, before, exe)
	build(t, newer, now, false)
	pkg := zipOf(t, newer)

	var feed *httptest.Server
	feed = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			json.NewEncoder(w).Encode(map[string]any{"tag_name": now, "assets": []map[string]string{
				{"name": packageName(), "browser_download_url": feed.URL + "/zip"},
				{"name": "SHA256SUMS.txt", "browser_download_url": feed.URL + "/sums"}}})
		case "/sums":
			sum := sha256.Sum256(pkg)
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), packageName())
		case "/zip":
			w.Write(pkg)
		}
	}))
	defer feed.Close()

	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	cmd := exec.Command(exe, "--data", data, "--port", strconv.Itoa(port), "--no-browser", "--no-tray")
	cmd.Env = append(os.Environ(), "LOCALMEDIA_UPDATE_FEED="+feed.URL+"/latest")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	t.Cleanup(func() {
		if b, err := os.ReadFile(filepath.Join(data, "localmedia.pid")); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				if p, err := os.FindProcess(pid); err == nil {
					p.Kill()
				}
			}
		}
		cmd.Process.Kill()
		time.Sleep(300 * time.Millisecond)
	})

	device := func(browser string) *site {
		jar, _ := cookiejar.New(nil)
		return &site{t: t, base: fmt.Sprintf("http://127.0.0.1:%d", port), c: &http.Client{Jar: jar, Timeout: 20 * time.Second, Transport: as{browser, http.DefaultTransport}}}
	}
	signsIn := func(name, password string) int {
		t.Helper()
		return device(edge).call("POST", "/api/login", map[string]string{"name": name, "password": password}, nil)
	}
	pc, phone := device(edge), device(iPhone)
	status := func() (st updateStatus) { pc.call("GET", "/api/update", nil, &st); return st }
	settled := func(what string, ok func(updateStatus) bool) updateStatus {
		t.Helper()
		for end := time.Now().Add(90 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			st := status()
			if ok(st) {
				return st
			}
			if time.Now().After(end) {
				t.Fatalf("waited in vain until %s: %+v", what, st)
			}
		}
	}
	var films struct {
		Items []struct {
			ID         string
			PositionMs int64
		}
	}
	at := func(ms int64) {
		t.Helper()
		if code := pc.call("PUT", "/api/items/"+films.Items[0].ID+"/progress", map[string]int64{"positionMs": ms, "durationMs": 600000}, nil); code != 200 {
			t.Fatalf("progress: %d", code)
		}
	}
	// What the household decided after the update.
	doors := func(when string) {
		t.Helper()
		if code := phone.call("GET", "/api/movies", nil, nil); code != 401 {
			t.Errorf("%s: the phone that was signed out gets %d", when, code)
		}
		films.Items = nil
		if code := pc.call("GET", "/api/movies", nil, &films); code != 200 || len(films.Items) != 1 || films.Items[0].PositionMs != 125000 {
			t.Fatalf("%s: the owner's own device gets %d, and of what was watched %+v", when, code, films.Items)
		}
		if a, b, c := signsIn("Ingrid", "the one I remember"), signsIn("Ingrid", "the forgotten one"), signsIn("Signe", "signes password"); a != 200 || b != 401 || c != 200 {
			t.Errorf("%s: the password in use %d, the one before it %d, somebody added since %d", when, a, b, c)
		}
	}

	pc.waitVersion(before, 60*time.Second)
	if code := pc.call("POST", "/api/setup", map[string]string{"name": "Ingrid", "password": "the forgotten one", "folder": media}, nil); code != 200 {
		t.Fatalf("setup: %d\n%s", code, out.String())
	}
	if code := phone.call("POST", "/api/login", map[string]string{"name": "Ingrid", "password": "the forgotten one"}, nil); code != 200 {
		t.Fatalf("the phone signs in: %d", code)
	}
	if pc.call("GET", "/api/movies", nil, &films); len(films.Items) != 1 {
		t.Fatalf("%+v", films)
	}
	at(61000)

	update := func() {
		t.Helper()
		if st := settled("the newer version is found", func(st updateStatus) bool {
			pc.call("POST", "/api/update/check", nil, nil)
			return st.Available == now || st.Current == now
		}); st.Current != now {
			pc.call("POST", "/api/update/install", nil, nil)
		}
		pc.waitVersion(now, 120*time.Second)
		settled("the update is noted as done", func(st updateStatus) bool { return st.LastResult == "ok" && st.CanUndo })
	}
	update()

	// The phone is lost, the password forgotten, and Signe moves in.
	var list struct {
		SignIns []struct {
			ID         string
			ThisDevice bool
		}
	}
	phone.call("GET", "/api/sign-ins", nil, &list)
	for _, s := range list.SignIns {
		if s.ThisDevice {
			if code := pc.call("DELETE", "/api/sign-ins/"+s.ID, nil, nil); code != 200 {
				t.Fatalf("signing the phone out: %d", code)
			}
		}
	}
	if code := pc.call("PUT", "/api/account/password", map[string]string{"current": "the forgotten one", "new": "the one I remember"}, nil); code != 200 {
		t.Fatalf("a new password: %d", code)
	}
	if code := pc.call("POST", "/api/people", map[string]string{"name": "Signe", "password": "signes password"}, nil); code != 200 {
		t.Fatalf("somebody new: %d", code)
	}
	at(125000)
	doors("in this version")

	// Going back that cannot take these along does not happen.
	copies, _ := filepath.Glob(filepath.Join(data, "backups", "*.db"))
	for _, c := range copies {
		os.Rename(c, c+".elsewhere")
	}
	if code := pc.call("POST", "/api/update/undo", nil, nil); code != 202 {
		t.Fatalf("going back: %d", code)
	}
	st := settled("the reason is said", func(st updateStatus) bool { return st.Problem != "" && st.Current != "" })
	if st.Current != now || !st.CanUndo || st.LastResult != "ok" || !strings.Contains(st.Problem, "could not go back to version "+before) || !strings.Contains(st.Problem, "not there any more") {
		t.Fatalf("going back without the copy: %+v", st)
	}
	doors("when it could not go back")
	for _, c := range copies {
		os.Rename(c+".elsewhere", c)
	}

	if code := pc.call("POST", "/api/update/undo", nil, nil); code != 202 {
		t.Fatalf("going back: %d", code)
	}
	pc.waitVersion(before, 90*time.Second)
	doors("after going back")

	// The published version looks for a newer one by itself 20 seconds after
	// it starts, and finds the one it has just come back from.
	looked := func(st updateStatus) bool { return st.LastChecked != 0 && st.Available == now }
	st = settled("the published version has looked for a newer one", looked)
	time.Sleep(3 * time.Second)
	if st = status(); st.Current != before || st.Installing || st.LastResult != "failed" || !strings.HasPrefix(st.LastProblem, "You went back from version "+now) {
		t.Fatalf("after going back: %+v", st)
	}

	// Whenever the owner likes, forward again.
	update()
	doors("after updating again")
}
