package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// However much there is to say, the log takes up no more than twice its
// greatest size, and what was said last is always in the support file.
func TestTheLogDoesNotGrowWithoutEnd(t *testing.T) {
	was := logMost
	defer func() { logMost = was }()
	logMost = 10_000
	e := newEnv(t)
	dir := filepath.Join(e.s.dataDir, "logs")
	for i := range 2000 {
		e.s.Note("line %d of a great many, and none of them says much", i)
		if i%100 != 0 {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var all int64
		for _, f := range entries {
			if st, err := f.Info(); err == nil {
				all += st.Size()
			}
		}
		if all > 2*logMost+200 || len(entries) > 2 {
			t.Fatalf("after %d lines the log takes up %d bytes in %d files", i, all, len(entries))
		}
		// The end of the log is all there, wherever it was put aside.
		end := string(e.s.log.tail(5000))
		for n := max(0, i-50); n <= i; n++ {
			if !strings.Contains(end, fmt.Sprintf(" line %d of", n)) {
				t.Fatalf("after %d lines, line %d is not in the end of the log:\n%s", i, n, end)
			}
		}
	}
}
