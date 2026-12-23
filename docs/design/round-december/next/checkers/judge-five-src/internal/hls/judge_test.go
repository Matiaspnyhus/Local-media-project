package hls

import "testing"

func TestJudgeLength(t *testing.T) {
	g := Uniform(365 * 24 * 3600 * 1000)
	t.Logf("one year: %d cuts, valid %v; sixty years would be %d cuts, %d MB before anything is checked", len(g.Cuts), g.Valid(), 60*len(g.Cuts), 60*len(g.Cuts)*8/1e6)
}
