package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Going back to the version before, when an update has changed the
// database's layout.
//
// The version before cannot read the new layout, so the copy that was made
// just before the update takes the database's place. That copy may be weeks
// old, and what the household has decided since must not be undone with it:
// a phone that was signed out stays out, the password in use stays in use,
// somebody added gets in and somebody taken out does not. (The versions one
// can go back to have no way of putting any of that right again.) So the
// copy is given the people, the sign-ins and the settings of the database it
// replaces, and what has been watched, before it takes its place.
//
// The database is exchanged before the program's files are. In between, and
// if the power goes at that very moment, the newer program finds a database
// of the earlier layout, which it knows how to bring up to date. The other
// way round the earlier program would find one that it cannot read.

// carried is what is taken over from the database now in use ("since") into
// the copy from before the update ("main"). In place of a table's name in
// braces stand the columns that the table has in both. Films are not carried
// over: how they are told apart and grouped differs from version to version,
// and the earlier version looks through the folders by itself when it starts.
var carried = []string{
	// The people. Whoever has been taken out goes with everything that was
	// kept for them.
	`DELETE FROM users WHERE id NOT IN (SELECT id FROM since.users)`,
	`UPDATE users SET ({users}) = (SELECT {users} FROM since.users n WHERE n.id = users.id)`,
	`INSERT INTO users({users}) SELECT {users} FROM since.users WHERE id NOT IN (SELECT id FROM users)`,
	// Their sign-ins, with those that have ended, and what each device said
	// it can play.
	`DELETE FROM sessions`,
	`INSERT INTO sessions({sessions}) SELECT {sessions} FROM since.sessions`,
	`INSERT INTO device_reports({device_reports}) SELECT {device_reports} FROM since.device_reports`,
	// The settings: among them whether versions may install by themselves,
	// and the key that links to films are signed with.
	`DELETE FROM settings`,
	`INSERT INTO settings({settings}) SELECT {settings} FROM since.settings`,
	// The folders. One that was taken out and added again has another id
	// since then, and is known by its path. (Each has its own id for a path
	// for a moment, so that two that have changed places are not in each
	// other's way.)
	`CREATE TEMP TABLE same_folder AS
	  SELECT o.id AS was, n.id AS now FROM libraries o JOIN since.libraries n ON n.id=o.id
	  UNION ALL
	  SELECT o.id, n.id FROM libraries o JOIN since.libraries n ON n.path=o.path
	    WHERE o.id NOT IN (SELECT id FROM since.libraries) AND n.id NOT IN (SELECT id FROM libraries)`,
	`DELETE FROM libraries WHERE id NOT IN (SELECT was FROM temp.same_folder)`,
	`DELETE FROM item_fts WHERE item_id NOT IN (SELECT id FROM items)`,
	`UPDATE libraries SET path = id WHERE id IN (SELECT id FROM since.libraries)`,
	`UPDATE libraries SET ({libraries}) = (SELECT {libraries} FROM since.libraries n WHERE n.id = libraries.id) WHERE id IN (SELECT id FROM since.libraries)`,
	`INSERT INTO libraries({libraries}) SELECT {libraries} FROM since.libraries WHERE id NOT IN (SELECT now FROM temp.same_folder)`,
	// What has been watched and chosen, for every film the copy knows. What
	// the copy says of a film that has left the library since stays.
	`DELETE FROM progress WHERE item_id IN (SELECT id FROM since.items)`,
	`INSERT INTO progress({progress}) SELECT {progress} FROM since.progress WHERE item_id IN (SELECT id FROM items)`,
	// A film may have another id since then as well. It is known by where its
	// file is.
	`CREATE TEMP TABLE same_film AS
	  SELECT DISTINCT nv.item_id AS now, ov.item_id AS was FROM temp.same_folder s
	  JOIN since.files n ON n.library_id=s.now JOIN since.versions nv ON nv.id=n.version_id
	  JOIN files o ON o.library_id=s.was AND o.rel_path=n.rel_path JOIN versions ov ON ov.id=o.version_id
	  WHERE nv.item_id NOT IN (SELECT id FROM items)`,
	`CREATE INDEX temp.same_film_now ON same_film(now)`, // (a big folder takes a quarter of a minute without it)
	`CREATE TEMP TABLE place AS SELECT {progress} FROM since.progress WHERE item_id IN (SELECT now FROM temp.same_film)`,
	`UPDATE temp.place SET item_id = (SELECT was FROM temp.same_film WHERE now = place.item_id)`,
	`DELETE FROM progress WHERE item_id NOT IN (SELECT id FROM since.items) AND (user_id, item_id) IN (SELECT user_id, item_id FROM temp.place)`,
	// Two films may have been one before: two copies of it that were told
	// apart since. It is watched if either is, and at the place reached last.
	`INSERT INTO progress({progress}) SELECT {progress} FROM temp.place WHERE true ORDER BY updated_at
	  ON CONFLICT(user_id, item_id) DO UPDATE SET played=max(played, excluded.played),
	    position_ms=iif(excluded.updated_at>=updated_at, excluded.position_ms, position_ms),
	    duration_ms=iif(excluded.updated_at>=updated_at, excluded.duration_ms, duration_ms),
	    updated_at=max(updated_at, excluded.updated_at)`,
	`DELETE FROM prefs`,
	`INSERT INTO prefs({prefs}) SELECT {prefs} FROM since.prefs`,
	`DELETE FROM track_memory WHERE scope_id IN (SELECT id FROM since.items)`,
	`INSERT INTO track_memory({track_memory}) SELECT {track_memory} FROM since.track_memory WHERE scope_id IN (SELECT id FROM items)`,
}

// carriedTables are the tables that carried names in braces.
var carriedTables = []string{"users", "sessions", "device_reports", "settings", "libraries", "progress", "prefs", "track_memory"}

// between is called after each step of GoBack. Tests look at what a power
// cut at that moment would leave behind.
var between = func(step string) {}

// GoBack puts the copy from before the last update in the database's place,
// with everything above carried over into it. The database must be closed.
//
// It returns where the replaced database is kept, which is beside the other
// copies. When it returns an error, the database in use is the one it was,
// and nothing is left of the attempt.
func GoBack(dataDir, copied string) (kept string, err error) {
	path := filepath.Join(dataDir, FileName)
	if _, err := os.Stat(copied); err != nil {
		return "", fmt.Errorf("the copy of the accounts and of what has been watched that was made before the update is not there any more, and the earlier version cannot read the newer one: %w", err)
	}
	// The versions with the layouts up to 6 keep their database somewhere else
	// if there is a # in the path (see fetchStrayed). There is one from before
	// the update there, and they would go on with that.
	if at := strings.IndexAny(filepath.ToSlash(path), "#?"); at >= 0 && one(copied, `PRAGMA user_version`) <= 6 {
		return "", fmt.Errorf("the earlier version cannot find its accounts in a folder with a %c in its name or in that of a folder around it, and Local Media keeps its own files in one", filepath.ToSlash(path)[at])
	}
	// The copy comes first: it takes the most room, so that a full disk is
	// found out before anything else is touched.
	ready := beingMade(dataDir)
	os.Remove(ready) // left by an attempt that ended half-way
	defer os.Remove(ready)
	if err := copyFile(copied, ready); err != nil {
		return "", carryFailed(err)
	}
	failed := func(err error) error {
		if lacksRoom(ready) {
			return noRoom(err)
		}
		return carryFailed(err)
	}
	between("copied")
	// Then everything is brought together in the one file. What was written
	// last may still be in a file of its own beside it, which would be left
	// behind when the file gets another name.
	if err := oneFile(path); err != nil {
		return "", failed(err)
	}
	between("in one file")
	if err := carryOver(path, ready); err != nil {
		return "", failed(err)
	}
	between("carried over")
	if kept, err = keepAs(path, dataDir); err != nil {
		return "", failed(err)
	}
	between("kept")
	// This is the one moment that counts. Before it there is the database as
	// it was, after it the one for the earlier version, and never neither.
	if err := rename(ready, path); err != nil {
		os.Remove(kept)
		return "", failed(err)
	}
	settleFolder(dataDir)
	between("exchanged")
	return kept, nil
}

// beingMade is what the database for the earlier version is called until it
// is ready.
func beingMade(dataDir string) string { return filepath.Join(dataDir, FileName+".going-back") }

// TidyGoBack removes what an attempt to go back has left if it was cut short:
// the database it was making, and a second name among the copies for the one
// in use. That one is no copy: it changes with the database.
func TidyGoBack(dataDir string) {
	os.Remove(beingMade(dataDir))
	inUse, err := os.Stat(filepath.Join(dataDir, FileName))
	if err != nil {
		return
	}
	for _, c := range copiesIn(filepath.Join(dataDir, backupDir)) {
		if st, err := os.Stat(c.path); err == nil && os.SameFile(st, inUse) {
			os.Remove(c.path)
		}
	}
}

// ComeBack undoes GoBack: the database it replaced is put in place again.
// It is for when the program's own files could not be exchanged.
func ComeBack(dataDir, kept string) error {
	defer settleFolder(dataDir)
	return rename(kept, filepath.Join(dataDir, FileName))
}

// carryFailed says in plain words why going back did not go through.
func carryFailed(err error) error {
	switch {
	case Cause(err) == Full || diskFull(err):
		return noRoom(err)
	case Cause(err) == Busy:
		return fmt.Errorf("another program is using %s. Try again in a moment. (%w)", theFile, err)
	}
	return fmt.Errorf("the passwords and sign-ins in use now could not be carried over to it, and without them old passwords, and devices that have been signed out, would work again. (%w)", err)
}

func noRoom(err error) error {
	return fmt.Errorf("the disk that Local Media keeps its own files on is full. Make some room on it and try again. (%w)", err)
}

// lacksRoom reports whether the disk has no room for a little more. SQLite
// speaks only of a "disk I/O error" when there is none for the small files
// that it keeps beside a database. (The file is thrown away afterwards.)
func lacksRoom(ready string) bool {
	f, err := os.OpenFile(ready, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.Write(make([]byte, 256<<10))
	return diskFull(err)
}

// oneFile works everything that was written last into the database's own
// file, so that nothing belongs to it but that file.
func oneFile(path string) error {
	d, err := once(path, "mode=rw&_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer d.Close()
	if state(d) != whole {
		var users int
		if err := d.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil {
			return err
		}
		return errors.New("the database in use is not as it should be")
	}
	var mode string
	if err := d.QueryRow(`PRAGMA journal_mode=DELETE`).Scan(&mode); err != nil {
		return err
	}
	if mode != "delete" {
		return errors.New("another program is still using the database")
	}
	if err := d.Close(); err != nil {
		return err
	}
	return settle(path)
}

// carryOver takes over into the file ready what has been decided and
// watched in the database at path, all of it or none, and checks the result.
func carryOver(path, ready string) error {
	// Nothing is written beside the file: it is thrown away if this fails.
	d, err := once(ready, "mode=rw&_pragma=foreign_keys(1)&_pragma=journal_mode(MEMORY)")
	if err != nil {
		return err
	}
	defer d.Close()
	if _, err := d.Exec(`ATTACH ? AS since`, address(path, "mode=ro")); err != nil {
		return err
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	columns := []string{}
	for _, table := range carriedTables {
		var both sql.NullString
		if err := tx.QueryRow(`SELECT group_concat(name, ', ') FROM pragma_table_info(?1, 'main')
		  WHERE name IN (SELECT name FROM pragma_table_info(?1, 'since'))`, table).Scan(&both); err != nil {
			return err
		}
		if both.String == "" {
			return fmt.Errorf("there is no %s in both", table)
		}
		columns = append(columns, "{"+table+"}", both.String)
	}
	named := strings.NewReplacer(columns...)
	for i, step := range carried {
		if _, err := tx.Exec(named.Replace(step)); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	var strays int
	if err := tx.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&strays); err != nil {
		return err
	}
	if strays > 0 {
		return fmt.Errorf("%d rows would point to nothing", strays)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := d.Close(); err != nil {
		return err
	}
	if err := settle(ready); err != nil {
		return err
	}
	if !isGood(ready) {
		return errors.New("what was made is not good")
	}
	return nil
}

// keepAs gives the database a second name among the copies, where it stays
// when another takes its place. Where the disk cannot give a file two names,
// it is copied.
func keepAs(path, dataDir string) (string, error) {
	dir := filepath.Join(dataDir, backupDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for at := time.Now().UTC(); ; at = at.Add(time.Second) {
		kept := filepath.Join(dir, fmt.Sprintf("localmedia-schema%d-%s.db", SchemaVersion(), at.Format(stampStyle)))
		if _, err := os.Lstat(kept); err == nil {
			continue
		}
		if os.Link(path, kept) == nil {
			settleFolder(dir)
			return kept, nil
		}
		if err := copyFile(path, kept); err != nil {
			os.Remove(kept)
			return "", err
		}
		return kept, nil
	}
}

// settleFolder waits until the names in a folder have reached the disk.
// Windows does that by itself, and does not let it be asked for.
func settleFolder(dir string) {
	if f, err := os.Open(dir); err == nil {
		f.Sync()
		f.Close()
	}
}
