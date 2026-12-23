package server

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Replaced by a LONGER file (a finished recording over a part of it, say),
// before the library has looked again.
func TestZZReplacedByAShorterFile(t *testing.T) {
	for _, tc := range []struct{ ext, vcodec, method string }{
		{"mkv", "libx264", "audio"},
		{"ts", "libx264", "audio"},
		{"mkv", "mpeg4", "convert"},
		{"ts", "mpeg2video", "convert"},
	} {
		e := newConvertEnv(t)
		path := filepath.Join(e.media, "Changing Film (2003)."+tc.ext)
		mk := func(seconds string) {
			args := []string{"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=" + seconds, "-f", "lavfi", "-i", "sine=frequency=440:duration=" + seconds, "-c:v", tc.vcodec, "-g", "50", "-pix_fmt", "yuv420p", "-c:a", "ac3"}
			if tc.vcodec == "libx264" {
				args = append(args, "-preset", "ultrafast")
			}
			made(t, "make "+filepath.Base(path), append(args, path)...)
		}
		mk("40")
		c := e.setup()
		e.s.InspectNow()
		e.do("POST", "/api/capabilities", remote, c, chromeLike)
		play := func(when string) {
			w := e.do("POST", "/api/items/"+e.firstItem(c, "Changing Film")+"/play", remote, c, nil)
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
			t.Logf("%s %s, %s: %s, the answer says %d ms, the list has %d chunks and lasts %.1f s: %s", tc.vcodec, tc.ext, when, p.Plan.Method, p.DurationMs, len(each), total, strings.Join(each, " "))
			// fetch the last chunk
			n := len(each) - 1
			base := strings.TrimSuffix(p.URL, "index.m3u8")
			w = e.do("GET", base+fmt.Sprintf("seg-%d.m4s", n), remote, nil, nil)
			t.Logf("      last chunk: %d, %d bytes", w.Code, w.Body.Len())
			w = e.do("GET", base+fmt.Sprintf("seg-%d.m4s", n+1), remote, nil, nil)
			t.Logf("      the one after: %d %.80s", w.Code, w.Body.String())
			e.do("POST", "/api/hls/"+p.HLS+"/stop", remote, c, nil)
		}
		play("before")
		mk("10")
		st, _ := os.Stat(path)
		t.Logf("      (now 10 s, %d bytes)", st.Size())
		play("after it was replaced by a 10 s file")
	}
}
