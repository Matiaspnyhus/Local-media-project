package server

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

func TestChkPlayAfterRenumbering(t *testing.T) {
	e := newConvertEnv(t)
	media := e.media
	dir := filepath.Join(media, "Show")
	os.MkdirAll(dir, 0o755)
	for i, n := range []int{20, 40, 60} {
		b, err := os.ReadFile(fmt.Sprintf("/tmp/claude-0/s/468649698126/scratchpad/chk-store/media/ep%d.mkv", n))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, fmt.Sprintf("Show S01E0%d.mkv", i+1))
		os.WriteFile(p, b, 0o644)
		at := time.Now().Add(-time.Duration(i+5) * time.Hour)
		os.Chtimes(p, at, at)
	}
	real := e.s.ffprobe
	once := filepath.Join(t.TempDir(), "once")
	sh := filepath.Join(t.TempDir(), "ffprobe")
	os.WriteFile(sh, []byte(fmt.Sprintf(`#!/bin/sh
if mkdir %[1]s 2>/dev/null; then for i in 3 2 1; do mv "%[2]s/Show S01E0$i.mkv" "%[2]s/Show S01E0$((i+1)).mkv"; done; touch %[1]s/done; fi
while [ ! -e %[1]s/done ]; do sleep 0.05; done
exec %[3]s "$@"
`, once, dir, real)), 0o755)
	e.s.ffprobe = sh
	c := e.setup()
	e.s.InspectNow() // meanwhile the owner gives each episode the next number
	e.s.ffprobe = real
	for i := 0; i < 3; i++ {
		e.s.ScanAll()
		e.s.InspectNow()
	}
	e.do("POST", "/api/capabilities", remote, c, map[string]any{"containers": map[string]bool{"mp4": true},
		"video": map[string]bool{"h264": true}, "audio": map[string]bool{"aac": true}, "hls": true})
	for i, want := range map[int]int{2: 20, 3: 40, 4: 60} {
		var id string
		e.s.db.QueryRow(`SELECT v.item_id FROM versions v JOIN files f ON f.version_id=v.id WHERE f.rel_path=?`, fmt.Sprintf("Show/Show S01E0%d.mkv", i)).Scan(&id)
		w := e.do("POST", "/api/items/"+id+"/play", remote, c, nil)
		var p map[string]any
		decode(t, w, &p)
		url, _ := p["url"].(string)
		list := e.do("GET", url, remote, c, nil).Body.String()
		sum := 0.0
		for _, m := range regexp.MustCompile(`#EXTINF:([0-9.]+)`).FindAllStringSubmatch(list, -1) {
			f, _ := strconv.ParseFloat(m[1], 64)
			sum += f
		}
		if sum == 0 {
			for _, m := range regexp.MustCompile(`(?m)^[^#\s]\S*m3u8\S*`).FindAllString(list, -1) {
				u := m
				if u[0] != '/' {
					u = regexp.MustCompile(`[^/]*$`).ReplaceAllString(regexp.MustCompile(`\?.*`).ReplaceAllString(url, ""), "") + m
				}
				for _, m := range regexp.MustCompile(`#EXTINF:([0-9.]+)`).FindAllStringSubmatch(e.do("GET", u, remote, c, nil).Body.String(), -1) {
					f, _ := strconv.ParseFloat(m[1], 64)
					sum += f
				}
				break
			}
		}
		t.Logf("episode %d is %d s long; Play says %v ms, method %v, url %.60s; the player is offered %.1f s", i, want, p["durationMs"], p["method"], url, sum)
	}
}
