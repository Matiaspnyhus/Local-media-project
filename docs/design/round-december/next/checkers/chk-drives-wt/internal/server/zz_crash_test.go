package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// The program's own work crashes on one file: while its name is worked out,
// it is said in the log which file it was. And while it is inspected?
func TestZZACrashWhileAFilmIsInspected(t *testing.T) {
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip()
	}
	e := newEnv(t)
	c := e.setup()
	os.WriteFile(filepath.Join(e.media, "Paper Boats (2018).mkv"), []byte("paper boats"), 0o644)
	e.do("POST", "/api/libraries/scan", remote, c, nil)
	was := func(string) error { return nil }
	library.SetTouch(func(p string) error {
		if strings.Contains(p, "Paper Boats") {
			panic("a mistake of the program")
		}
		return nil
	})
	defer library.SetTouch(was)
	e.s.inspect(probe)
	var kept string
	e.s.db.QueryRow(`SELECT probe_error FROM files WHERE rel_path LIKE '%Paper Boats%'`).Scan(&kept)
	t.Logf("kept of the file: %q", kept)
	logs, _ := filepath.Glob(filepath.Join(e.s.dataDir, "logs", "*"))
	more, _ := filepath.Glob(filepath.Join(e.s.dataDir, "*.log"))
	for _, l := range append(logs, more...) {
		b, _ := os.ReadFile(l)
		for _, line := range strings.Split(string(b), "\n") {
			if line != "" {
				t.Log("log: ", line)
			}
		}
	}
	t.Logf("the owner's list: %s", e.do("GET", "/api/libraries/unreadable", remote, c, nil).Body)
}
