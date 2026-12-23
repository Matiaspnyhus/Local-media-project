package server

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Everything at once, for a while: looks, folders added, taken out and moved,
// a drive unplugged and plugged in again, films renamed, and viewers.
func TestZZEverythingAtOnce(t *testing.T) {
	a, b, d := lookEvery, askEvery, againFrom
	lookEvery, askEvery, againFrom = 400*time.Millisecond, 60*time.Millisecond, 80*time.Millisecond
	defer func() { lookEvery, askEvery, againFrom = a, b, d }()
	e := newEnv(t)
	c := e.setup()
	bo := e.member("bo")
	root := t.TempDir()
	film := func(dir string, n int) {
		os.MkdirAll(filepath.Join(root, dir), 0o755)
		name := fmt.Sprintf("Film %s %d (20%02d)", strings.ToUpper(dir[:1]), n, n)
		p := filepath.Join(root, dir, name+".mkv")
		os.WriteFile(p, []byte(strings.Repeat(dir+fmt.Sprint(n, " "), 700+n)), 0o644)
		old := time.Now().Add(-time.Duration(n+1) * time.Hour)
		os.Chtimes(p, old, old)
		if n%3 == 0 {
			os.WriteFile(filepath.Join(root, dir, name+".nfo"), []byte("<movie><title>"+name+"</title></movie>"), 0o644)
			os.WriteFile(filepath.Join(root, dir, name+"-poster.jpg"), []byte("picture"), 0o644)
		}
	}
	for _, dir := range []string{"comes", "moves", "unplugged", "renames"} {
		for n := range 12 {
			film(dir, n)
		}
	}
	add := func(dir string) string {
		w := e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": filepath.Join(root, dir)})
		var out struct{ ID string }
		json.Unmarshal(w.Body.Bytes(), &out)
		return out.ID
	}
	moves, _, _ := add("moves"), add("unplugged"), add("renames")
	var ids []string
	var list struct{ Items []itemView }
	decode(t, e.do("GET", "/api/movies", remote, c, nil), &list)
	for _, v := range list.Items {
		ids = append(ids, v.ID)
		e.do("PUT", "/api/items/"+v.ID+"/watched", remote, bo, map[string]bool{"watched": true})
	}
	watched := func() string {
		var list struct{ Items []itemView }
		decode(t, e.do("GET", "/api/movies", remote, bo, nil), &list)
		var out []string
		for _, v := range list.Items {
			out = append(out, fmt.Sprintf("%s %v %v", v.Title, v.Played, v.Away))
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	before := watched()
	routines := runtime.NumGoroutine()
	e.s.KeepLooking()

	stop := make(chan struct{})
	var all sync.WaitGroup
	var asked, slow atomic.Int64
	odd := sync.Map{}
	send := func(ok string, method, target string, who *http.Cookie, body any) {
		began := time.Now()
		w := e.do(method, target, remote, who, body)
		asked.Add(1)
		if time.Since(began) > 5*time.Second {
			slow.Add(1)
		}
		if !strings.Contains(ok, fmt.Sprint(w.Code)) {
			n, _ := odd.LoadOrStore(fmt.Sprintf("%s %s %d %.200s", method, strings.NewReplacer(ids[0], "").Replace(target)[:min(12, len(target))], w.Code, w.Body), new(atomic.Int64))
			n.(*atomic.Int64).Add(1)
		}
	}
	worker := func(do func(r *rand.Rand)) {
		all.Add(1)
		go func() {
			defer all.Done()
			r := rand.New(rand.NewSource(time.Now().UnixNano()))
			for {
				select {
				case <-stop:
					return
				default:
					do(r)
				}
			}
		}()
	}
	worker(func(r *rand.Rand) { send("200", "POST", "/api/libraries/scan", c, nil); time.Sleep(20 * time.Millisecond) })
	worker(func(r *rand.Rand) {
		if id := add("comes"); id != "" {
			time.Sleep(time.Duration(r.Intn(80)) * time.Millisecond)
			send("200", "DELETE", "/api/libraries/"+id, c, nil)
		}
	})
	at := "moves"
	worker(func(r *rand.Rand) {
		to := map[string]string{"moves": "moves2", "moves2": "moves"}[at]
		if os.Rename(filepath.Join(root, at), filepath.Join(root, to)) == nil {
			at = to
		}
		time.Sleep(time.Duration(r.Intn(150)) * time.Millisecond)
		send("200", "POST", "/api/libraries/"+moves+"/moved", c, map[string]any{"folder": filepath.Join(root, at)})
	})
	worker(func(r *rand.Rand) {
		os.Rename(filepath.Join(root, "unplugged"), filepath.Join(root, "off"))
		time.Sleep(time.Duration(r.Intn(200)) * time.Millisecond)
		os.Rename(filepath.Join(root, "off"), filepath.Join(root, "unplugged"))
		time.Sleep(time.Duration(r.Intn(200)) * time.Millisecond)
	})
	worker(func(r *rand.Rand) {
		n := r.Intn(12)
		name := fmt.Sprintf("Film R %d (20%02d)", n, n)
		sub := filepath.Join(root, "renames", "sub")
		os.MkdirAll(sub, 0o755)
		os.Rename(filepath.Join(root, "renames", name+".mkv"), filepath.Join(sub, name+".mkv"))
		time.Sleep(time.Duration(r.Intn(60)) * time.Millisecond)
		os.Rename(filepath.Join(sub, name+".mkv"), filepath.Join(root, "renames", name+".mkv"))
	})
	for _, who := range []*http.Cookie{c, bo} {
		worker(func(r *rand.Rand) {
			id := ids[r.Intn(len(ids))]
			switch r.Intn(9) {
			case 0:
				send("200", "GET", "/api/home", who, nil)
			case 1:
				send("200", "GET", "/api/movies", who, nil)
			case 2:
				send("200 404 503", "POST", "/api/items/"+id+"/play", who, nil)
			case 3:
				send("200", "PUT", "/api/items/"+id+"/progress", c, map[string]int64{"positionMs": int64(r.Intn(6_000_000)), "durationMs": 7_200_000, "playedMs": 5000})
			case 4:
				send("200 404", "GET", "/api/items/"+id+"/poster", who, nil)
			case 5:
				send("200 400", "GET", "/api/search?q=film", who, nil)
			case 6:
				send("200 404 503", "GET", "/api/items/"+id+"/handoff", who, nil)
			case 7:
				send("200", "POST", "/api/libraries/unreadable", c, nil)
			case 8:
				send("200", "GET", "/api/libraries", c, nil)
			}
		})
	}
	time.Sleep(45 * time.Second)
	close(stop)
	done := make(chan struct{})
	go func() { all.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		buf := make([]byte, 1<<20)
		t.Fatalf("somebody is still waiting:\n%s", buf[:runtime.Stack(buf, true)])
	}
	odd.Range(func(k, v any) bool { t.Errorf("%d times: %v", v.(*atomic.Int64).Load(), k); return true })
	t.Logf("%d requests, %d of them took more than 5 s", asked.Load(), slow.Load())
	if at != "moves" {
		os.Rename(filepath.Join(root, at), filepath.Join(root, "moves"))
		send("200", "POST", "/api/libraries/"+moves+"/moved", c, map[string]any{"folder": filepath.Join(root, "moves")})
	}
	for _, v := range e.folders(c).Libraries {
		if strings.HasSuffix(v.Path, "comes") {
			send("200", "DELETE", "/api/libraries/"+v.ID, c, nil)
		}
	}
	for range 3 {
		send("200", "POST", "/api/libraries/scan", c, nil)
	}
	if now := watched(); now != before {
		t.Errorf("what bo has watched:\nbefore\n%s\nnow\n%s", before, now)
	}
	began := time.Now()
	e.s.Close()
	t.Logf("closed in %v", time.Since(began))
	time.Sleep(500 * time.Millisecond)
	if n := runtime.NumGoroutine(); n > routines+3 {
		buf := make([]byte, 1<<20)
		t.Errorf("%d goroutines before, %d after closing\n%.6000s", routines, n, buf[:runtime.Stack(buf, true)])
	}
	if log, _ := os.ReadFile(filepath.Join(e.s.dataDir, "logs", "localmedia.log")); strings.Contains(string(log), "a fault in the program") || strings.Contains(string(log), root) || strings.Contains(string(log), "could not") {
		t.Errorf("the log:\n%.4000s", log)
	}
}
