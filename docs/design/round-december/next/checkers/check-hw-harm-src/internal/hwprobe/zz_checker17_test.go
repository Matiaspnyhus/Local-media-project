package hwprobe

import (
	"context"
	"encoding/json"
	"testing"
)

// How large the report says the converted films are, and what it says of what
// they say about themselves: every field of a run, for a look with one's own
// eyes.
func TestZZWhatIsKeptOfAFilm(t *testing.T) {
	r, _ := tested(t, context.Background(), standIn{}, nil)
	e := find(t, r, "nvidia-full/hdr/whole")
	e.Args, e.Said = nil, nil
	b, _ := json.Marshal(e)
	t.Logf("%s", b)
}
