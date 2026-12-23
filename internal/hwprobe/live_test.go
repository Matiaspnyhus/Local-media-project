package hwprobe

import (
	"context"
	"os"
	"testing"
)

// The test as an owner starts it, with the films as large as they are, on the PC
// this runs on. It takes minutes, so it has to be asked for, with a folder for
// the report:
//
//	LM_LIVE_HARDWARE=/some/folder go test ./internal/hwprobe -run TestLive -v -timeout 30m
//
// This is also how somebody with a graphics card and the source of the program
// can make a report without the program.
func TestLive(t *testing.T) {
	dir := os.Getenv("LM_LIVE_HARDWARE")
	if dir == "" {
		t.Skip("only when LM_LIVE_HARDWARE names a folder for the report")
	}
	ffmpeg, ffprobe := tools(t)
	r, err := Run(context.Background(), Options{FFmpeg: ffmpeg, FFprobe: ffprobe, WorkDir: t.TempDir(), Dir: dir, App: "source",
		Progress: func(p Progress) { t.Logf("step %d of %d: %s", p.Step, p.Steps, p.Stage) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s after %d s; the report is in %s", r.State, r.TookMs/1000, dir)
	v := Judge(r)
	t.Logf("NVIDIA: %s. Intel: %s. The processor: %s", v.Vendors[nvidia].Word, v.Vendors[intel].Word, asJSON(t, v.Processor))
	if r.State != stateFinished {
		t.Errorf("it ended as %s", r.State)
	}
	for _, film := range judged {
		if words := readingOf(r).broken(film); len(words) > 0 {
			t.Errorf("the processor's own film %s: %q", film, words)
		}
	}
}
