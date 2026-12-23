package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// contents reads everything in the given tables: one line per row, with
// the columns named, so that two states of a database can be compared.
// Without tables given, it finds out which there are, and their columns.
func contents(t *testing.T, d *sql.DB, tables map[string][]string) (map[string][]string, map[string][]string) {
	t.Helper()
	if tables == nil {
		tables = map[string][]string{}
		rows, err := d.Query(`SELECT m.name, c.name FROM sqlite_schema m JOIN pragma_table_info(m.name) c
			WHERE m.type='table' AND m.name NOT LIKE 'sqlite%' AND m.name NOT LIKE 'item_fts_%' ORDER BY m.name, c.cid`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var table, column string
			if err := rows.Scan(&table, &column); err != nil {
				t.Fatal(err)
			}
			tables[table] = append(tables[table], column)
		}
		rows.Close()
	}
	out := map[string][]string{}
	for table, columns := range tables {
		out[table] = []string{}
		rows, err := d.Query(`SELECT ` + strings.Join(columns, ",") + ` FROM ` + table)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			into := make([]any, len(columns))
			for i := range values {
				into[i] = &values[i]
			}
			if err := rows.Scan(into...); err != nil {
				t.Fatal(err)
			}
			line := ""
			for i, c := range columns {
				line += fmt.Sprintf("%s=%v ", c, values[i])
			}
			out[table] = append(out[table], line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		slices.Sort(out[table])
	}
	return out, tables
}

// lifeWithV031 fills a database of the layout that v0.3.0 and v0.3.1 have
// with what a household leaves in it: every table, every kind of row.
const lifeWithV031 = `
INSERT INTO settings VALUES('tmdb_lookups','on'),('link_key','0011'),('update_last','{"to":"v0.3.1"}');
INSERT INTO users VALUES('u1','owner','$argon2id$1','owner',100),('u2','bo','$argon2id$2','member',200);
INSERT INTO sessions(id,token_hash,user_id,device_name,created_at,last_seen_at,revoked_at) VALUES
  ('s1',x'01','u1','Windows PC',100,900,NULL),('s2',x'02','u2','iPhone',200,901,NULL),('s3',x'03','u2','iPad',200,300,400);
INSERT INTO libraries(id,name,path,created_at) VALUES('l1','Films','D:\Films',100),('l2','TV','/srv/TV é #1',101);
INSERT INTO items(id,library_id,parent_id,kind,title,sort_title,created_at,year,season_number,episode_number,episode_end,overview,name_source,match_key,tmdb_id,lookup_state,lookup_at,poster,show_id) VALUES
  ('m1','l1',NULL,'movie','Amélie','amelie',100,2001,NULL,NULL,NULL,'A shy waitress.','lookup','amelie/2001',194,2,500,'194.jpg',NULL),
  ('m2','l1',NULL,'movie','Quiet Harbour','quiet harbour',100,2011,NULL,NULL,NULL,'','file','quietharbour/2011',0,3,501,'local:Quiet Harbour (2011)/poster.jpg',NULL),
  ('m3','l1',NULL,'movie','Gone Away','gone away',100,1990,NULL,NULL,NULL,'','file','goneaway/1990',0,0,0,'',NULL),
  ('m4','l1',NULL,'video','Birthday','birthday',100,0,NULL,NULL,NULL,'','file','',0,0,0,'',NULL),
  ('w1','l2',NULL,'show','Good Show','good show',100,2005,NULL,NULL,NULL,'','nfo','goodshow/2005',77,2,500,'77.jpg',NULL),
  ('w1s1','l2','w1','season','Season 1','season 1',100,0,1,NULL,NULL,'','file','',0,0,0,'','w1'),
  ('w1e1','l2','w1s1','episode','Pilot','pilot',100,0,1,1,2,'','file','',0,0,0,'','w1'),
  ('w1e3','l2','w1s1','episode','Third','third',100,0,1,3,NULL,'','file','',0,0,0,'','w1'),
  ('w2','l2',NULL,'show','Lost Show','lost show',100,0,NULL,NULL,NULL,'','file','lostshow/0',0,0,0,'',NULL),
  ('w2s1','l2','w2','season','Season 1','season 1',100,0,1,NULL,NULL,'','file','',0,0,0,'','w2'),
  ('w2e1','l2','w2s1','episode','Episode 1','episode 1',100,0,1,1,NULL,'','file','',0,0,0,'','w2');
INSERT INTO item_fts(item_id,title) VALUES('m1','Amélie'),('m2','Quiet Harbour'),('m3','Gone Away'),('m4','Birthday'),('w1','Good Show'),('w2','Lost Show');
INSERT INTO versions VALUES('v1','m1',''),('v2','m2','1080p'),('v3','m2','2160p'),('v4','m3',''),('v5','m4',''),('v6','w1e1',''),('v7','w1e3',''),('v8','w2e1','');
INSERT INTO files(id,version_id,library_id,part_index,rel_path,size,mtime,missing,probed,probed_size,probed_mtime,duration_ms,container,bit_rate,fingerprint) VALUES
  ('f1','v1','l1',0,'Amélie (2001)/Amélie (2001).mkv',7000,90,0,1,7000,90,7300000,'matroska',9000,'aa'),
  ('f2','v2','l1',0,'Quiet Harbour (2011)/Quiet Harbour (2011) - 1080p.mkv',8000,90,1,1,8000,90,6000000,'matroska',9000,'bb'),
  ('f3','v3','l1',0,'Quiet Harbour (2011)/Quiet Harbour (2011) - 2160p.mkv',9000,90,0,2,9000,90,0,'',0,'cc'),
  ('f4','v4','l1',0,'Gone Away (1990).mkv',7001,90,1,1,7001,90,5000000,'mp4',9000,''),
  ('f5','v5','l1',0,'Birthday.mov',7002,90,0,0,0,0,0,'',0,''),
  ('f6','v6','l2',0,'Good Show/S01E01-02.mkv',7003,90,0,1,7003,90,1200000,'matroska',9000,'dd'),
  ('f7','v7','l2',0,'Good Show/S01E03.mkv',7004,90,0,1,-1,90,1200000,'mp4',9000,'ee'),
  ('f8','v8','l2',0,'Lost Show/S01E01.mkv',7005,90,1,1,7005,90,1200000,'matroska',9000,'ff');
INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES
  ('u1','m1',2400000,7300000,0,800),('u2','m1',0,7300000,1,801),('u1','m3',1000000,5000000,0,802),('u2','w1e1',0,1200000,1,803),('u2','w1e3',1400,1200000,0,804),('u1','w2e1',0,1200000,1,805);
INSERT INTO streams(file_id,idx,kind,codec,profile,level,width,height,pix_fmt,bit_depth,channels,language,title,is_default,codec_tag) VALUES
  ('f1',0,'video','h264','High',41,1920,1080,'yuv420p',8,0,'','',1,'avc1'),('f1',1,'audio','ac3','',0,0,0,'',0,6,'fre','Original',1,''),('f1',2,'subtitle','subrip','',0,0,0,'',0,0,'eng','',0,'');
INSERT INTO sidecars(id,file_id,rel_path,format,language,is_forced) VALUES('c1','f1','Amélie (2001)/Amélie (2001).en.srt','srt','eng',0);
INSERT INTO prefs(user_id,audio_lang,sub_lang,subs) VALUES('u2','original','en','always');
INSERT INTO track_memory(user_id,scope_id,audio_lang,sub_lang,subs_on,updated_at,audio_index,audio_kind,sub_key,sub_kind) VALUES
  ('u2','m1','fre','eng',1,800,1,'main','file-c1','full'),('u2','w1','eng','',0,801,1,'main','','off');
INSERT INTO cuts VALUES('f1','7000-90',x'0102');
INSERT INTO device_reports(session_id,caps,user_agent,updated_at) VALUES('s2','{"hevc":true}','a phone',900);
`

// Whatever the two released versions have stored is there after the
// upgrade, to the letter; and what is new is filled in from it.
func TestTheUpgradeFromTheReleasedVersionsLosesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	d, err := once(path, "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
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
	before, tables := contents(t, d, nil)
	for table, rows := range before {
		if len(rows) == 0 {
			t.Errorf("nothing in %s, so this test says nothing about it", table)
		}
	}
	d.Close()

	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	after, _ := contents(t, d, tables)
	for table, rows := range before {
		if !slices.Equal(rows, after[table]) {
			t.Errorf("%s was\n%s\nand is\n%s", table, strings.Join(rows, "\n"), strings.Join(after[table], "\n"))
		}
	}
	var said string
	if err := d.QueryRow(`PRAGMA integrity_check`).Scan(&said); err != nil || said != "ok" {
		t.Error(said, err)
	}
	if d.QueryRow(`PRAGMA foreign_key_check`).Scan(&said); said != "ok" {
		t.Errorf("a row of %s points to nothing", said)
	}
	for id, want := range map[string]int{"m1": 1, "m2": 1, "m3": 0, "m4": 1, "w1": 1, "w1e1": 1, "w1e3": 1, "w2": 0, "w2e1": 0} {
		var got int
		if err := d.QueryRow(`SELECT presence FROM items WHERE id=?`, id).Scan(&got); err != nil || got != want {
			t.Errorf("presence of %s is %d, want %d (%v)", id, got, want, err)
		}
	}
	// Nothing is taken to be away, and every file that could not be
	// inspected and every fingerprint is due once more.
	for q, want := range map[string]int{
		`SELECT count(*) FROM libraries WHERE away_since<>0 OR away_why<>'' OR drive_serial<>''`: 0,
		`SELECT count(*) FROM files WHERE away<>0 OR tries<>0 OR retry_at<>0 OR tried_by<>''`:    0,
		`SELECT count(*) FROM files WHERE print_size=size`:                                       0,
		`SELECT count(*) FROM kept_marks`:                                                        0,
	} {
		var n int
		if err := d.QueryRow(q).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d, want %d (%v)", q, n, want, err)
		}
	}
	// The copy that was made before it is the database as it was.
	copies, _ := filepath.Glob(filepath.Join(dir, "backups", "localmedia-schema6-*.db"))
	if len(copies) != 1 {
		t.Fatalf("copies: %v", copies)
	}
	b, err := once(copies[0], "mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	kept, _ := contents(t, b, tables)
	for table, rows := range before {
		if !slices.Equal(rows, kept[table]) {
			t.Errorf("the copy made before the upgrade differs in %s", table)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "backups", "daily")); err == nil {
		t.Error("the upgrade has made one of the daily copies")
	}
}
