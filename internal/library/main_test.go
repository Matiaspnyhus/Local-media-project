package library

import (
	"os"
	"path/filepath"
	"testing"
)

// The program stores where a folder really is. The folder for temporary files
// can be reached through a link (on a Mac) or by a shortened name (RUNNER~1, on
// GitHub's Windows), and the tests compare paths: so they begin where it
// really is.
func TestMain(m *testing.M) {
	if real, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
			os.Setenv(name, real)
		}
	}
	os.Exit(m.Run())
}
