package hwprobe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Writes the twin's words of every full-size command, each to a file of its own.
func TestZZDump(t *testing.T) {
	to := os.Getenv("ZZ_DUMP")
	if to == "" {
		t.Skip("no folder")
	}
	b, err := os.ReadFile("testdata/commands.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		name, words, ok := strings.Cut(line, "  ")
		if !ok || strings.HasPrefix(line, "#") || strings.Contains(name, "open-plain") {
			continue
		}
		args := onProcessor(strings.Split(words, " "))
		if err := os.WriteFile(filepath.Join(to, strings.ReplaceAll(name, "/", "-")+".args"), []byte(strings.Join(args, "\x00")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
