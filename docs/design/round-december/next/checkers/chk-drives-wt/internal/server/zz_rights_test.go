package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"testing/fstest"
)

// Somebody who is not the owner asks for everything that is the owner's, and
// what they are told otherwise names no path.
func TestZZWhatAMemberCanDo(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	bo := e.member("bo")
	n := 0
	for _, rt := range e.s.Routes() {
		if rt.Policy != Owner {
			continue
		}
		n++
		target := strings.NewReplacer("{id}", strings.Repeat("a", 32)).Replace(rt.Pattern)
		if w := e.do(rt.Method, target, remote, bo, map[string]any{}); w.Code != 403 {
			t.Errorf("%s %s answers a member %d %s", rt.Method, rt.Pattern, w.Code, w.Body)
		}
		if w := e.do(rt.Method, target, remote, nil, map[string]any{}); w.Code != 401 {
			t.Errorf("%s %s answers a stranger %d", rt.Method, rt.Pattern, w.Code)
		}
	}
	t.Logf("%d routes of the owner's", n)
	id := e.firstItem(c, "clip")
	os.Rename(e.media, e.media+"-off")
	defer os.Rename(e.media+"-off", e.media)
	e.do("POST", "/api/libraries/scan", remote, c, nil)
	for _, ask := range [][2]string{{"GET", "/api/home"}, {"POST", "/api/items/" + id + "/play"}, {"GET", "/api/movies"}, {"GET", "/api/diagnostics"}} {
		w := e.do(ask[0], ask[1], remote, bo, nil)
		if strings.Contains(w.Body.String(), filepath.Dir(e.media)) {
			t.Errorf("%s %s names a path to a member: %s", ask[0], ask[1], w.Body)
		}
		t.Logf("%s %s: %d %.420s", ask[0], ask[1][:9], w.Code, w.Body)
	}
	log, _ := os.ReadFile(filepath.Join(e.s.dataDir, "logs", "localmedia.log"))
	t.Logf("log:\n%s", log)
}

// The whole of a drive is the library, and the program keeps its own things
// on it: nothing of those may turn up, whatever is in there.
func TestZZLibraryAroundTheProgramsOwnFolder(t *testing.T) {
	for _, how := range []string{"as it is", "through a link", "with a link for the library"} {
		t.Run(how, func(t *testing.T) {
			root := t.TempDir()
			real := filepath.Join(root, "Users", "Robin", "AppData", "Local", "LocalMedia")
			os.MkdirAll(filepath.Join(real, "cache", "chunks", "abc"), 0o755)
			data, media := real, root
			switch how {
			case "through a link":
				data = filepath.Join(t.TempDir(), "elsewhere")
				if err := os.Symlink(real, data); err != nil {
					t.Skip(err)
				}
			case "with a link for the library":
				media = filepath.Join(t.TempDir(), "link")
				os.Symlink(root, media)
			}
			old := time.Now().Add(-time.Hour)
			put := func(p, content string) {
				os.MkdirAll(filepath.Dir(p), 0o755)
				os.WriteFile(p, []byte(strings.Repeat(content, 500)), 0o644)
				os.Chtimes(p, old, old)
			}
			put(filepath.Join(real, "cache", "chunks", "abc", "init.mp4"), "init of a conversion")
			put(filepath.Join(real, "cache", "chunks", "abc", "part.ts"), "a chunk")
			put(filepath.Join(real, "backups", "old.mp4"), "whatever")
			put(filepath.Join(root, "Films", "Paper Boats (2018).mkv"), "a film")
			d, err := db.Open(data)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			s, err := New(Config{DB: d, DataDir: data, Version: "test", Port: 8177, Assets: fstest.MapFS{"index.html": {Data: []byte("x")}}})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			// (New empties the folder for chunks; a conversion then fills it again.)
			put(filepath.Join(real, "cache", "chunks", "abc", "init.mp4"), "init of a conversion")
			put(filepath.Join(real, "cache", "chunks", "abc", "part.ts"), "a chunk")
			e := &env{t: t, s: s, media: media}
			c := e.setup()
			if got := e.shelf(c); got != "Paper Boats" {
				t.Errorf("the library lists %q", got)
			}
			for _, folder := range []string{data, real, filepath.Join(real, "cache"), filepath.Join(data, "backups")} {
				w := e.do("POST", "/api/libraries", remote, c, map[string]string{"folder": folder})
				if w.Code == 200 {
					t.Errorf("%s could be made a library folder", folder)
				}
				t.Logf("%d %s", w.Code, strings.TrimSpace(w.Body.String()))
			}
		})
	}
}

var _ = fmt.Sprint
var _ http.Handler
