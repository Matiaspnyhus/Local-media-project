package server

import (
	"os"
	"path/filepath"
	"testing"
)

// What Relay's list holds while the drive with the films is unplugged.
func TestZZRelayWhileADriveIsUnplugged(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	os.Rename(e.media, e.media+"-off")
	defer os.Rename(e.media+"-off", e.media)
	e.do("POST", "/api/libraries/scan", remote, c, nil)
	n, there := 0, 0
	for p := range relay(t, e.s.dataDir) {
		n++
		if _, err := os.Stat(p); err == nil {
			there++
		}
	}
	t.Logf("Relay's own question (files.missing=0) finds %d films, %d of them can be opened", n, there)
	_ = filepath.Join
}
