package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// What a damaged database still gives.
//
// The newest copy is up to a day old, and can be weeks old at the first
// start after an update. What people have watched since is nearly always
// still in the damaged file: as a rule a page or two of it are spoilt, and
// there are many. So before a copy takes the database's place, the damaged
// file is read once more, row by row. A row that cannot be read is passed
// over, and so is one with a value that cannot be true: a damaged page may
// well give rows, and they may say anything. What is left is joined with
// what the copy knows, and never takes anything from it.
//
// Only what was watched is fetched, and the accounts of people the copy
// does not know, because what they watched would be nobody's without them.
// The list of films is found again by looking at the folders. (Where there
// is no copy, the folders themselves are fetched too: see withoutCopy.)

// How much could still be read of what was watched after the copy was made
// (see Note).
const (
	ReadAll  = "all"
	ReadSome = "some"
	ReadNone = "none"
)

// rescue reads the damaged database at path and joins what people have
// watched into the copy that is to take its place. Whatever goes wrong with
// that, the copy is still good and the program has to start: then the copy
// stays as it was. It returns how much could be read.
func rescue(into *sql.DB, path string, now time.Time) (read string) {
	tx, err := into.Begin()
	if err != nil {
		return ReadNone
	}
	defer tx.Rollback()
	// SQLite is made to put up with damaged files. Should it stumble over
	// one all the same, that must not end every start from now on.
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() != nil {
			read = ReadNone
		}
	}()
	// Nothing is written to it. And SQLite is told to do what it can with a
	// file of which the end or a part of the list of tables is missing: by
	// itself it gives up on the whole file then. (That is one more thing
	// that writable_schema stands for.)
	from, err := once(path, "mode=ro&_pragma=busy_timeout(5000)&_pragma=writable_schema(1)")
	if err != nil {
		return ReadNone
	}
	defer from.Close()
	// Where the list of tables is damaged, only the first question fails.
	var tables int
	from.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&tables)
	r := &rescuer{tx: tx, from: from, now: now.Unix(), latest: latest(path, now), until: time.Now().Add(30 * time.Second),
		elsewhere: map[string][]mark{}}
	switch {
	case r.all() != nil || tx.Commit() != nil || r.lost && r.found == 0:
		return ReadNone
	case r.lost:
		return ReadSome
	}
	return ReadAll
}

// latest is the last moment that something in the file can be about, with a
// day to spare. The PC's clock may be wrong at the moment: then the file's
// own date is later.
func latest(path string, now time.Time) int64 {
	for _, end := range []string{"", "-wal"} {
		if st, err := os.Stat(path + end); err == nil && st.ModTime().After(now) {
			now = st.ModTime()
		}
	}
	return now.Add(24 * time.Hour).Unix()
}

type rescuer struct {
	tx     *sql.Tx // the copy
	from   *sql.DB // the damaged one
	now    int64
	latest int64
	until  time.Time       // a failing drive can take seconds over every answer, and the program has to start
	users  map[string]bool // those the copy knows
	films  map[string]bool // and episodes, by their ids: those the copy knows
	joins  *sql.Stmt       // see join
	// What was watched of films that the copy does not know, by their id.
	elsewhere map[string][]mark
	found     int  // marks that were read and made sense
	lost      bool // some could not be read, or did not
}

// mark is what one person has watched of one film.
type mark struct {
	user               string
	place, length, at  int64
	watched            bool
	folder, rel, print string // where the film is, if that is what tells which it is
	size, putAside     int64
}

// all is the order of it. An error is one of the copy, never of the damaged
// file.
func (r *rescuer) all() error {
	var err error
	if r.users, err = r.known(`SELECT id FROM users`); err != nil {
		return err
	}
	if r.films, err = r.known(`SELECT id FROM items WHERE kind NOT IN ('show','season')`); err != nil {
		return err
	}
	// The rule is that of library.Mark.With: a film has been watched if
	// either says so, and the place is the one from the later of the two.
	r.joins, err = r.tx.Prepare(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,item_id) DO UPDATE SET played=max(played, excluded.played), updated_at=max(updated_at, excluded.updated_at),
			position_ms=CASE WHEN excluded.updated_at>updated_at THEN excluded.position_ms ELSE position_ms END,
			duration_ms=CASE WHEN excluded.updated_at>updated_at THEN excluded.duration_ms ELSE duration_ms END
		WHERE excluded.updated_at>updated_at OR excluded.played>played`)
	if err != nil {
		return err
	}
	defer r.joins.Close()
	for _, part := range []func() error{r.accounts, r.folders, r.progress, r.byPlace, r.kept} {
		if err := part(); err != nil {
			return err
		}
	}
	return nil
}

// known gives the ids in the copy that a question finds.
func (r *rescuer) known(query string) (map[string]bool, error) {
	rows, err := r.tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// accounts brings those of people who were added after the copy was made.
func (r *rescuer) accounts() error {
	_, err := r.each("users", "id, name, password_hash, role, created_at", func(v []any) error {
		id, name, hash, role, created := text(v[0]), text(v[1]), text(v[2]), text(v[3]), number(v[4])
		if r.users[id] {
			return nil
		}
		if !ids.Valid(id) || name == "" || !strings.HasPrefix(hash, "$argon2id$") || role != "owner" && role != "member" || created < 0 || created > r.latest {
			return errSenseless
		}
		// Not if somebody else has that name now.
		res, err := r.tx.Exec(`INSERT OR IGNORE INTO users(id,name,password_hash,role,created_at) VALUES(?,?,?,?,?)`, id, name, hash, role, created)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			r.users[id] = true
		}
		return nil
	})
	return err
}

// folders brings the library folders where there was no copy to begin with.
// (A copy has its own, and the owner knows which have been added since.)
func (r *rescuer) folders() error {
	if there, err := r.known(`SELECT id FROM libraries`); err != nil || len(there) > 0 {
		return err
	}
	_, err := r.each("libraries", "id, name, path, created_at", func(v []any) error {
		id, name, path, created := text(v[0]), text(v[1]), text(v[2]), number(v[3])
		if !ids.Valid(id) || path == "" || created < 0 || created > r.latest {
			return errSenseless
		}
		_, err := r.tx.Exec(`INSERT OR IGNORE INTO libraries(id,name,path,created_at) VALUES(?,?,?,?)`, id, name, path, created)
		return err
	})
	return err
}

func (r *rescuer) progress() error {
	whole, err := r.each("progress", "user_id, item_id, position_ms, duration_ms, played, updated_at", func(v []any) error {
		m, item := mark{user: text(v[0])}, text(v[1])
		if item == "" || !m.says(v[2:6], r) {
			return errSenseless
		}
		if m.nothing() {
			return nil
		}
		r.found++
		if r.films[item] {
			return r.join(m, item)
		}
		r.elsewhere[item] = append(r.elsewhere[item], m)
		return nil
	})
	r.lost = r.lost || !whole
	return err
}

// byPlace is for the marks of films that the copy does not know under that
// id: they came later. Where the film is tells which it is.
func (r *rescuer) byPlace() error {
	if len(r.elsewhere) == 0 {
		return nil
	}
	folders := map[string]string{}
	folder := func(v []any) error {
		if id, path := text(v[0]), text(v[1]); id != "" && path != "" {
			folders[id] = path
		}
		return nil
	}
	rows, err := r.tx.Query(`SELECT id, path FROM libraries`)
	if err != nil {
		return err
	}
	for rows.Next() {
		v := make([]any, 2)
		rows.Scan(&v[0], &v[1])
		folder(v)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := r.each("libraries", "id, path", folder); err != nil {
		return err
	}
	item := map[string]string{} // of a version
	if _, err := r.each("versions", "id, item_id", func(v []any) error {
		if id, of := text(v[0]), text(v[1]); r.elsewhere[of] != nil {
			item[id] = of
		}
		return nil
	}); err != nil {
		return err
	}
	placed := map[string]bool{}
	_, err = r.each("files", "version_id, library_id, rel_path, size, fingerprint", func(v []any) error {
		of, ok := item[text(v[0])]
		if !ok {
			return nil
		}
		for _, m := range r.elsewhere[of] {
			m.folder, m.rel, m.size, m.print = folders[text(v[1])], text(v[2]), number(v[3]), text(v[4])
			if !m.placed() {
				return errSenseless
			}
			if err := r.give(m); err != nil {
				return err
			}
		}
		placed[of] = true
		return nil
	})
	r.lost = r.lost || len(placed) < len(r.elsewhere)
	return err
}

// kept brings the marks that are kept for films outside the library.
func (r *rescuer) kept() error {
	var there int
	if err := r.from.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='kept_marks'`).Scan(&there); err != nil {
		r.lost = true
	} else if there == 0 {
		return nil // earlier versions had none
	}
	whole, err := r.each("kept_marks", "user_id, folder, rel_path, size, fingerprint, position_ms, duration_ms, played, updated_at, kept_at", func(v []any) error {
		m := mark{user: text(v[0]), folder: text(v[1]), rel: text(v[2]), size: number(v[3]), print: text(v[4]), putAside: number(v[9])}
		if !m.placed() || !m.says(v[5:9], r) || m.putAside < 0 || m.putAside > r.latest {
			return errSenseless
		}
		if m.nothing() {
			return nil
		}
		r.found++
		return r.give(m)
	})
	r.lost = r.lost || !whole
	return err
}

// give joins a mark with those of the film in its place, if that is the
// same film. Otherwise the mark is kept until the film turns up: the next
// look finds it, by its content or by where it is (see library.restore).
func (r *rescuer) give(m mark) error {
	if m.putAside == 0 {
		m.putAside = r.now
	}
	var item string
	err := r.tx.QueryRow(`SELECT v.item_id FROM libraries l JOIN files f ON f.library_id=l.id JOIN versions v ON v.id=f.version_id
		WHERE l.path=? AND f.rel_path=? AND f.size=? AND (f.fingerprint=? OR f.fingerprint='' OR ?='')`, m.folder, m.rel, m.size, m.print, m.print).Scan(&item)
	switch {
	case err == nil:
		return r.join(m, item)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	case !r.users[m.user]:
		r.lost = true
		return nil
	}
	_, err = r.tx.Exec(`INSERT INTO kept_marks(user_id,folder,rel_path,size,fingerprint,position_ms,duration_ms,played,updated_at,kept_at)
		SELECT ?1,?2,?3,?4,?5,?6,?7,?8,?9,?10 WHERE NOT EXISTS (SELECT 1 FROM kept_marks WHERE user_id=?1 AND folder=?2 AND rel_path=?3
			AND size=?4 AND fingerprint=?5 AND position_ms=?6 AND played=?8 AND updated_at=?9)`,
		m.user, m.folder, m.rel, m.size, m.print, m.place, m.length, m.watched, m.at, m.putAside)
	return err
}

// join gives a film in the copy what one person has watched of it.
func (r *rescuer) join(m mark, item string) error {
	if !r.users[m.user] {
		r.lost = true
		return nil
	}
	_, err := r.joins.Exec(m.user, item, m.place, m.length, m.watched, m.at)
	return err
}

var errSenseless = errors.New("this cannot be true")

// each reads the rows of a table of the damaged file, in the order of their
// numbers. After a row that cannot be read it goes on with the next number
// there can be: a spoilt page takes the rows on it, not those behind it.
// whole says that there was no such row, and none that made no sense.
func (r *rescuer) each(table, columns string, use func(v []any) error) (whole bool, err error) {
	whole = true
	n := strings.Count(columns, ",") + 2
	// (Not by way of an index: that may be what is damaged.)
	query := fmt.Sprintf(`SELECT rowid, %s FROM %s NOT INDEXED WHERE rowid >= ? ORDER BY rowid`, columns, table)
	// The largest page there is of such a table, one that only says where
	// others are, stands for about 16,000 rows. When more than that fail one
	// after the other, there is nothing more.
	next := int64(0)
	for failed := 0; failed < 20000 && time.Now().Before(r.until); failed++ {
		rows, err := r.from.Query(query, next)
		if err == nil {
			for rows.Next() {
				v := make([]any, n)
				into := make([]any, n)
				for i := range v {
					into[i] = &v[i]
				}
				if err = rows.Scan(into...); err != nil {
					break
				}
				// The numbers follow each other closely. One that is far off
				// is part of what is spoilt, and not where to go on from.
				if at := number(v[0]); at >= next && at-next < 1_000_000 {
					next, failed = at+1, 0
				}
				if bad := use(v[1:]); errors.Is(bad, errSenseless) {
					whole = false
				} else if bad != nil {
					rows.Close()
					return false, bad
				}
			}
			if err == nil {
				err = rows.Err()
			}
			rows.Close()
		}
		if err == nil {
			return whole, nil
		}
		whole = false
		if why := Cause(err); why != Damaged && why != Failing {
			break // there is no such table, for one
		}
		next++
	}
	return false, nil
}

// says takes over the values that every mark has, and tells whether they
// can be true: a film is not longer than ten days, nobody is much further
// than its end, and nothing was watched tomorrow.
func (m *mark) says(v []any, r *rescuer) bool {
	watched := number(v[2])
	m.place, m.length, m.watched, m.at = number(v[0]), number(v[1]), watched == 1, number(v[3])
	const longest = 10 * 24 * 3600 * 1000
	return m.user != "" && m.place >= 0 && m.place <= longest && m.length >= 0 && m.length <= longest &&
		(m.length == 0 || m.place <= m.length+m.length/10+60_000) &&
		(watched == 0 || watched == 1) && m.at >= 0 && m.at <= r.latest
}

func (m *mark) nothing() bool { return m.place == 0 && !m.watched }

func (m *mark) placed() bool { return m.folder != "" && m.rel != "" && m.size >= 0 }

// text is a value that has to be a text, or "" if it is not one.
func text(v any) string {
	s, _ := v.(string)
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return ""
	}
	return s
}

// number is a value that has to be a whole number, or -1 if it is not one.
func number(v any) int64 {
	if n, ok := v.(int64); ok {
		return n
	}
	return -1
}
