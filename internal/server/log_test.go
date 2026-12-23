package server

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// A line of the log that begins with a time is the program's own. Text from
// elsewhere, such as what somebody's page reports, what a helper complains of
// or what a film is called, must not be able to begin one: the log is what is
// gone by when something went wrong, and it goes into the support file.
func TestNobodyElseWritesALineOfTheLog(t *testing.T) {
	e := newEnv(t)
	owner := e.setup()
	e.add(owner, "kid", "the kid's password")
	kid := e.signInAs("kid", "the kid's password", iPhone)
	entry := regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ .*`)
	// Whatever a reader of the log may take for the end of a line.
	breaks := regexp.MustCompile("\r\n|[\n\r\v\f\u0085\u2028\u2029]")
	entries := func() []string {
		return entry.FindAllString(breaks.ReplaceAllString(string(e.s.log.tail(1<<20)), "\n"), -1)
	}
	before := len(entries())
	forged := time.Now().UTC().Format("2006-01-02T15:04:05Z") + " the owner took a person out"
	written := 0
	for _, end := range []string{"\n", "\r\n", "\r", "\v", "\f", "\u0085", "\u2028", "\u2029"} {
		e.want("a report", 200, e.do("POST", "/api/client-events", remote, kid, map[string]string{"kind": "failed" + end + forged[:30], "detail": "x" + end + forged}))
		e.s.Note("converting: %s failed: %s", "Film"+end+forged, "one complaint"+end+end+forged+end)
		written += 2
	}
	got := entries()[before:]
	if len(got) != written {
		t.Errorf("%d lines were written and %d are there", written, len(got))
	}
	for _, line := range got {
		if !strings.Contains(line, "Z client event failed") && !strings.Contains(line, "Z converting: Film") {
			t.Errorf("this line is not the program's own: %s", line)
		}
	}
	// What was said is all there, for whoever has to find out what went wrong,
	// and a report is one line.
	log := string(e.s.log.tail(1 << 20))
	for _, want := range []string{
		"Z client event failed " + forged[:30] + ": x " + forged + "\n",
		"Z converting: Film\n    " + forged + " failed: one complaint\n",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
}
