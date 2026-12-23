package library

import "testing"

func chkDump(t *testing.T, h *house, when string) {
	rows, err := h.d.Query(`SELECT f.rel_path, f.missing, f.size, f.mtime, f.fingerprint, i.title, COALESCE(i.season_number,0), COALESCE(i.episode_number,0), i.match_key, i.id, v.id FROM files f JOIN versions v ON v.id=f.version_id JOIN items i ON i.id=v.item_id ORDER BY f.missing, f.rel_path`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	t.Log("== ", when, h.shelf())
	for rows.Next() {
		var p, pr, ti, mk, id, v string
		var m, sz, mt, s, e int64
		if err := rows.Scan(&p, &m, &sz, &mt, &pr, &ti, &s, &e, &mk, &id, &v); err != nil {
			t.Fatal(err)
		}
		t.Logf("%-46s missing=%d size=%d mtime=%d print=%.6s item=%.6s (%s %dx%d) key=%q version=%.6s", p, m, sz, mt, pr, id, ti, s, e, mk, v)
	}
}
