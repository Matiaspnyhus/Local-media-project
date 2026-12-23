// Package db opens the SQLite database and upgrades its schema.
//
// Rules fixed in M0: the database lives on local disk in the data folder,
// it is copied to backups/ before any schema upgrade, and upgrades only
// move forward.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// FileName is the database file inside the data folder.
const FileName = "localmedia.db"

// migrations are applied in order; the index+1 is the schema version stored
// in PRAGMA user_version. Never edit a released entry: add a new one.
var migrations = []string{
	// 1: M0 schema. item -> versions -> files is the model for all media.
	`
CREATE TABLE settings (key TEXT PRIMARY KEY, value BLOB NOT NULL);

CREATE TABLE users (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('owner','member')),
  created_at INTEGER NOT NULL
);

CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  token_hash TEXT NOT NULL UNIQUE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  device_name TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  last_seen_at INTEGER NOT NULL,
  revoked_at INTEGER
);

CREATE TABLE libraries (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  path TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);

CREATE TABLE items (
  id TEXT PRIMARY KEY,
  library_id TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  parent_id TEXT REFERENCES items(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  sort_title TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX items_library ON items(library_id, sort_title);
CREATE INDEX items_parent ON items(parent_id);

CREATE TABLE versions (
  id TEXT PRIMARY KEY,
  item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  label TEXT NOT NULL DEFAULT ''
);
CREATE INDEX versions_item ON versions(item_id);

CREATE TABLE files (
  id TEXT PRIMARY KEY,
  version_id TEXT NOT NULL REFERENCES versions(id) ON DELETE CASCADE,
  library_id TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  part_index INTEGER NOT NULL DEFAULT 0,
  rel_path TEXT NOT NULL,
  size INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  missing INTEGER NOT NULL DEFAULT 0,
  UNIQUE (library_id, rel_path)
);
CREATE INDEX files_version ON files(version_id);

CREATE TABLE progress (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  position_ms INTEGER NOT NULL,
  duration_ms INTEGER NOT NULL,
  played INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (user_id, item_id)
);

CREATE VIRTUAL TABLE item_fts USING fts5(item_id UNINDEXED, title, tokenize='unicode61 remove_diacritics 2');
`,
	// 2: M1 library. Items become films, shows, seasons and episodes; each
	// file remembers what ffprobe said about it, so later versions never
	// need to re-read the owner's whole library.
	`
ALTER TABLE items ADD COLUMN year INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN season_number INTEGER;
ALTER TABLE items ADD COLUMN episode_number INTEGER;
ALTER TABLE items ADD COLUMN episode_end INTEGER;
ALTER TABLE items ADD COLUMN overview TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN name_source TEXT NOT NULL DEFAULT '';
CREATE INDEX items_kind ON items(kind, sort_title);

-- 0 = not inspected yet, 1 = inspected, 2 = could not be read
ALTER TABLE files ADD COLUMN probed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN probed_size INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN probed_mtime INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN container TEXT NOT NULL DEFAULT '';
ALTER TABLE files ADD COLUMN bit_rate INTEGER NOT NULL DEFAULT 0;
-- size plus a hash of the first and last 64 KB: recognises a moved file
ALTER TABLE files ADD COLUMN fingerprint TEXT NOT NULL DEFAULT '';
CREATE INDEX files_fingerprint ON files(fingerprint);

CREATE TABLE streams (
  file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  idx INTEGER NOT NULL,
  kind TEXT NOT NULL,              -- video, audio, subtitle
  codec TEXT NOT NULL DEFAULT '',
  profile TEXT NOT NULL DEFAULT '',
  level INTEGER NOT NULL DEFAULT 0,
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  pix_fmt TEXT NOT NULL DEFAULT '',
  bit_depth INTEGER NOT NULL DEFAULT 0,
  color_transfer TEXT NOT NULL DEFAULT '',
  color_primaries TEXT NOT NULL DEFAULT '',
  frame_rate TEXT NOT NULL DEFAULT '',
  channels INTEGER NOT NULL DEFAULT 0,
  channel_layout TEXT NOT NULL DEFAULT '',
  sample_rate INTEGER NOT NULL DEFAULT 0,
  bit_rate INTEGER NOT NULL DEFAULT 0,
  language TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  is_default INTEGER NOT NULL DEFAULT 0,
  is_forced INTEGER NOT NULL DEFAULT 0,
  is_commentary INTEGER NOT NULL DEFAULT 0,
  is_hearing_impaired INTEGER NOT NULL DEFAULT 0,
  side_data TEXT NOT NULL DEFAULT '',   -- e.g. "dovi:5" for Dolby Vision profile 5
  PRIMARY KEY (file_id, idx)
);

-- subtitle files that sit next to a video ("Film.en.srt")
CREATE TABLE sidecars (
  id TEXT PRIMARY KEY,
  file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  rel_path TEXT NOT NULL,
  format TEXT NOT NULL,
  language TEXT NOT NULL DEFAULT '',
  is_forced INTEGER NOT NULL DEFAULT 0,
  UNIQUE (file_id, rel_path)
);
`,
	// 3: online lookups. match_key is the title as the file names it,
	// which is what the scan matches on; the title shown may then be
	// replaced by the proper one from TMDB without confusing the scan.
	`
ALTER TABLE items ADD COLUMN match_key TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN tmdb_id INTEGER NOT NULL DEFAULT 0;
-- 0 = not looked up yet, 1 = found, 2 = looked up and not found
ALTER TABLE items ADD COLUMN lookup_state INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN lookup_at INTEGER NOT NULL DEFAULT 0;
-- file name of the poster in the artwork folder, '' when there is none
ALTER TABLE items ADD COLUMN poster TEXT NOT NULL DEFAULT '';
`,
	// 4: speed at 50,000 files. Each episode remembers its show directly,
	// so a show's episodes are one index lookup instead of two joins.
	`
ALTER TABLE items ADD COLUMN show_id TEXT;
UPDATE items SET show_id = (SELECT se.parent_id FROM items se WHERE se.id = items.parent_id) WHERE kind = 'episode';
CREATE INDEX items_show ON items(show_id, season_number, episode_number);
-- only the files still waiting to be inspected, so the planner is never
-- tempted to start a library query from this index
CREATE INDEX files_pending ON files(probed) WHERE probed = 0;
CREATE INDEX items_lookup ON items(lookup_state, kind);
CREATE INDEX progress_recent ON progress(user_id, updated_at);
`,
	// 5: playing files a browser cannot take as they are. What each viewer
	// prefers, what they last chose for a show (or a film), and where each
	// file can be cut into chunks, which is worked out once and kept.
	`
CREATE TABLE prefs (
  user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  audio_lang TEXT NOT NULL DEFAULT '',
  sub_lang TEXT NOT NULL DEFAULT '',
  subs TEXT NOT NULL DEFAULT 'auto'
);
CREATE TABLE track_memory (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scope_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,  -- the show, or the film itself
  audio_lang TEXT NOT NULL DEFAULT '',
  sub_lang TEXT NOT NULL DEFAULT '',
  subs_on INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (user_id, scope_id)
);
CREATE TABLE cuts (
  file_id TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
  stamp TEXT NOT NULL,   -- the file's size and date when the cuts were found
  grid TEXT NOT NULL
);
`,
	// 6: what the review of M3 found. What each signed-in device said it can
	// play is kept with its sign-in, so a page left open still gets the
	// right treatment after the program restarts.
	`
CREATE TABLE device_reports (
  session_id TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
  caps TEXT NOT NULL,                   -- the report as the device sent it
  user_agent TEXT NOT NULL DEFAULT '',  -- how the browser describes itself
  updated_at INTEGER NOT NULL
);

-- What a viewer picked is kept as the pick itself and its kind, not only
-- as two languages: a language does not say which of two English sound
-- tracks it was, or whether the subtitles were the full or the forced ones.
-- Rows from before this have sub_kind '' and are read as languages only.
ALTER TABLE track_memory ADD COLUMN audio_index INTEGER NOT NULL DEFAULT -1;  -- the sound track, counted from 0
ALTER TABLE track_memory ADD COLUMN audio_kind TEXT NOT NULL DEFAULT '';      -- '' ordinary sound, 'commentary'
ALTER TABLE track_memory ADD COLUMN sub_key TEXT NOT NULL DEFAULT '';         -- the subtitle as the page names it, '' for none
ALTER TABLE track_memory ADD COLUMN sub_kind TEXT NOT NULL DEFAULT '';        -- 'full', 'described', 'forced', 'off', or 'untouched' (only sound was picked)

-- The four-letter label a file gives each codec ("hvc1", "hev1"). HEVC in
-- an MP4 plays on Apple devices under the first label and not the second.
ALTER TABLE streams ADD COLUMN codec_tag TEXT NOT NULL DEFAULT '';

-- Two kinds of file are inspected again, because what was stored about
-- them is wrong or lacks something now needed: files that may be WebM,
-- which used to be stored as MKV (Firefox and Safari play WebM and not
-- MKV), and MP4 or MOV files with an HEVC picture, whose label was not
-- kept. An inspected size that cannot match marks them for the next round
-- (see library.ProbePending). Until then they keep what was stored.
UPDATE files SET probed_size = -1 WHERE probed = 1 AND (
  (container = 'matroska' AND (rel_path LIKE '%.webm'
    OR id IN (SELECT file_id FROM streams WHERE kind = 'video' AND codec IN ('vp8','vp9','av1'))))
  OR (container IN ('mp4','mov') AND id IN (SELECT file_id FROM streams WHERE kind = 'video' AND codec = 'hevc')));
`,
	// 7: the library never loses or forgets anything.
	`
-- A library folder whose drive is not there, does not answer or cannot be
-- read is "away": its films stay in the lists, and what is known of them
-- stays as it was. away_since is 0 while the folder can be read.
ALTER TABLE libraries ADD COLUMN away_since INTEGER NOT NULL DEFAULT 0;
ALTER TABLE libraries ADD COLUMN away_why TEXT NOT NULL DEFAULT '';
-- Windows: the serial number of the drive the folder is on, by which the
-- drive is found again when it comes back under another letter.
ALTER TABLE libraries ADD COLUMN drive_serial TEXT NOT NULL DEFAULT '';

-- away: the folder this file is in could not be read when it was last
-- looked for. That is not the same as missing, which says that its folder
-- was read and the file was not in it.
ALTER TABLE files ADD COLUMN away INTEGER NOT NULL DEFAULT 0;
CREATE INDEX files_away ON files(library_id) WHERE away = 1;
-- The size and date the file had when its fingerprint was taken. If they
-- are not those of the file now, it has to be taken again. (No row has them
-- yet, so every fingerprint is taken again once: the first versions took
-- none, and later ones kept the old one of a file that had changed.)
ALTER TABLE files ADD COLUMN print_size INTEGER NOT NULL DEFAULT -1;
ALTER TABLE files ADD COLUMN print_mtime INTEGER NOT NULL DEFAULT -1;
-- A file that could not be inspected is tried again: how often it has been,
-- when the next time is, and which version of the program tried last.
-- (Those that earlier versions gave up on have 0 here: they are due.)
ALTER TABLE files ADD COLUMN tries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN retry_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN tried_by TEXT NOT NULL DEFAULT '';

-- Whether a film, an episode or a show can be played: 0 = none of its files
-- is there any more, 1 = yes, 2 = not now, all its files are away.
ALTER TABLE items ADD COLUMN presence INTEGER NOT NULL DEFAULT 0;
UPDATE items SET presence = 1 WHERE EXISTS (
  SELECT 1 FROM versions v JOIN files f ON f.version_id = v.id WHERE v.item_id = items.id AND f.missing = 0);
UPDATE items SET presence = 1 WHERE kind = 'show' AND id IN (SELECT show_id FROM items WHERE kind = 'episode' AND presence = 1);

-- Each list of shows says how many episodes they have. The files that are
-- still to be inspected (also because they have changed since), and those
-- that could not be read, are counted for the first screen.
CREATE INDEX items_episodes ON items(show_id, presence) WHERE kind = 'episode';
DROP INDEX files_pending;
CREATE INDEX files_pending ON files(library_id) WHERE probed = 0 OR probed_size <> size OR probed_mtime <> mtime;
CREATE INDEX files_unreadable ON files(library_id) WHERE probed = 2;

-- What is known of one item is looked up when its files move to another.
CREATE INDEX progress_item ON progress(item_id);
CREATE INDEX track_memory_scope ON track_memory(scope_id);

-- Info files that held nothing useful (many downloads come with one), so
-- that they are not read again at every look.
CREATE TABLE dull_infos (
  library_id TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  rel_path TEXT NOT NULL,
  size INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  PRIMARY KEY (library_id, rel_path)
) WITHOUT ROWID;

-- What was watched of films that have left the library: their folder was
-- taken out of it, or another film was put in their place. Should such a
-- file come back, it is known by its content, or by where it was.
CREATE TABLE kept_marks (
  id INTEGER PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  folder TEXT NOT NULL,        -- the library folder it was in
  rel_path TEXT NOT NULL,
  size INTEGER NOT NULL,
  fingerprint TEXT NOT NULL DEFAULT '',
  position_ms INTEGER NOT NULL,
  duration_ms INTEGER NOT NULL,
  played INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  kept_at INTEGER NOT NULL
);
CREATE INDEX kept_marks_user ON kept_marks(user_id);
`,
	// 8: the people of a household and their devices. A device is listed
	// under a name made from how its browser describes itself, which was
	// kept from the start; this is the name its person gave it instead, ''
	// for none.
	`
ALTER TABLE sessions ADD COLUMN given_name TEXT NOT NULL DEFAULT '';
`,
}

// SchemaVersion is the version this build expects.
func SchemaVersion() int { return len(migrations) }

// Open opens (creating if needed) the database in dataDir and brings its
// schema up to date, backing the file up first when an upgrade is needed.
// A database that is damaged, or empty while there are copies of it, is
// put aside first and the newest good copy used (see copies.go).
func Open(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("the folder in which Local Media keeps its own files cannot be opened: %w", err)
	}
	path := filepath.Join(dataDir, FileName)
	note, err := mend(dataDir, path, time.Now())
	if err != nil {
		return nil, err
	}
	// WAL lets readers carry on while one writer writes. Every transaction
	// takes the write lock at its start (_txlock=immediate) and waits its
	// turn (busy_timeout), so two writers queue instead of failing.
	d, err := sql.Open("sqlite", address(path,
		"_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(30000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"))
	if err != nil {
		return nil, err
	}
	// A few connections: a long scan no longer makes every page wait.
	d.SetMaxOpenConns(4)
	d.SetMaxIdleConns(4)
	if err = migrate(d, dataDir); err == nil && note != nil {
		err = note.keep(d)
	}
	if err != nil {
		d.Close()
		return nil, plainly(path, err)
	}
	return d, nil
}

// theFile is what the database is called in what people read.
const theFile = "the file that holds the accounts, the list of your films and what has been watched"

// plainly says what keeps the program from starting so that its owner can
// do something about it. They see it in a window, after "Local Media could
// not start:".
func plainly(path string, err error) error {
	var text string
	switch Cause(err) {
	case Damaged:
		return fmt.Errorf("%s is damaged, and there is no good copy of it.\n\nIt is %s\n\nIt has not been changed. If you move it somewhere else, Local Media starts as if it were new: your films are not touched, but the accounts and what has been watched have to start over. (%w)", theFile, path, err)
	case Full:
		text = "the disk that Local Media keeps its own files on is full. Make some room on it, then start Local Media again."
	case ReadOnly:
		text = "Local Media may not write to its own folder. The folder, or the disk it is on, may be protected against writing."
	case Busy:
		text = "another program is using " + theFile + ". If Local Media was closed just now, wait a moment and start it again. Otherwise restart the PC."
	case Failing:
		text = "the disk that Local Media keeps its own files on reports a fault."
	default:
		return err
	}
	return fmt.Errorf("%s\n\nThe file is %s\n\n(%w)", text, path, err)
}

func migrate(d *sql.DB, dataDir string) error {
	var have int
	if err := d.QueryRow(`PRAGMA user_version`).Scan(&have); err != nil {
		return err
	}
	want := len(migrations)
	if have > want {
		return fmt.Errorf("%s was last used by a newer version of Local Media, and this version cannot read it. Nothing was changed: install the newest version again, and everything is as it was. (It has layout %d, this version knows %d.)", theFile, have, want)
	}
	if have == want {
		return nil
	}
	if have > 0 && dataDir != "" { // "" is for a copy: what it was made from is still there
		if _, err := Backup(d, dataDir, have); err != nil {
			return fmt.Errorf("this version has to change %s, and makes a copy of it before it does. That copy could not be made, so nothing was changed: %w", theFile, err)
		}
	}
	for v := have; v < want; v++ {
		tx, err := d.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("this version could not bring %s up to date. It is as it was before, and the version you had still works with it. (step %d: %w)", theFile, v+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
