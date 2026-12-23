package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// member signs somebody else of the household in, on a device of their own.
func (e *env) member(name string) *http.Cookie {
	e.t.Helper()
	if _, err := e.s.db.Exec(`INSERT INTO users(id,name,password_hash,role,created_at) SELECT ?, ?, password_hash, 'member', 0 FROM users WHERE role='owner'`, name, name); err != nil {
		e.t.Fatal(err)
	}
	return sessionCookie(e.do("POST", "/api/login", "192.168.1.70:1", nil, map[string]string{"name": name, "password": "a good password"}))
}

// report is what a page says while it plays; played < 0 is a page from
// before, which does not say how much it has played.
func (e *env) report(c *http.Cookie, id string, position, duration, played int64) {
	e.t.Helper()
	in := map[string]int64{"positionMs": position, "durationMs": duration}
	if played >= 0 {
		in["playedMs"] = played
	}
	if w := e.do("PUT", "/api/items/"+id+"/progress", remote, c, in); w.Code != 200 {
		e.t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// screens says in one line what a viewer sees: what is under "Continue
// watching" and from where it carries on, what is next, and how many
// episodes of each show they have watched.
func (e *env) screens(c *http.Cookie) string {
	e.t.Helper()
	name := func(v itemView) string {
		if v.Kind == "episode" {
			return fmt.Sprintf("S%dE%d", v.Season, v.Episode)
		}
		return v.Title
	}
	var home homeOut
	decode(e.t, e.do("GET", "/api/home", remote, c, nil), &home)
	var out []string
	for _, v := range home.Continue {
		watched := ""
		if v.Played {
			watched = " again"
		}
		out = append(out, fmt.Sprintf("%s at %ds%s", name(v), v.PositionMs/1000, watched))
	}
	out = append(out, "next")
	for _, v := range home.NextUp {
		out = append(out, name(v))
	}
	var shows struct{ Shows []showView }
	decode(e.t, e.do("GET", "/api/shows", remote, c, nil), &shows)
	out = append(out, "watched")
	for _, sh := range shows.Shows {
		out = append(out, fmt.Sprintf("%d/%d", sh.Watched, sh.Episodes))
	}
	return strings.Join(out, " ")
}

func (e *env) resumesAt(c *http.Cookie, id string) int64 {
	e.t.Helper()
	var p struct{ PositionMs int64 }
	decode(e.t, e.do("POST", "/api/items/"+id+"/play", remote, c, nil), &p)
	return p.PositionMs
}

// The three ways a reviewer lost what they had watched, and what the lists
// say at each step.
func TestWatchingNeverUndoesWatched(t *testing.T) {
	e, c := showEnv(t)
	film := e.firstItem(c, "Amélie")
	const length = 7_200_000
	is := func(when, want string) {
		t.Helper()
		if got := e.screens(c); got != want {
			t.Errorf("%s:\n got %s\nwant %s", when, got, want)
		}
	}
	// Paused on the phone at 40 minutes, finished on the TV, and then the
	// phone's page comes back into view.
	e.report(c, film, 2_400_000, length, 10_000)
	is("paused", "Amélie at 2400s next watched 0/5 0/1")
	e.report(c, film, 7_000_000, length, 10_000)
	is("finished", "next watched 0/5 0/1")
	e.report(c, film, 2_400_000, length, 0)
	is("the old page came back", "next watched 0/5 0/1")
	// Opened by mistake, and left after a moment.
	e.report(c, film, 1_400, length, 1_400)
	is("opened by mistake", "next watched 0/5 0/1")
	if at := e.resumesAt(c, film); at != 0 {
		t.Errorf("a watched film starts at %d", at)
	}
	// Watching it again: it is under "Continue watching" and still watched.
	e.report(c, film, 3_600_000, length, 10_000)
	is("half of it again", "Amélie at 3600s again next watched 0/5 0/1")
	if at := e.resumesAt(c, film); at != 3_600_000 {
		t.Errorf("the second viewing carries on at %d", at)
	}
	// Left before the first picture of a film that takes seconds to start.
	e.report(c, film, 0, length, 0)
	e.report(c, film, 0, 0, 0)
	is("left before the first picture", "Amélie at 3600s again next watched 0/5 0/1")
	// An earlier page does the same without saying what it has played.
	e.report(c, film, 0, length, -1)
	is("the same, an earlier page", "Amélie at 3600s again next watched 0/5 0/1")
	e.report(c, film, 3_700_000, length, -1)
	is("an earlier page plays on", "Amélie at 3700s again next watched 0/5 0/1")

	// The same with a show, where it also decides what is next.
	const ep = 1_200_000
	one, two := e.episode(c, "Good Show", 1, 1).ID, e.episode(c, "Good Show", 1, 2).ID
	if w := e.do("DELETE", "/api/items/"+film+"/place", remote, c, nil); w.Code != 200 {
		t.Fatal(w.Body)
	}
	e.report(c, one, ep, ep, 10_000)
	e.report(c, two, ep, ep, 10_000)
	is("two episodes watched", "next S1E3 watched 2/5 0/1")
	e.report(c, one, 1_400, ep, 1_400)
	is("the first one opened by mistake", "next S1E3 watched 2/5 0/1")

	if w := e.do("PUT", "/api/items/"+film+"/progress", remote, c, map[string]int64{"positionMs": 1, "durationMs": 2, "playedMs": -5}); w.Code != 400 {
		t.Errorf("less than nothing played: %d", w.Code)
	}
}

// What an earlier version stored about films and episodes that were only
// opened is still in the database. It must not show.
func TestMarksOfAnEarlierVersionAreReadByTheRule(t *testing.T) {
	e, c := showEnv(t)
	var user string
	e.s.db.QueryRow(`SELECT id FROM users`).Scan(&user)
	store := func(id string, position, played, at int64) {
		if _, err := e.s.db.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,1200000,?,?)`, user, id, position, played, at); err != nil {
			t.Fatal(err)
		}
	}
	store(e.firstItem(c, "Amélie"), 1_400, 0, 500)
	store(e.episode(c, "Good Show", 1, 1).ID, 1_190_000, 1, 100)
	store(e.episode(c, "Good Show", 1, 3).ID, 0, 0, 600) // opened and left
	if got, want := e.screens(c), "next S1E2 watched 1/5 0/1"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if v := e.episode(c, "Good Show", 1, 1); !v.Played || v.PositionMs != 0 {
		t.Errorf("a watched episode is listed at %d ms, watched %v", v.PositionMs, v.Played)
	}
}

func TestViewersMarkWhatTheyHaveWatched(t *testing.T) {
	e, c := showEnv(t)
	bo := e.member("bo")
	is := func(when string, c *http.Cookie, want string) {
		t.Helper()
		if got := e.screens(c); got != want {
			t.Errorf("%s:\n got %s\nwant %s", when, got, want)
		}
	}
	mark := func(c *http.Cookie, id string, watched bool) {
		t.Helper()
		if w := e.do("PUT", "/api/items/"+id+"/watched", remote, c, map[string]bool{"watched": watched}); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	var shows struct{ Shows []showView }
	decode(t, e.do("GET", "/api/shows", remote, c, nil), &shows)
	show := shows.Shows[0].ID
	var page struct {
		Seasons []struct {
			ID     string
			Number int
		}
	}
	decode(t, e.do("GET", "/api/shows/"+show, remote, c, nil), &page)
	if len(page.Seasons) != 3 || page.Seasons[0].Number != 1 || page.Seasons[0].ID == "" {
		t.Fatalf("the seasons cannot be marked without their ids: %+v", page.Seasons)
	}
	film, two := e.firstItem(c, "Amélie"), e.episode(c, "Good Show", 1, 2).ID

	mark(c, page.Seasons[0].ID, true)
	is("a season", c, "next S2E1 watched 3/5 0/1")
	is("somebody else", bo, "next watched 0/5 0/1")
	mark(c, two, false)
	is("one of its episodes not", c, "next S2E1 watched 2/5 0/1")
	mark(c, show, true)
	is("the whole show", c, "next watched 5/5 0/1")
	mark(c, show, false)
	is("none of it", c, "next watched 0/5 0/1")

	e.report(c, two, 600_000, 1_200_000, 10_000)
	e.report(bo, two, 300_000, 1_200_000, 10_000)
	mark(c, film, true)
	is("in the middle of an episode", c, "S1E2 at 600s next watched 0/5 0/1")
	if w := e.do("DELETE", "/api/items/"+two+"/place", remote, c, nil); w.Code != 200 {
		t.Fatal(w.Body)
	}
	is("taken out of Continue watching", c, "next watched 0/5 0/1")
	is("somebody else is still in the middle of it", bo, "S1E2 at 300s next watched 0/5 0/1")

	unknown := strings.Repeat("0", 32)
	for _, w := range []int{
		e.do("PUT", "/api/items/"+unknown+"/watched", remote, c, map[string]bool{"watched": true}).Code,
		e.do("DELETE", "/api/items/"+unknown+"/place", remote, c, nil).Code,
	} {
		if w != 404 {
			t.Errorf("a film that does not exist: %d", w)
		}
	}
	if w := e.do("PUT", "/api/items/"+film+"/watched", remote, c, map[string]int{}); w.Code != 400 {
		t.Errorf("neither watched nor not watched: %d", w.Code)
	}
}

func TestNextEpisode(t *testing.T) {
	// Each word is an episode in order: season, number, and what is known
	// of it: w watched, p in the middle of it, x only opened by an earlier
	// version; then when that was.
	for _, c := range []struct{ name, show, next string }{
		{"nothing watched", "1.1 1.2", ""},
		{"the first one watched", "1.1w5 1.2 1.3", "1.2"},
		{"in the middle of the next one", "1.1w5 1.2p6 1.3", ""},
		{"in the middle of an earlier one again", "1.1w5 1.2w4p8 1.3", ""},
		{"an earlier one finished again", "1.1w9 1.2w4 1.3w5 1.4", "1.4"},
		{"one skipped", "1.1w5 1.2 1.3w6 1.4", "1.4"},
		{"the end of a season", "1.1w5 1.2w6 2.1 2.2", "2.1"},
		{"the end of the show", "1.1w5 1.2w6", ""},
		{"specials are never next", "0.1 0.2w9 1.1w5 1.2", "1.2"},
		{"a season marked at once", "1.1w5 1.2w5 1.3w5 2.1", "2.1"},
		{"the next one was only opened, long ago", "1.1w5 1.2x3 1.3", "1.2"},
		{"the next one was only opened, just now", "1.1w5 1.2x8 1.3", "1.2"},
		{"the next one is half watched, from before", "1.1w5 1.2p1 1.3", ""},
	} {
		var eps []episodeMark
		for _, word := range strings.Fields(c.show) {
			e := episodeMark{}
			e.Length = 1_200_000
			fmt.Sscanf(word, "%d.%d", &e.season, &e.episode)
			e.id = fmt.Sprintf("%d.%d", e.season, e.episode)
			rest := strings.TrimPrefix(word, e.id)
			for rest != "" {
				kind := rest[0]
				var at int64
				fmt.Sscanf(rest[1:], "%d", &at)
				rest = strings.TrimLeft(rest[1:], "0123456789")
				e.At = max(e.At, at)
				switch kind {
				case 'w':
					e.Watched = true
				case 'p':
					e.Place = 600_000
				case 'x':
					e.Place = 1_400
				}
			}
			eps = append(eps, e)
		}
		if got, _ := nextEpisode(eps); got != c.next {
			t.Errorf("%s (%s): next is %q, want %q", c.name, c.show, got, c.next)
		}
	}
}
