package library

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"
)

const (
	second = int64(1000)
	minute = 60 * second
	hour   = 60 * minute
)

// The rule about what a report of a player changes, case by case.
func TestWhatAReportChanges(t *testing.T) {
	const film = 100 * minute
	half := Mark{Place: 50 * minute, Length: film, At: 7}
	seen := Mark{Watched: true, Length: film, At: 7}
	again := Mark{Watched: true, Place: 50 * minute, Length: film, At: 7}
	const now = 1000
	for _, c := range []struct {
		name   string
		before Mark
		report Report
		after  Mark
	}{
		// The place moves with the viewer, forwards and back.
		{"first minutes of a new film", Mark{}, Report{3 * minute, film, 10 * second}, Mark{Place: 3 * minute, Length: film, At: now}},
		{"further on", half, Report{55 * minute, film, 10 * second}, Mark{Place: 55 * minute, Length: film, At: now}},
		{"gone back a part", half, Report{20 * minute, film, 10 * second}, Mark{Place: 20 * minute, Length: film, At: now}},
		{"skipped ahead after a second of playing", half, Report{80 * minute, film, second}, Mark{Place: 80 * minute, Length: film, At: now}},

		// A page that has played nothing changes nothing, whatever it shows.
		{"old page, further back", half, Report{20 * minute, film, 0}, half},
		{"old page, further on", half, Report{70 * minute, film, 0}, half},
		{"old page at the end", half, Report{film, film, 0}, half},
		{"left before the first picture", half, Report{0, film, 0}, half},
		{"left before the first picture, length not known yet", half, Report{0, 0, 0}, half},
		{"watched, and opened by mistake", seen, Report{0, film, 0}, seen},
		{"new film, opened and left", Mark{}, Report{0, film, 0}, Mark{}},

		// A place counts from one minute or 2 % on, whichever is first.
		{"59 seconds into a long film", half, Report{minute - 1, film, 59 * second}, half},
		{"one minute into a long film", half, Report{minute, film, 60 * second}, Mark{Place: minute, Length: film, At: now}},
		{"30 seconds into a new film", Mark{}, Report{30 * second, film, 30 * second}, Mark{}},
		{"just below 2 % of an episode", Mark{}, Report{25*second - 1, 21 * minute, second}, Mark{}},
		{"2 % of an episode", Mark{}, Report{25200, 21 * minute, second}, Mark{Place: 25200, Length: 21 * minute, At: now}},
		{"a clip of half a minute", Mark{}, Report{second, 30 * second, second}, Mark{Place: second, Length: 30 * second, At: now}},
		{"half a minute, length not known", Mark{}, Report{30 * second, 0, 30 * second}, Mark{}},
		{"two minutes, length not known", half, Report{2 * minute, 0, 30 * second}, Mark{Place: 2 * minute, Length: film, At: now}},

		// The end: it has been watched, and nobody is in the middle of it.
		{"just before the credits", half, Report{92*minute - 1, film, 10 * second}, Mark{Place: 92*minute - 1, Length: film, At: now}},
		{"the credits", half, Report{92 * minute, film, 10 * second}, Mark{Watched: true, Length: film, At: now}},
		{"the very end", seen, Report{film, film, 10 * second}, Mark{Watched: true, Length: film, At: now}},
		{"beyond the end", half, Report{film + 400, film, 10 * second}, Mark{Watched: true, Length: film, At: now}},

		// Watching never takes "watched" back.
		{"watched, and left after 40 seconds", seen, Report{40 * second, film, 40 * second}, seen},
		{"watched, and watching it again", seen, Report{30 * minute, film, 10 * second}, Mark{Watched: true, Place: 30 * minute, Length: film, At: now}},
		{"further on in the second viewing", again, Report{60 * minute, film, 10 * second}, Mark{Watched: true, Place: 60 * minute, Length: film, At: now}},
		{"end of the second viewing", again, Report{95 * minute, film, 10 * second}, Mark{Watched: true, Length: film, At: now}},

		// Pages from before do not say how much was played.
		{"earlier page, further on", half, Report{55 * minute, film, NotSaid}, Mark{Place: 55 * minute, Length: film, At: now}},
		{"earlier page, left at once", half, Report{0, film, NotSaid}, half},
		{"earlier page, watched before", seen, Report{5 * second, film, NotSaid}, seen},
		{"earlier page, at the end", half, Report{99 * minute, film, NotSaid}, Mark{Watched: true, Length: film, At: now}},
	} {
		if got := c.before.After(c.report, now); got != c.after {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.after)
		}
	}
}

func TestMarksOfTwoEntriesForOneFilm(t *testing.T) {
	early := Mark{Watched: true, Length: 100 * minute, At: 5}
	late := Mark{Place: 10 * minute, Length: 100 * minute, At: 9}
	want := Mark{Watched: true, Place: 10 * minute, Length: 100 * minute, At: 9}
	if a, b := early.With(late), late.With(early); a != want || b != want {
		t.Errorf("joined: %+v and %+v, want %+v either way", a, b, want)
	}
	if got := late.With(Mark{}); got != late {
		t.Errorf("joined with nothing: %+v", got)
	}
}

// The lists ask the database who is in the middle of what, Play asks the
// rule itself. Both must say the same, about whatever an earlier version
// may have stored as well.
func TestTheDatabaseAnswersByTheSameRule(t *testing.T) {
	d := open(t)
	for _, length := range []int64{0, 1, 30 * second, 21 * minute, 100 * minute, 5 * hour} {
		for _, place := range []int64{0, 1, 599, 600, 1000, 25199, 25200, 59999, 60000, 27599, 27600, 27601, 92*minute - 1, 92 * minute, 100 * minute, 101 * minute, 276*minute - 1, 276 * minute} {
			for _, watched := range []bool{false, true} {
				m := Mark{Place: place, Length: length, Watched: watched}
				var inProgress bool
				if err := d.QueryRow(`SELECT `+InProgress("p")+` FROM (SELECT ? AS position_ms, ? AS duration_ms, ? AS played) p`, place, length, b(watched)).Scan(&inProgress); err != nil {
					t.Fatal(err)
				}
				if inProgress != (m.Resume() > 0) {
					t.Errorf("place %d of %d: the database says %v, the rule carries on from %d", place, length, inProgress, m.Resume())
				}
			}
		}
	}
}

// household is a small library with two viewers, for tests of what they do.
func household(t *testing.T) *sql.DB {
	t.Helper()
	d := open(t)
	must := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES('ann','ann','x','owner',0),('bo','bo','x','member',0)`)
	must(`INSERT INTO libraries(id,name,path,created_at) VALUES('l','media','/sample/media',0)`)
	must(`INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES('film','l','movie','Some Film','some film',0),('show','l','show','Good Show','good show',0)`)
	for season := 1; season <= 2; season++ {
		must(`INSERT INTO items(id,library_id,parent_id,kind,title,sort_title,season_number,created_at) VALUES(?,'l','show','season','Season','x',?,0)`, fmt.Sprint("s", season), season)
		for ep := 1; ep <= 3; ep++ {
			must(`INSERT INTO items(id,library_id,parent_id,show_id,kind,title,sort_title,season_number,episode_number,created_at) VALUES(?,'l',?,'show','episode','Episode','x',?,?,0)`,
				fmt.Sprintf("s%de%d", season, ep), fmt.Sprint("s", season), season, ep)
		}
	}
	return d
}

// marks lists what is stored for a viewer: "film:w" for watched, "film:30m"
// for a place, "film:w30m" for both.
func marks(t *testing.T, d *sql.DB, user string) string {
	t.Helper()
	rows, err := d.Query(`SELECT item_id, position_ms, played FROM progress WHERE user_id=? ORDER BY item_id`, user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := ""
	for rows.Next() {
		var id string
		var place, watched int64
		rows.Scan(&id, &place, &watched)
		out += " " + id + ":"
		if watched != 0 {
			out += "w"
		}
		if place != 0 {
			out += fmt.Sprint(place/minute, "m")
		}
	}
	return out
}

func TestViewersOwnMarks(t *testing.T) {
	d := household(t)
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	is := func(user, want string) {
		t.Helper()
		if got := marks(t, d, user); got != want {
			t.Errorf("%s has%s, want%s", user, got, want)
		}
	}
	length := 100 * minute
	do(saveReport(d, "ann", "film", Report{30 * minute, length, minute}))
	do(saveReport(d, "bo", "film", Report{10 * minute, length, minute}))
	is("ann", " film:30m")
	// Watched: no longer in the middle of it. Nobody else's mark changes.
	do(SetWatched(d, "ann", "film", true))
	is("ann", " film:w")
	is("bo", " film:10m")
	// Watching it again, and taking that out of "Continue watching".
	do(saveReport(d, "ann", "film", Report{40 * minute, length, minute}))
	is("ann", " film:w40m")
	do(ForgetPlace(d, "ann", "film"))
	is("ann", " film:w")
	do(ForgetPlace(d, "bo", "film"))
	is("bo", "")
	// Not watched after all; and a place outlives the tick.
	do(saveReport(d, "ann", "film", Report{40 * minute, length, minute}))
	do(SetWatched(d, "ann", "film", false))
	is("ann", " film:40m")
	do(SetWatched(d, "ann", "film", true))
	do(SetWatched(d, "ann", "film", false))
	is("ann", "")

	// A season and a show are all their episodes.
	do(SetWatched(d, "ann", "s1", true))
	is("ann", " s1e1:w s1e2:w s1e3:w")
	do(saveReport(d, "ann", "s2e2", Report{5 * minute, 20 * minute, minute}))
	do(SetWatched(d, "ann", "s1e2", false))
	is("ann", " s1e1:w s1e3:w s2e2:5m")
	do(ForgetPlace(d, "ann", "show"))
	is("ann", " s1e1:w s1e3:w")
	do(SetWatched(d, "ann", "show", true))
	is("ann", " s1e1:w s1e2:w s1e3:w s2e1:w s2e2:w s2e3:w")
	do(SetWatched(d, "ann", "s2", false))
	is("ann", " s1e1:w s1e2:w s1e3:w")
	do(SetWatched(d, "ann", "show", false))
	is("ann", "")
	is("bo", "")

	for _, err := range []error{SetWatched(d, "ann", "nothing", true), SetWatched(d, "ann", "nothing", false), ForgetPlace(d, "ann", "nothing")} {
		if !errors.Is(err, ErrNoSuchItem) {
			t.Errorf("an item that does not exist: %v", err)
		}
	}
	if err := saveReport(d, "ann", "nothing", Report{30 * minute, length, minute}); err == nil {
		t.Error("a place in an item that does not exist was saved")
	}
}

// Marking a whole show as watched does not make every episode the last one
// seen: those watched before keep their date, which Next up goes by.
func TestWhatWasWatchedKeepsItsDate(t *testing.T) {
	d := household(t)
	d.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES
		('ann','s1e1',0,0,1,100), ('ann','s1e2',1190000,1200000,1,200), ('ann','s1e3',300000,1200000,1,300), ('ann','s2e1',2000,1200000,0,400)`)
	before := time.Now().Unix()
	if err := SetWatched(d, "ann", "show", true); err != nil {
		t.Fatal(err)
	}
	for id, changed := range map[string]bool{"s1e1": false, "s1e2": false, "s1e3": true, "s2e1": true, "s2e2": true} {
		var at, place, watched int64
		d.QueryRow(`SELECT updated_at, position_ms, played FROM progress WHERE item_id=?`, id).Scan(&at, &place, &watched)
		if watched != 1 || (at >= before) != changed || changed && place != 0 {
			t.Errorf("%s: watched %d, place %d, at %d (changed: %v)", id, watched, place, at, changed)
		}
	}
}
