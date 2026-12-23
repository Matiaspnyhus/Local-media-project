package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// updated makes a data folder in which v0.3.1 has been used and then been
// replaced by this version. It returns the copy made before the update.
func updated(t *testing.T) (dir, copied string) {
	t.Helper()
	return updatedIn(t, t.TempDir())
}

func updatedIn(t *testing.T, dir string) (_, copied string) {
	t.Helper()
	d, err := once(filepath.Join(dir, FileName), "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range migrations[:6] {
		if _, err := d.Exec(step); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Exec(`PRAGMA user_version=6;` + lifeWithV031); err != nil {
		t.Fatal(err)
	}
	if copied, err = Backup(d, dir, 6); err != nil {
		t.Fatal(err)
	}
	d.Close()
	return dir, copied
}

// sinceThen is what a household does after the update: a new password for the
// owner, a phone signed out, somebody added and somebody taken out, a folder
// added, one taken out and one that has moved, installing by itself switched
// off, and a good deal of watching.
const sinceThen = `
UPDATE users SET password_hash='$argon2id$new' WHERE id='u1';
UPDATE sessions SET revoked_at=950 WHERE id='s1';
INSERT INTO sessions(id,token_hash,user_id,device_name,given_name,created_at,last_seen_at) VALUES('s4',x'04','u1','Windows PC','The big one',960,970);
INSERT INTO users VALUES('u3','signe','$argon2id$3','member',955);
INSERT INTO sessions(id,token_hash,user_id,device_name,created_at,last_seen_at) VALUES('s5',x'05','u3','iPhone',961,971);
INSERT INTO device_reports(session_id,caps,user_agent,updated_at) VALUES('s4','{"hevc":false}','a PC',960);
INSERT INTO settings VALUES('auto_update','off');
UPDATE settings SET value='2222' WHERE key='link_key';
UPDATE progress SET position_ms=3000000, updated_at=990 WHERE user_id='u1' AND item_id='m1';
INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u3','m2',5,6000000,0,991);
DELETE FROM progress WHERE user_id='u1' AND item_id='m3';
INSERT INTO prefs(user_id,audio_lang,sub_lang,subs) VALUES('u3','en','','off');
INSERT INTO track_memory(user_id,scope_id,audio_lang) VALUES('u1','m2','nor');
INSERT INTO libraries(id,name,path,created_at) VALUES('l3','More','E:\More',980);
UPDATE libraries SET path='F:\Films' WHERE id='l1';
INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES('m9','l3','movie','New Here','new here',981);
INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u1','m9',7,8,0,992);
DELETE FROM users WHERE id='u2';
DELETE FROM libraries WHERE id='l2';
`

// live opens the updated database as the program does, and does with it what
// a household does.
func live(t *testing.T, dir string) {
	t.Helper()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(sinceThen); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

func lines(t *testing.T, d *sql.DB, q string) string {
	t.Helper()
	rows, err := d.Query(q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// doors holds a database against what the household has decided since the
// update: who gets in, with what, and on which device.
func doors(t *testing.T, when string, d *sql.DB) {
	t.Helper()
	for q, want := range map[string]string{
		`SELECT id||':'||name||':'||password_hash||':'||role FROM users ORDER BY id`:         `u1:owner:$argon2id$new:owner u3:signe:$argon2id$3:member`,
		`SELECT id||':'||hex(token_hash) FROM sessions WHERE revoked_at IS NULL ORDER BY id`: `s4:04 s5:05`,
		`SELECT id||':'||revoked_at FROM sessions WHERE revoked_at IS NOT NULL ORDER BY id`:  `s1:950`,
		`SELECT value FROM settings WHERE key='auto_update'`:                                 `off`,
		`SELECT value FROM settings WHERE key='link_key'`:                                    `2222`,
	} {
		if got := lines(t, d, q); got != want {
			t.Errorf("%s: %s\n got %s\nwant %s", when, q, got, want)
		}
	}
}

func layout(t *testing.T, path string) (int, *sql.DB) {
	t.Helper()
	d, err := once(path, "mode=ro&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	var v int
	if err := d.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v, d
}

// The database for the earlier version is one of the earlier layout, with the
// people, passwords, sign-ins, settings, folders and marks of today.
func TestGoingBackKeepsWhatWasDecidedSince(t *testing.T) {
	dir, copied := updated(t)
	live(t, dir)
	kept, err := GoBack(dir, copied)
	if err != nil {
		t.Fatal(err)
	}
	v, d := layout(t, filepath.Join(dir, FileName))
	if v != 6 {
		t.Fatalf("layout %d, and the version before knows only 6", v)
	}
	doors(t, "after going back", d)
	for q, want := range map[string]string{
		// What was watched, on and on; not the film that came since, which
		// the earlier version has yet to find.
		`SELECT user_id||':'||item_id||':'||position_ms FROM progress ORDER BY user_id, item_id`: `u1:m1:3000000 u3:m2:5`,
		`SELECT user_id||':'||scope_id||':'||audio_lang FROM track_memory ORDER BY user_id`:      `u1:m2:nor`,
		`SELECT user_id||':'||subs FROM prefs`:                                                   `u3:off`,
		`SELECT id||':'||path FROM libraries ORDER BY id`:                                        `l1:F:\Films l3:E:\More`,
		`SELECT session_id FROM device_reports`:                                                  `s4`,
		`SELECT id FROM items ORDER BY id`:                                                       `m1 m2 m3 m4`,
		`SELECT item_id FROM item_fts ORDER BY item_id`:                                          `m1 m2 m3 m4`,
		`SELECT count(*) FROM files`:                                                             `5`,
		`SELECT count(*) FROM pragma_foreign_key_check`:                                          `0`,
		`PRAGMA integrity_check`:                                                                 `ok`,
	} {
		if got := lines(t, d, q); got != want {
			t.Errorf("%s\n got %s\nwant %s", q, got, want)
		}
	}
	// All that the newer version knew is kept beside the other copies.
	if v, was := layout(t, kept); v != SchemaVersion() {
		t.Errorf("what is kept has layout %d", v)
	} else {
		doors(t, "in the one that is kept", was)
		if got := lines(t, was, `SELECT item_id FROM progress WHERE item_id='m9'`); got != "m9" {
			t.Error("the kept one has not everything in it")
		}
	}
	for _, left := range []string{".going-back", ".going-back-journal", "-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(filepath.Join(dir, FileName+left)); err == nil {
			t.Errorf("%s is left", FileName+left)
		}
	}
	d.Close()
	// Forward again, as an update later on does it.
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	doors(t, "after updating again", again)
}

// Whenever the power goes, there is one whole database or the other, and both
// let in whom they should. (A folder is copied at each step as it is then.)
func TestAPowerCutWhileGoingBackLeavesAWholeDatabase(t *testing.T) {
	dir, copied := updated(t)
	live(t, dir)
	was := between
	defer func() { between = was }()
	var steps []string
	between = func(step string) {
		steps = append(steps, step)
		cut := t.TempDir()
		if err := os.CopyFS(cut, os.DirFS(dir)); err != nil {
			t.Fatal(err)
		}
		if step == "kept" { // (copying the folder has made two files of the one)
			names, _ := filepath.Glob(filepath.Join(cut, backupDir, "localmedia-schema8-*"))
			if len(names) != 1 {
				t.Fatalf("kept as %v", names)
			}
			os.Remove(names[0])
			if err := os.Link(filepath.Join(cut, FileName), names[0]); err != nil {
				t.Skip("this disk gives a file no second name")
			}
		}
		// The newer program is still the one that starts then.
		d, err := Open(cut)
		if err != nil {
			t.Errorf("the power went when it was %q, and the program does not start: %v", step, err)
			return
		}
		defer d.Close()
		doors(t, "the power went when it was "+step, d)
		TidyGoBack(cut) // as the program does when it starts
		if m, _ := filepath.Glob(filepath.Join(cut, "*going-back*")); len(m) > 0 {
			t.Errorf("the power went when it was %q, and %v stays for good", step, m)
		}
		if m, _ := filepath.Glob(filepath.Join(cut, backupDir, "localmedia-schema8-*")); len(m) > 0 != (step == "exchanged") {
			t.Errorf("the power went when it was %q, and of the newer layout there are the copies %v", step, m)
		}
		if note := lines(t, d, `SELECT key FROM settings WHERE key='`+NoteKey+`'`); note != "" {
			t.Errorf("the power went when it was %q, and the database had to be mended", step)
		}
	}
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	if want := []string{"copied", "in one file", "carried over", "kept", "exchanged"}; !slices.Equal(steps, want) {
		t.Errorf("looked at %q", steps)
	}
}

// When it cannot be done, nothing has been: the database in use is the one it
// was, nothing is left lying about, and the owner reads why.
func TestGoingBackThatFailsChangesNothing(t *testing.T) {
	damage := func(t *testing.T, path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i := 4096; i < len(b); i++ {
			b[i] ^= 0x5a
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		do   func(t *testing.T, dir, copied string)
		says string
	}{
		"the copy is gone":    {func(t *testing.T, dir, copied string) { os.Rename(copied, copied+".moved") }, "not there any more"},
		"the copy is damaged": {func(t *testing.T, dir, copied string) { damage(t, copied) }, "could not be carried over"},
		"the copy holds something else": {func(t *testing.T, dir, copied string) {
			d, _ := once(copied, "mode=rw")
			d.Exec(`DROP TABLE prefs`)
			d.Close()
		}, "could not be carried over"},
		"somebody else holds the database": {func(t *testing.T, dir, copied string) {
			d, err := once(filepath.Join(dir, FileName), "mode=rw&_pragma=journal_mode(WAL)")
			if err != nil {
				t.Fatal(err)
			}
			rows, err := d.Query(`SELECT id FROM users`)
			if err != nil {
				t.Fatal(err)
			}
			rows.Next()
			t.Cleanup(func() { rows.Close(); d.Close() })
		}, "another program is using"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, copied := updated(t)
			live(t, dir)
			c.do(t, dir, copied)
			kept, err := GoBack(dir, copied)
			if err == nil || kept != "" || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("kept %q, error %v", kept, err)
			}
			v, d := layout(t, filepath.Join(dir, FileName))
			if v != SchemaVersion() {
				t.Fatalf("layout %d", v)
			}
			doors(t, "after a failure", d)
			if m, _ := filepath.Glob(filepath.Join(dir, "*going-back*")); len(m) > 0 {
				t.Errorf("left: %v", m)
			}
			if m, _ := filepath.Glob(filepath.Join(dir, backupDir, "localmedia-schema8-*")); len(m) > 0 {
				t.Errorf("left: %v", m)
			}
		})
	}
}

// If the program's own files cannot be exchanged, the database that was
// replaced comes back as it was.
func TestComingBackAfterGoingBack(t *testing.T) {
	dir, copied := updated(t)
	live(t, dir)
	kept, err := GoBack(dir, copied)
	if err != nil {
		t.Fatal(err)
	}
	if err := ComeBack(dir, kept); err != nil {
		t.Fatal(err)
	}
	v, d := layout(t, filepath.Join(dir, FileName))
	if v != SchemaVersion() || lines(t, d, `SELECT position_ms FROM progress WHERE item_id='m9'`) != "7" {
		t.Fatalf("layout %d, or not everything is there", v)
	}
	doors(t, "after coming back", d)
}

// A folder was taken out and added again since the update, so it and all the
// films in it have other ids. They are the same folder and the same films to
// anybody who watches them. The film that had been watched on is where it was
// left, and the ones that had not are where they were before the update. Two
// copies that are two films now were one before: the place reached last counts.
func TestGoingBackWithAFolderThatWasAddedAgain(t *testing.T) {
	dir, copied := updated(t)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`
	DELETE FROM libraries WHERE id='l1';
	INSERT INTO libraries(id,name,path,created_at) VALUES('n1','Films','D:\Films',990);
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm1','n1','movie','Amélie','amelie',2001,990),('nm3','n1','movie','Gone Away','gone away',1990,990),('nm9','n1','movie','New Here','new here',2020,990),('nm2','n1','movie','Quiet Harbour','quiet harbour',2011,990),('nm8','n1','movie','Quiet Harbour UHD','quiet harbour uhd',2011,990);
	INSERT INTO versions VALUES('nv1','nm1',''),('nv3','nm3',''),('nv9','nm9',''),('nv2','nm2',''),('nv8','nm8','');
	INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('nf1','nv1','n1','Amélie (2001)/Amélie (2001).mkv',7000,90),('nf3','nv3','n1','Gone Away (1990).mkv',7001,90),('nf9','nv9','n1','New Here (2020).mkv',7009,90),('nf2','nv2','n1','Quiet Harbour (2011)/Quiet Harbour (2011) - 1080p.mkv',8000,90),('nf8','nv8','n1','Quiet Harbour (2011)/Quiet Harbour (2011) - 2160p.mkv',9000,90);
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u1','nm1',5000000,7300000,0,995),('u1','nm9',7,8,0,996),('u1','nm2',3000000,6000000,0,998),('u1','nm8',2000000,6000000,0,997);
	`); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	_, d = layout(t, filepath.Join(dir, FileName))
	for q, want := range map[string]string{
		`SELECT user_id||':'||item_id||':'||position_ms||':'||played FROM progress WHERE item_id LIKE 'm%' ORDER BY item_id, user_id`: `u1:m1:5000000:0 u2:m1:0:1 u1:m2:3000000:0 u1:m3:1000000:0`,
		`SELECT id||':'||path FROM libraries ORDER BY id`:  `l1:D:\Films l2:/srv/TV é #1`,
		`SELECT count(*) FROM files WHERE library_id='l1'`: `5`,
		`SELECT count(*) FROM pragma_foreign_key_check`:    `0`,
	} {
		if got := lines(t, d, q); got != want {
			t.Errorf("%s\n got %s\nwant %s", q, got, want)
		}
	}
}

// Two copies of a film that are two films now were one before the update. It
// is watched if either is, and at the place reached last.
func TestGoingBackToOneFilmFromTwo(t *testing.T) {
	const again = `
	DELETE FROM libraries WHERE id='l1';
	INSERT INTO libraries(id,name,path,created_at) VALUES('n1','Films','D:\Films',990);
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm2','n1','movie','Quiet Harbour','quiet harbour',2011,990),('nm8','n1','movie','Quiet Harbour UHD','quiet harbour uhd',2011,990);
	INSERT INTO versions VALUES('nv2','nm2',''),('nv8','nm8','');
	INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('nf2','nv2','n1','Quiet Harbour (2011)/Quiet Harbour (2011) - 1080p.mkv',8000,90),('nf8','nv8','n1','Quiet Harbour (2011)/Quiet Harbour (2011) - 2160p.mkv',9000,90);
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES`
	const apart = `
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm8','l1','movie','Quiet Harbour UHD','quiet harbour uhd',2011,990);
	UPDATE versions SET item_id='nm8' WHERE id='v3';
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES`
	for name, c := range map[string]struct{ life, want string }{
		"the folder was added again, and the other copy was opened after this one had been watched": {
			again + `('u1','nm2',0,6000000,1,997),('u1','nm8',120000,6000000,0,998)`, `u1:m2:120000:1:998`},
		"one of them kept its number, and was watched last": {
			apart + `('u1','m2',5900000,6000000,1,998),('u1','nm8',60000,6000000,0,900)`, `u1:m2:5900000:1:998`},
		"one of them kept its number, and the other was watched last": {
			apart + `('u1','m2',60000,6000000,0,900),('u1','nm8',5900000,6000000,1,998)`, `u1:m2:5900000:1:998`},
	} {
		t.Run(name, func(t *testing.T) {
			dir, copied := updated(t)
			d, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			d.Exec(`DELETE FROM progress WHERE item_id='m2'`)
			if _, err := d.Exec(c.life); err != nil {
				t.Fatal(err)
			}
			d.Close()
			if _, err := GoBack(dir, copied); err != nil {
				t.Fatal(err)
			}
			_, d = layout(t, filepath.Join(dir, FileName))
			if got := lines(t, d, `SELECT user_id||':'||item_id||':'||position_ms||':'||played||':'||updated_at FROM progress WHERE item_id='m2'`); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// v0.3.1 keeps its database outside a data folder that has a # in its path,
// and there it would find the one from before the update: with the old
// password, and the lost phone signed in. So there is no going back to it from
// there, and nothing is changed.
func TestThereIsNoGoingBackFromAFolderWithASign(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "C# work")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	dir, copied := updatedIn(t, folder)
	live(t, dir)
	if kept, err := GoBack(dir, copied); err == nil || kept != "" || !strings.Contains(err.Error(), "with a # in its name") {
		t.Fatalf("kept %q, error %v", kept, err)
	}
	v, d := layout(t, filepath.Join(dir, FileName))
	if v != SchemaVersion() {
		t.Errorf("layout %d", v)
	}
	doors(t, "after it was refused", d)
}
