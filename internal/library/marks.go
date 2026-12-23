package library

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// What each viewer has watched, and where they are.
//
// Two things are kept for a viewer and a film (or an episode), and neither
// follows from the other:
//
// Watched: they have seen it. Watching never takes that back, however
// often they start the film again. Only they do, by saying so.
//
// The place: where they are in the present viewing. It may stand in the
// middle of a film they have watched already: they are watching it again,
// and it belongs under "Continue watching" again.

// Mark is both, for one viewer and one film.
type Mark struct {
	Watched bool
	Place   int64 // milliseconds from the start; 0 when they are not in the middle of it
	Length  int64 // of the film, as the player reported it; 0 when that is not known
	At      int64 // when they last watched it, or said that they have (Unix seconds)
}

// Report is what the page that plays a film says every few seconds.
type Report struct {
	Place, Length int64
	// Played is how much of the film was really played on that page since
	// it last reported, or NotSaid.
	Played int64
}

// NotSaid stands for the answer of pages that do not say how much was
// played, as none did up to v0.3.1. Such a report is taken at its word.
const NotSaid = -1

const (
	watchedPercent = 92     // from here on a film has been seen: what is left are its credits
	placeCounts    = 60_000 // a place counts from one minute on, or from
	placePercent   = 2      // this part of the film, whichever comes first
)

// After is the rule: what the mark is after a report. Every list goes by
// what this leaves (see Resume and inProgress).
func (m Mark) After(r Report, now int64) Mark {
	switch {
	case r.Played == 0:
		// A page that was only left open, or opened and not started. The
		// viewer may have gone on elsewhere since: what it shows says
		// nothing about where they are.
		return m
	case atTheEnd(r.Place, r.Length):
		return Mark{Watched: true, Length: r.Length, At: now}
	case !counts(r.Place, r.Length):
		// Just begun. If it was opened by mistake, the place from before
		// is still the right one.
		return m
	}
	if r.Length == 0 {
		r.Length = m.Length
	}
	return Mark{Watched: m.Watched, Place: r.Place, Length: r.Length, At: now}
}

func atTheEnd(place, length int64) bool {
	return length > 0 && place*100 >= length*watchedPercent
}

func counts(place, length int64) bool {
	return place >= placeCounts || length > 0 && place > 0 && place*100 >= length*placePercent
}

// Resume is the place to carry on from, or 0 for the beginning. What an
// earlier version stored is read by the same rule: it also kept the place a
// few seconds into a film that was only opened, and the end of one that was
// watched through.
func (m Mark) Resume() int64 {
	if !counts(m.Place, m.Length) || atTheEnd(m.Place, m.Length) {
		return 0
	}
	return m.Place
}

// With joins what is known of two entries that turned out to be the same
// film: it has been watched if either has, and the viewer is where they
// were last.
func (m Mark) With(o Mark) Mark {
	if o.At > m.At {
		m, o = o, m
	}
	m.Watched = m.Watched || o.Watched
	return m
}

// InProgress is the question "is Resume more than 0?" as the database can
// answer it for the rows of the progress table, called p in the query.
func InProgress(p string) string {
	return fmt.Sprintf(`(%[1]s.position_ms > 0 AND (%[1]s.position_ms >= %[2]d OR %[1]s.duration_ms > 0 AND %[1]s.position_ms*100 >= %[1]s.duration_ms*%[3]d)
		AND NOT (%[1]s.duration_ms > 0 AND %[1]s.position_ms*100 >= %[1]s.duration_ms*%[4]d))`, p, placeCounts, placePercent, watchedPercent)
}

// ErrNoSuchItem says that there is no film, episode, season or show with
// that id.
var ErrNoSuchItem = errors.New("there is no such film or show")

// queryer is a database or a transaction in it.
type queryer interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func markOf(q queryer, userID, itemID string) (Mark, error) {
	var m Mark
	err := q.QueryRow(`SELECT position_ms, duration_ms, played, updated_at FROM progress WHERE user_id=? AND item_id=?`, userID, itemID).
		Scan(&m.Place, &m.Length, &m.Watched, &m.At)
	if errors.Is(err, sql.ErrNoRows) {
		return Mark{}, nil
	}
	return m, err
}

func setMark(q queryer, userID, itemID string, m Mark) error {
	_, err := q.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,item_id) DO UPDATE SET position_ms=excluded.position_ms, duration_ms=excluded.duration_ms,
		played=excluded.played, updated_at=excluded.updated_at`, userID, itemID, m.Place, m.Length, b(m.Watched), m.At)
	return err
}

// SaveReport stores what a report changes. It says whether there was
// anything to store.
func SaveReport(d *sql.DB, userID, itemID string, r Report) (stored bool, err error) {
	if r.Played == 0 {
		return false, nil // (see After) so nobody has to wait for the database
	}
	tx, err := d.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	old, err := markOf(tx, userID, itemID)
	if err != nil {
		return false, err
	}
	m := old.After(r, time.Now().Unix())
	if m == old {
		return false, nil
	}
	if err := setMark(tx, userID, itemID, m); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// meant says which items a viewer means when they mark one: a film or an
// episode is itself, a season or a show is all its episodes. (That includes
// episodes whose file is gone at the moment. Whoever has watched the whole
// show has watched those too, should they come back.)
const meant = `(SELECT id FROM items WHERE id=@item AND kind IN ('movie','episode','video')
	UNION ALL SELECT id FROM items WHERE kind='episode' AND show_id=@item
	UNION ALL SELECT id FROM items WHERE kind='episode' AND parent_id=@item)`

// What is known of a film that is no longer there goes to the next file with
// the same content that turns up (see fromElsewhere and restore). So what a
// viewer takes back is taken back there as well. sameGone are the items of
// films that are gone and have the content of one that is meant (or whose
// drive is away: when it is back, they may turn out to be gone from it);
// sameKept are the marks that were put aside of such files, or of what was
// in the place of one (see keepMarks).
const (
	sameGone = `(SELECT w.item_id FROM versions v CROSS JOIN files f ON f.version_id=v.id CROSS JOIN files g ON g.fingerprint=f.fingerprint AND g.size=f.size
		CROSS JOIN versions w ON w.id=g.version_id CROSS JOIN items i ON i.id=w.item_id WHERE v.item_id IN ` + meant + ` AND f.fingerprint<>'' AND i.presence<>1)`
	sameKept = `id IN (SELECT k.id FROM versions v CROSS JOIN files f ON f.version_id=v.id CROSS JOIN libraries l ON l.id=f.library_id CROSS JOIN kept_marks k ON k.user_id=@user
		WHERE v.item_id IN ` + meant + ` AND (f.fingerprint<>'' AND f.fingerprint=k.fingerprint OR f.rel_path=k.rel_path AND l.path=k.folder))`
)

// takeBack changes marks of the items that are meant, and of the same films
// elsewhere. A mark that says nothing after that is removed: left in place,
// its date would pass for the last thing the viewer watched of a show.
func takeBack(tx *sql.Tx, what string, args ...any) error {
	for _, of := range []struct{ table, which string }{
		{"progress", `user_id=@user AND (item_id IN ` + meant + ` OR item_id IN ` + sameGone + `)`},
		{"kept_marks", sameKept},
	} {
		for _, q := range []string{
			`UPDATE ` + of.table + ` SET ` + what + `=0 WHERE ` + of.which,
			`DELETE FROM ` + of.table + ` WHERE played=0 AND NOT ` + InProgress(of.table) + ` AND ` + of.which,
		} {
			if _, err := tx.Exec(q, args...); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetWatched is a viewer saying that they have watched a film, an episode,
// a season or a show, or that they have not. Having watched it, they are no
// longer in the middle of it. Not having watched it says nothing about the
// place.
func SetWatched(d *sql.DB, userID, itemID string, watched bool) error {
	return change(d, itemID, func(tx *sql.Tx) error {
		user, item := sql.Named("user", userID), sql.Named("item", itemID)
		if watched {
			// What was watched already keeps its date: the date tells which
			// episode was seen last, and so which one is next.
			_, err := tx.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at)
				SELECT @user, id, 0, 0, 1, @now FROM `+meant+` WHERE true
				ON CONFLICT(user_id,item_id) DO UPDATE SET played=1, position_ms=0, updated_at=excluded.updated_at
				WHERE progress.played=0 OR `+InProgress("progress"), user, item, sql.Named("now", time.Now().Unix()))
			return err
		}
		return takeBack(tx, "played", user, item)
	})
}

// ForgetPlace takes a film, or everything in a season or show, out of
// "Continue watching". That it was watched, if it was, stays.
func ForgetPlace(d *sql.DB, userID, itemID string) error {
	return change(d, itemID, func(tx *sql.Tx) error {
		return takeBack(tx, "position_ms", sql.Named("user", userID), sql.Named("item", itemID))
	})
}

func change(d *sql.DB, itemID string, do func(tx *sql.Tx) error) error {
	var one int
	if err := d.QueryRow(`SELECT 1 FROM items WHERE id=?`, itemID).Scan(&one); errors.Is(err, sql.ErrNoRows) {
		return ErrNoSuchItem
	} else if err != nil {
		return err
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}
