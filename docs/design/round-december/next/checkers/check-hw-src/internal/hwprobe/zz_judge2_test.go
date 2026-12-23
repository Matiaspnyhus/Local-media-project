package hwprobe

import (
	"fmt"
	"strings"
	"testing"
)

// More reports put together by hand, to see what word they get.
func TestZZWords(t *testing.T) {
	type (
		runs  = func(id string) *Entry
		likes = func(id string) *Comparison
	)
	has := func(id string, parts ...string) bool {
		for _, p := range parts {
			if strings.HasPrefix(id, p) {
				return true
			}
		}
		return false
	}
	all := func(r *Report, how, class string, prefix ...string) {
		for _, e := range r.Runs {
			if has(e.ID, prefix...) && !strings.Contains(e.ID, "/open") {
				fails(e, how, class)
			}
		}
		var left []*Comparison
		for _, c := range r.Comparisons {
			if !has(c.ID, prefix...) {
				left = append(left, c)
			}
		}
		r.Comparisons = left
	}
	for _, c := range []struct {
		name string
		do   func(r *Report, run runs, like likes)
	}{
		{"every nvidia run failed: unknown", func(r *Report, _ runs, _ likes) { all(r, endedFailed, "unknown", "nvidia-") }},
		{"every nvidia run failed: settings-refused", func(r *Report, _ runs, _ likes) { all(r, endedFailed, refused, "nvidia-") }},
		{"every nvidia run failed: kind of film", func(r *Report, _ runs, _ likes) { all(r, endedFailed, thisFilm, "nvidia-") }},
		{"every nvidia run: too much output", func(r *Report, _ runs, _ likes) { all(r, tooMuch, "", "nvidia-") }},
		{"every nvidia run could not be started", func(r *Report, _ runs, _ likes) { all(r, notStarted, "", "nvidia-") }},
		{"half busy, half no answer", func(r *Report, _ runs, _ likes) {
			all(r, endedFailed, busyCard, "nvidia-encode")
			all(r, noOutput, "", "nvidia-full")
		}},
		{"ffprobe could not read any", func(r *Report, run runs, _ likes) {
			for _, e := range r.Runs {
				if has(e.ID, "nvidia-") && (strings.HasSuffix(e.ID, "whole") || strings.HasSuffix(e.ID, "jump")) {
					*e = Entry{ID: e.ID, Ended: endedOK, Unread: timeLimit}
				}
			}
		}},
		{"the join of both hit its limit", func(_ *Report, _ runs, like likes) {
			for _, p := range []string{"nvidia-full/sdr/jump:join", "nvidia-encode/sdr/jump:join"} {
				j := like(p)
				j.Ended, j.Frames, j.Average, j.Lowest = timeLimit, 0, 0, 0
			}
		}},
		{"the processor's own join hit its limit", func(_ *Report, _ runs, like likes) {
			j := like("software/sdr/jump:join")
			j.Ended, j.Frames, j.Average, j.Lowest = timeLimit, 0, 0, 0
		}},
		{"the processor's own whole hit its limit", func(_ *Report, run runs, _ likes) { fails(run("software/sdr/whole"), timeLimit, "") }},
		{"the processor's own speed hit its limit", func(_ *Report, run runs, _ likes) { fails(run("software/sdr/speed"), noOutput, "") }},
		{"the processor's hdr whole hit its limit", func(_ *Report, run runs, _ likes) { fails(run("software/hdr/whole"), timeLimit, "") }},
		{"hdr film not made", func(r *Report, _ runs, _ likes) {
			takenOut(r, func(id string) bool { return strings.Contains(id, "/hdr/") }, noFilm)
			for i := range r.Films {
				if r.Films[i].ID == "hdr" {
					r.Films[i].Made, r.Films[i].AsExpected, r.Films[i].Ended = false, false, timeLimit
				}
			}
		}},
		{"sdr film took too long to make", func(r *Report, _ runs, _ likes) {
			takenOut(r, func(id string) bool { return strings.Contains(id, "/sdr/") || strings.Contains(id, "/hdr/") }, noFilm)
			for i := range r.Films {
				r.Films[i].Made, r.Films[i].AsExpected, r.Films[i].Ended = false, false, timeLimit
			}
		}},
	} {
		r := changed(t, func(r *Report, run func(string) *Entry, like func(string) *Comparison) { c.do(r, run, like) })
		v := Judge(r)
		n := v.Vendors[nvidia]
		t.Logf("RESULT %-44s nvidia %-15s intel %-15s %s", c.name, n.Word, v.Vendors[intel].Word, fmt.Sprint(n.Against))
	}
}
