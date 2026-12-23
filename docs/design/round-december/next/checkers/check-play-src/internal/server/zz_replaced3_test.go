package server

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Replaced by a file that is minutes shorter (another cut of the film, or one
// without the adverts), before the library has looked again.
func TestZZReplacedMinutesShorter(t *testing.T) {
	for _, tc := range []struct{ from, to string }{{"300", "150"}, {"150", "300"}} {
		e := newConvertEnv(t)
		path := filepath.Join(e.media, "Changing Film (2003).mkv")
		mk := func(seconds, gop string) {
			made(t, "make "+filepath.Base(path), "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration="+seconds, "-f", "lavfi", "-i", "sine=frequency=440:duration="+seconds, "-c:v", "libx264", "-g", gop, "-pix_fmt", "yuv420p", "-c:a", "ac3", "-preset", "ultrafast", path)
		}
		mk(tc.from, "50")
		c := e.setup()
		e.s.InspectNow()
		e.do("POST", "/api/capabilities", remote, c, chromeLike)
		play := func(when string) {
			start := time.Now()
			w := e.do("POST", "/api/items/"+e.firstItem(c, "Changing Film")+"/play", remote, c, nil)
			took := time.Since(start)
			var p struct {
				HLS, URL   string
				DurationMs int64
				Plan       struct{ Method string }
			}
			decode(t, w, &p)
			if p.HLS == "" {
				t.Fatalf("play: %s", w.Body)
			}
			list := e.do("GET", p.URL, remote, nil, nil).Body.String()
			var total float64
			var each []string
			for _, m := range regexp.MustCompile(`#EXTINF:([0-9.]+)`).FindAllStringSubmatch(list, -1) {
				f, _ := strconv.ParseFloat(m[1], 64)
				total += f
				each = append(each, m[1])
			}
			t.Logf("%s: Play took %v; %s, the answer says %d ms, the list has %d chunks and lasts %.1f s: ... %s", when, took.Round(time.Millisecond), p.Plan.Method, p.DurationMs, len(each), total, strings.Join(each[max(0, len(each)-6):], " "))
			var stamp, grid string
			e.s.db.QueryRow(`SELECT stamp, grid FROM cuts`).Scan(&stamp, &grid)
			from := regexp.MustCompile(`"from":"[a-z]+"`).FindString(grid)
			t.Logf("      kept cuts: stamp %s, %s", stamp, from)
			base := strings.TrimSuffix(p.URL, "index.m3u8")
			for _, n := range []int{0, len(each) / 3, len(each)*2/3, len(each) - 1} {
				at := time.Now()
				w = e.do("GET", base+fmt.Sprintf("seg-%d.m4s", n), remote, nil, nil)
				t.Logf("      chunk %d: %d, %d bytes, %v %.60s", n, w.Code, w.Body.Len(), time.Since(at).Round(time.Millisecond), map[bool]string{true: w.Body.String()}[w.Code != 200])
			}
			e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
		}
		play("before, " + tc.from + " s")
		mk(tc.to, "50")
		st, _ := os.Stat(path)
		_ = st
		play("after it was replaced by a " + tc.to + " s file")
		if b, err := os.ReadFile(filepath.Join(e.s.dataDir, "logs", "localmedia.log")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if strings.Contains(l, "cut") || strings.Contains(l, "convert") {
					t.Logf("      log: %s", l)
				}
			}
		}
	}
}
