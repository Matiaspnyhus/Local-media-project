package server

import (
	"os/exec"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

func made(t *testing.T, what string, args ...string) {
	t.Helper()
	out, err := exec.Command(probe.FindFFmpeg(), append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg could not %s: %v %s", what, err, out)
	}
}
