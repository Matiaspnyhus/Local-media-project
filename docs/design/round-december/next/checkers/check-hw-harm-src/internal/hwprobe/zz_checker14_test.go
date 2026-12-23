package hwprobe

import (
	"context"
	"testing"
)

// A strong processor beside a strong card: the card is a little slower with
// ordinary films and four times as fast with the heavy ones.
func TestZZStrongProcessor(t *testing.T) {
	s := map[string]float64{software + "/sdr": 12, software + "/hdr": 1.5, nvidiaEncode + "/sdr": 10, nvidiaFull + "/sdr": 11, nvidiaEncode + "/hdr": 1.5, nvidiaFull + "/hdr": 6,
		intelEncode + "/sdr": 9, intelFull + "/sdr": 9, intelEncode + "/hdr": 1.5, intelFull + "/hdr": 3}
	r, _ := tested(t, context.Background(), standIn{Speeds: s}, nil)
	tell(t, r)
	v := Judge(r)
	for _, vendor := range []string{nvidia, intel} {
		t.Logf("    %s: %s, speeds %v", vendor, v.Vendors[vendor].Word, v.Vendors[vendor].Speeds)
		for _, p := range pathsOf(vendor) {
			t.Logf("    against %s: %v", p, v.Vendors[vendor].Against[p])
		}
	}
	for _, id := range []string{"software/sdr/speed", "nvidia-encode/sdr/speed", "nvidia-full/sdr/speed", "software/hdr/speed", "nvidia-full/hdr/speed"} {
		if e := find(t, r, id); e.Speed != nil {
			t.Logf("    %s: %.2f", id, *e.Speed)
		}
	}
}
