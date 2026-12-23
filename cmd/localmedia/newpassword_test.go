package main

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// anAddress is what a start with --new-password writes down.
var anAddress = regexp.MustCompile(`within 15 minutes:\s+(http://localhost:\d+)(?:/new-password\?code=([0-9a-f]{32}))?\s`)

// browser is a browser of its own, with its own cookies.
func browser(t *testing.T, base string) *site {
	jar, _ := cookiejar.New(nil)
	return &site{t: t, base: base, c: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

// The whole way back in without the icon, with the real program: a start
// with --new-password while a copy is running gets the page from that copy,
// and one while none is running starts the program with that page.
func TestAStartThatSetsANewPassword(t *testing.T) {
	exe := builtProgram(t)
	work := t.TempDir()
	data, media := filepath.Join(work, "data"), filepath.Join(work, "media")
	os.MkdirAll(media, 0o755)
	os.WriteFile(filepath.Join(media, "A Film (2001).mp4"), []byte("not really a film"), 0o644)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	base := fmt.Sprintf("http://localhost:%d", port)
	options := []string{"--data", data, "--port", strconv.Itoa(port), "--no-browser", "--no-tray", "--no-update"}

	// start starts the program and returns it, with what it says.
	type copyOf struct {
		cmd    *exec.Cmd
		said   *lines
		exited chan struct{}
	}
	start := func(extra ...string) *copyOf {
		c := &copyOf{cmd: exec.Command(exe, append(append([]string{}, options...), extra...)...), said: &lines{}, exited: make(chan struct{})}
		c.cmd.Stdout, c.cmd.Stderr = c.said, c.said
		if err := c.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { c.cmd.Wait(); close(c.exited) }()
		t.Cleanup(func() { c.cmd.Process.Kill(); <-c.exited })
		return c
	}
	// address waits until a copy has written the address down.
	address := func(c *copyOf) (site, code string) {
		t.Helper()
		for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if m := anAddress.FindStringSubmatch(c.said.String()); m != nil {
				return m[1], m[2]
			}
		}
		t.Fatalf("no address after 60 seconds:\n%s", c.said)
		return "", ""
	}
	set := func(b *site, code, password string) int {
		return b.call("POST", "/api/new-password", map[string]string{"code": code, "password": password}, nil)
	}

	// Before setup there is nothing to replace, and it is an ordinary start.
	first := start("--new-password")
	if at, code := address(first); at != base || code != "" {
		t.Errorf("before setup the address is %s with the code %q, want %s", at, code, base)
	}
	phone := browser(t, base)
	phone.waitVersion("dev", 60*time.Second)
	if code := phone.call("POST", "/api/setup", map[string]string{"name": "owner", "password": "a good password", "folder": media}, nil); code != 200 {
		t.Fatalf("setup: %d\n%s", code, first.said)
	}

	// While it runs: the second copy says the address and ends, and leaves
	// the first one's data alone.
	before := snapshot(t, data)
	second := start("--new-password")
	at, code := address(second)
	select {
	case <-second.exited:
	case <-time.After(30 * time.Second):
		t.Fatalf("the second copy is still running after 30 seconds:\n%s", second.said)
	}
	if n := second.cmd.ProcessState.ExitCode(); n != 0 || at != base || code == "" || strings.Contains(second.said.String(), "is running.") {
		t.Fatalf("the second copy ended with %d and said:\n%s", n, second.said)
	}
	if after := snapshot(t, data); after != before {
		t.Errorf("the second copy changed the data folder.\nbefore:\n%s\nafter:\n%s", before, after)
	}
	pc := browser(t, base)
	if got := set(pc, code, "a brand new password"); got != 200 {
		t.Fatalf("setting a new password: %d", got)
	}
	if got := pc.call("GET", "/api/libraries", nil, nil); got != 200 {
		t.Errorf("the browser the password was set in: %d", got)
	}
	if got := phone.call("GET", "/api/movies", nil, nil); got != 401 {
		t.Errorf("another sign-in: %d", got)
	}
	if got := set(browser(t, base), code, "another password"); got != 403 {
		t.Errorf("the same code again: %d", got)
	}

	// With the wrong data folder there is no code. (Asked for here and not
	// by a third copy, which on Windows would show a box and wait.)
	wrong := optionsOf(t.TempDir(), port)
	if page, err := newPasswordFromRunningCopy(wrong); page != "" || err == nil || !strings.Contains(err.Error(), "another folder") {
		t.Errorf("asked from another data folder: %q %v", page, err)
	}

	// While none runs.
	first.cmd.Process.Kill()
	<-first.exited
	if page, err := newPasswordFromRunningCopy(optionsOf(data, port)); page != "" || err != nil {
		t.Errorf("asked while nothing is running: %q %v", page, err)
	}
	third := start("--new-password")
	at, code = address(third)
	if at != base || code == "" || !strings.Contains(third.said.String(), "is running.") {
		t.Fatalf("a start with --new-password said:\n%s", third.said)
	}
	pc.waitVersion("dev", 60*time.Second)
	if got := set(pc, code, "one more password"); got != 200 {
		t.Errorf("setting a new password after a start: %d", got)
	}
	if got := browser(t, base).call("POST", "/api/login", map[string]string{"name": "owner", "password": "one more password"}, nil); got != 200 {
		t.Errorf("signing in with it: %d", got)
	}
}

func optionsOf(data string, port int) options {
	return options{dataDir: data, port: port, noBrowser: true, noTray: true, noUpdate: true, password: true}
}

// An earlier version that is gone back to does not know --new-password, and
// would not start with it.
func TestAnUpdateDoesNotPassOnTheWishForANewPassword(t *testing.T) {
	was := os.Args
	t.Cleanup(func() { os.Args = was })
	for given, want := range map[string]string{
		"--new-password":                                    "--after-update",
		"-new-password --port 8200":                         "--port 8200 --after-update",
		"--no-browser --new-password=true --data x":         "--no-browser --data x --after-update",
		"--after-update --no-browser":                       "--no-browser --after-update",
		"--data new-password --port 1":                      "--data new-password --port 1 --after-update",
		"--data=after-update -after-update --no-tray=false": "--data=after-update --no-tray=false --after-update",
	} {
		os.Args = append([]string{"localmedia"}, strings.Fields(given)...)
		if got := strings.Join((&updater{}).childArgs(), " "); got != want {
			t.Errorf("%s is passed on as %s, want %s", given, got, want)
		}
	}
}

// lines collects what a program says while it is still talking.
type lines struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
