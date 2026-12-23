//go:build !windows

package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hang puts something in a file's place that cannot be opened: whoever
// tries waits, as with a drive that does not answer. The function it
// returns lets them all go and puts a file there again.
func hang(t *testing.T, path string) (wake func()) {
	t.Helper()
	os.Remove(path)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip("this machine has no such files: ", err)
	}
	done := false
	wake = func() {
		if done {
			return
		}
		done = true
		// (Opened for writing without waiting, it answers whoever waits to
		// read it.)
		for f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil; f, err = os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0) {
			f.Close()
			time.Sleep(20 * time.Millisecond)
		}
		os.Remove(path)
		os.WriteFile(path, []byte("awake again"), 0o644)
	}
	t.Cleanup(wake)
	return wake
}

// A drive that hangs costs whoever wants a film from it some patience, and
// nobody else anything. (What is checked is the order in which things
// happen, not how long they take: the machine may be busy.)
func TestADriveThatDoesNotAnswer(t *testing.T) {
	was := reachWait
	t.Cleanup(func() { reachWait = was })
	e, c := showEnv(t)
	film, other := e.firstItem(c, "Amélie"), e.firstItem(c, "clip")
	path := filepath.Join(e.media, "Films", "Amélie (2001)", "Amélie (2001).mkv")
	play := func() *httptest.ResponseRecorder {
		return e.do("POST", "/api/items/"+film+"/play", remote, c, nil)
	}

	reachWait = 10 * time.Minute
	wake := hang(t, path)
	answer := make(chan bool)
	go func() { play(); close(answer) }()
	time.Sleep(200 * time.Millisecond)
	if w := e.do("POST", "/api/login", "192.168.1.71:1", nil, map[string]string{"name": "owner", "password": "a good password"}); w.Code != 200 {
		t.Errorf("signing in: %d %s", w.Code, w.Body)
	}
	e.report(c, other, 600_000, 6_000_000, 10_000)
	e.shelf(c)
	select {
	case <-answer:
		t.Fatal("Play did not wait for the drive, so this test proves nothing")
	default:
	}
	wake()
	<-answer

	reachWait = 300 * time.Millisecond
	wake = hang(t, path)
	w := play()
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "does not answer") {
		t.Errorf("Play: %d %s", w.Code, w.Body)
	}
	// Tried again while the drive still hangs, it answers at once: there is
	// never more than one thing waiting for a drive that has been given up.
	reachWait = 10 * time.Minute
	e.says(503, "POST", "/api/items/"+film+"/play", c, nil)
	wake()
	for range 500 {
		if w = play(); w.Code == 200 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("the drive is awake, and Play says %d %s", w.Code, w.Body)
}

// Of a film's two copies, the one that would be played is on a drive that
// does not answer. The viewer gets the other after a moment.
func TestACopyOnADriveThatDoesNotAnswer(t *testing.T) {
	v := twoVersions(t)
	v.do("POST", "/api/capabilities", remote, v.c, phoneLike)
	for _, name := range []string{"1080p", "2160p"} {
		v.inspected(t, name, "matroska", picture("h264", 8, 1920, 1080), sound("aac", "eng", "", true, false))
	}
	hang(t, filepath.Join(v.media, "Films", "Two Sizes (2019)", "Two Sizes (2019) - 2160p.mkv"))
	start := time.Now()
	_, play := v.answers(t, v.c)
	if took := time.Since(start); which(play.DurationMs) != "1080p" || took > 10*time.Second {
		t.Errorf("Play gives the %s copy after %v", which(play.DurationMs), took)
	}
}
