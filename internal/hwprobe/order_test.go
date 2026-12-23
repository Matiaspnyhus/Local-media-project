package hwprobe

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestFirstLook(t *testing.T) {
	exe := standIn{How: "pretend"}.use(t)
	o := options(t, exe, exe)
	o.Progress = func(p Progress) { t.Logf("%+v", p) }
	began := time.Now()
	r, err := runTest(context.Background(), o, quickBench())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%v, %d runs, %d comparisons, %d not tried", time.Since(began), len(r.Runs), len(r.Comparisons), len(r.NotTried))
	b, _ := json.MarshalIndent(r, "", " ")
	os.WriteFile("/tmp/claude-0/s/468649698126/scratchpad/hw-build/first.json", b, 0o600)
	v, _ := json.MarshalIndent(Judge(r), "", " ")
	t.Logf("%s", v)
	left, _ := os.ReadDir(o.WorkDir)
	for _, f := range left {
		t.Error("left behind:", f.Name())
	}
}
