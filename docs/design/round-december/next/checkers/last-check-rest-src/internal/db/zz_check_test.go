package db

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"testing"
	"time"
)

func since(t *testing.T, q string) (dir, copied string) {
	t.Helper()
	dir, copied = updated(t)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(q); err != nil {
		t.Fatal(err)
	}
	d.Close()
	return dir, copied
}

const show = `SELECT user_id||':'||item_id||':'||position_ms||':'||played||':'||updated_at FROM progress ORDER BY item_id, user_id`

// one film with two copies became two; one of the two kept its id
func TestZSplitKeepsId(t *testing.T) {
	dir, copied := since(t, `
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm8','l1','movie','Quiet Harbour UHD','quiet harbour uhd',2011,990);
	UPDATE versions SET item_id='nm8' WHERE id='v3';
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u1','m2',5900000,6000000,1,998),('u1','nm8',60000,6000000,0,900);
	`)
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	_, d := layout(t, filepath.Join(dir, FileName))
	t.Log(lines(t, d, show))
}

// two films became one, in a folder added again
func TestZMerged(t *testing.T) {
	dir, copied := since(t, `
	DELETE FROM libraries WHERE id='l1';
	INSERT INTO libraries(id,name,path,created_at) VALUES('n1','Films','D:\Films',990);
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm1','n1','movie','Amélie','amelie',2001,990);
	INSERT INTO versions VALUES('nv1','nm1',''),('nv3','nm1','');
	INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('nf1','nv1','n1','Amélie (2001)/Amélie (2001).mkv',7000,90),('nf3','nv3','n1','Gone Away (1990).mkv',7001,90);
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u1','nm1',5000000,7300000,0,995),('u2','nm1',4000000,7300000,0,996);
	INSERT INTO track_memory(user_id,scope_id,audio_lang,updated_at) VALUES('u2','nm1','nor',997);
	`)
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	_, d := layout(t, filepath.Join(dir, FileName))
	t.Log(lines(t, d, show))
	t.Log(lines(t, d, `SELECT user_id||':'||scope_id||':'||audio_lang||':'||updated_at FROM track_memory`))
}

// a film with a copy in each of two folders; its home folder is taken out
func TestZRehomed(t *testing.T) {
	dir, copied := updated(t)
	c, err := once(copied, "mode=rw&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	life := `INSERT INTO versions VALUES('v9','m1','');INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('f9','v9','l2','Amélie (2001).mkv',7000,90);`
	if _, err := c.Exec(life); err != nil {
		t.Fatal(err)
	}
	c.Close()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(life + `UPDATE items SET library_id='l2' WHERE id='m1'; DELETE FROM libraries WHERE id='l1'; UPDATE progress SET position_ms=5000000 WHERE item_id='m1' AND user_id='u1'`); err != nil {
		t.Fatal(err)
	}
	t.Log("before:", lines(t, d, show))
	d.Close()
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	_, d = layout(t, filepath.Join(dir, FileName))
	t.Log("after: ", lines(t, d, show))
	t.Log(lines(t, d, `SELECT id||':'||library_id||':'||rel_path FROM files`))
}

// Random households.
func TestZRandom(t *testing.T) {
	fails := 0
	for seed := int64(1); seed <= 400 && fails < 6; seed++ {
		r := rand.New(rand.NewSource(seed))
		dir := t.TempDir()
		d, err := once(filepath.Join(dir, FileName), "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range migrations[:6] {
			d.Exec(step)
		}
		ex := func(q string, a ...any) {
			t.Helper()
			if _, err := d.Exec(q, a...); err != nil {
				t.Fatalf("seed %d: %s %v: %v", seed, q, a, err)
			}
		}
		ex(`PRAGMA user_version=6`)
		for i := 1; i <= 3; i++ {
			ex(`INSERT INTO users VALUES(?,?,?,?,1)`, fmt.Sprint("u", i), fmt.Sprint("name", i), "h", map[bool]string{true: "owner", false: "member"}[i == 1])
		}
		clock, ids := 1000, 0
		nid := func(p string) string { ids++; return fmt.Sprint(p, ids) }
		// a folder with films; each film has one or two copies
		fill := func(lib string) {
			for i := 0; i < 4; i++ {
				if r.Intn(4) == 0 {
					continue
				}
				it := nid("i")
				ex(`INSERT INTO items(id,library_id,kind,title,sort_title,created_at) VALUES(?,?,'movie',?,'x',1)`, it, lib, fmt.Sprint("film", i))
				for c := 0; c < 1+r.Intn(2); c++ {
					v := nid("v")
					ex(`INSERT INTO versions VALUES(?,?,'')`, v, it)
					ex(`INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES(?,?,?,?,1,1)`, nid("f"), v, lib, fmt.Sprintf("film%d-%d.mkv", i, c))
				}
			}
		}
		watch := func(n int) {
			for ; n > 0; n-- {
				clock++
				ex(`INSERT OR REPLACE INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at)
				  SELECT u.id, i.id, ?, 9, 0, ? FROM users u, items i ORDER BY random() LIMIT 1`, clock, clock)
			}
		}
		paths := []string{"P1", "P2", "P3", "P4", "P5"}
		for i := 0; i < 3; i++ {
			l := nid("l")
			ex(`INSERT INTO libraries(id,name,path,created_at) VALUES(?,?,?,1)`, l, l, paths[i])
			fill(l)
		}
		watch(6)
		copied, err := Backup(d, dir, 6)
		if err != nil {
			t.Fatal(err)
		}
		d.Close()
		if d, err = Open(dir); err != nil {
			t.Fatal(err)
		}
		for n := r.Intn(8); n > 0; n-- {
			var l string
			d.QueryRow(`SELECT id FROM libraries ORDER BY random() LIMIT 1`).Scan(&l)
			switch r.Intn(5) {
			case 0: // taken out
				ex(`DELETE FROM libraries WHERE id=?`, l)
			case 1, 2: // added
				var p string
				p = paths[r.Intn(5)]
				var n int
				d.QueryRow(`SELECT count(*) FROM libraries WHERE path=?`, p).Scan(&n)
				if n == 0 {
					l = nid("l")
					ex(`INSERT INTO libraries(id,name,path,created_at) VALUES(?,?,?,1)`, l, l, p)
					fill(l)
				}
			case 3: // moved, or two have changed places
				p := paths[r.Intn(5)]
				var o, was string
				d.QueryRow(`SELECT path FROM libraries WHERE id=?`, l).Scan(&was)
				d.QueryRow(`SELECT id FROM libraries WHERE path=?`, p).Scan(&o)
				if o != "" && o != l {
					ex(`UPDATE libraries SET path='x' WHERE id=?`, o)
				}
				ex(`UPDATE libraries SET path=? WHERE id=?`, p, l)
				if o != "" && o != l {
					ex(`UPDATE libraries SET path=? WHERE id=?`, was, o)
				}
			case 4:
				watch(3)
			}
		}
		watch(3)
		folders := lines(t, d, `SELECT path FROM libraries ORDER BY path`)
		// what is known of each file of each person now
		type key struct{ user, folder, rel string }
		read := func() (map[key]int64, map[string]bool) {
			m, files := map[key]int64{}, map[string]bool{}
			rows, err := d.Query(`SELECT u.id, l.path, f.rel_path, coalesce((SELECT updated_at FROM progress p WHERE p.user_id=u.id AND p.item_id=v.item_id),0)
			 FROM users u, files f JOIN versions v ON v.id=f.version_id JOIN libraries l ON l.id=f.library_id`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var k key
				var at int64
				rows.Scan(&k.user, &k.folder, &k.rel, &at)
				m[k] = at
				files[k.folder+"/"+k.rel] = true
			}
			rows.Close()
			return m, files
		}
		now, _ := read()
		d.Close()
		if _, err := GoBack(dir, copied); err != nil {
			t.Errorf("seed %d: %v", seed, err)
			fails++
			continue
		}
		if d, err = once(filepath.Join(dir, FileName), "mode=ro"); err != nil {
			t.Fatal(err)
		}
		if got := lines(t, d, `SELECT path FROM libraries ORDER BY path`); got != folders {
			t.Errorf("seed %d: folders %s, want %s", seed, got, folders)
			fails++
		}
		after, _ := read()
		for k, at := range after {
			was, both := now[k]
			if both && was > at {
				t.Errorf("seed %d: %v: newest place %d, after going back %d", seed, k, was, at)
				fails++
			}
			if both && was == 0 && at > 0 {
				t.Logf("seed %d: %v has a place that it had not (%d)", seed, k, at)
			}
		}
		if n := lines(t, d, `SELECT count(*) FROM pragma_foreign_key_check`); n != "0" {
			t.Errorf("seed %d: strays %s", seed, n)
		}
		d.Close()
	}
}

// In a folder that was added again: one copy watched to the end, the other opened a minute later.
func TestZWatchedLost(t *testing.T) {
	dir, copied := since(t, `
	DELETE FROM libraries WHERE id='l1';
	INSERT INTO libraries(id,name,path,created_at) VALUES('n1','Films','D:\Films',990);
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm2','n1','movie','Quiet Harbour','quiet harbour',2011,990),('nm8','n1','movie','Quiet Harbour UHD','quiet harbour uhd',2011,990);
	INSERT INTO versions VALUES('nv2','nm2',''),('nv8','nm8','');
	INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('nf2','nv2','n1','Quiet Harbour (2011)/Quiet Harbour (2011) - 1080p.mkv',8000,90),('nf8','nv8','n1','Quiet Harbour (2011)/Quiet Harbour (2011) - 2160p.mkv',9000,90);
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u1','nm2',0,6000000,1,997),('u1','nm8',120000,6000000,0,998);
	`)
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	_, d := layout(t, filepath.Join(dir, FileName))
	t.Log(lines(t, d, show))
}

// The folder is added again under another spelling, or as the two folders in it.
func TestZOtherSpelling(t *testing.T) {
	for _, p := range []string{`D:\films`, `D:\Films\`} {
		dir, copied := since(t, `
	DELETE FROM libraries WHERE id='l1';
	INSERT INTO libraries(id,name,path,created_at) VALUES('n1','Films','`+p+`',990);
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm1','n1','movie','Amélie','amelie',2001,990);
	INSERT INTO versions VALUES('nv1','nm1','');
	INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('nf1','nv1','n1','Amélie (2001)/Amélie (2001).mkv',7000,90);
	INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES('u1','nm1',5000000,7300000,0,995);
	`)
		if _, err := GoBack(dir, copied); err != nil {
			t.Fatal(err)
		}
		_, d := layout(t, filepath.Join(dir, FileName))
		t.Log(p, "|", lines(t, d, `SELECT id||':'||path FROM libraries`), "|", lines(t, d, `SELECT count(*) FROM progress WHERE item_id LIKE 'm%'`))
	}
}

// Folder known to both, item known to both, but its place taken back since: is it resurrected?
func TestZTakenBack(t *testing.T) {
	dir, copied := since(t, `
	DELETE FROM libraries WHERE id='l1';
	INSERT INTO libraries(id,name,path,created_at) VALUES('n1','Films','D:\Films',990);
	INSERT INTO items(id,library_id,kind,title,sort_title,year,created_at) VALUES('nm1','n1','movie','Amélie','amelie',2001,990);
	INSERT INTO versions VALUES('nv1','nm1','');
	INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) VALUES('nf1','nv1','n1','Amélie (2001)/Amélie (2001).mkv',7000,90);
	`)
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	_, d := layout(t, filepath.Join(dir, FileName))
	t.Log("nobody has a place in m1 now, before the update two had; after going back:", lines(t, d, `SELECT user_id||':'||position_ms||':'||played FROM progress WHERE item_id='m1'`))
}

func TestZLarge(t *testing.T) {
	dir := t.TempDir()
	d, err := once(filepath.Join(dir, FileName), "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range migrations[:6] {
		d.Exec(step)
	}
	fill := func(l, p string) string {
		return fmt.Sprintf(`INSERT INTO libraries(id,name,path,created_at) VALUES('%[1]s','x','D:\Films',1);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<50000) INSERT INTO items(id,library_id,kind,title,sort_title,created_at) SELECT '%[2]si'||i,'%[1]s','movie','f','f',1 FROM n;
		INSERT INTO versions SELECT '%[2]sv'||id, id, '' FROM items WHERE library_id='%[1]s';
		INSERT INTO files(id,version_id,library_id,rel_path,size,mtime) SELECT '%[2]sf'||id, '%[2]sv'||id, '%[1]s', substr(id,2)||'/a film with a name.mkv', 1, 1 FROM items WHERE library_id='%[1]s';
		INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) SELECT u.id, i.id, 100000, 9000000, 0, 5 FROM users u, items i WHERE i.library_id='%[1]s' AND abs(random())%%10=0;`, l, p)
	}
	if _, err := d.Exec(`PRAGMA user_version=6; INSERT INTO users VALUES('u1','ada','h','owner',1),('u2','bo','h','member',1);` + fill("l1", "a")); err != nil {
		t.Fatal(err)
	}
	copied, err := Backup(d, dir, 6)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if d, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`DELETE FROM libraries WHERE id='l1';` + fill("n1", "b")); err != nil {
		t.Fatal(err)
	}
	t.Log("places now:", lines(t, d, `SELECT count(*) FROM progress`))
	d.Close()
	was := between
	defer func() { between = was }()
	from := time.Now()
	between = func(step string) { t.Log(step, time.Since(from).Round(time.Millisecond)) }
	if _, err := GoBack(dir, copied); err != nil {
		t.Fatal(err)
	}
	t.Log("done", time.Since(from))
}
