package hwprobe

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestPublicDriver(t *testing.T) {
	for in, want := range map[string]string{
		"32.0.15.6094": "560.94", "30.0.14.7212": "472.12", "31.0.15.3667": "536.67", "27.21.14.5671": "456.71",
		"32.0.10.0904": "9.04", // (never seen; it must only not go wrong)
		"":             "", "6094": "", "32.0.15.60x4": "",
	} {
		if got := publicDriver(in); got != want {
			t.Errorf("%q is %q, not %q", in, got, want)
		}
	}
}

func TestPowerMode(t *testing.T) {
	for in, want := range map[string]string{
		"ded574b5-45a0-4f42-8737-46345c09c238":   "best performance",
		"{961CC777-2547-4F9D-8174-7D86181B8A7A}": "best efficiency",
		"00000000-0000-0000-0000-000000000000":   "balanced",
		"12345678-0000-0000-0000-000000000000":   "other",
		"":                                       "",
	} {
		if got := powerMode(in); got != want {
			t.Errorf("%q is %q, not %q", in, got, want)
		}
	}
}

// The numbers a device goes by in Windows. Their form is from Microsoft's pages;
// the devices are invented apart from the makers' numbers.
func TestWhatADeviceIs(t *testing.T) {
	for _, c := range []struct {
		hardware, compatible []string
		vendor               string
		pictures             bool
	}{
		{[]string{`PCI\VEN_10DE&DEV_1234&SUBSYS_80861043&REV_A1`, `PCI\VEN_10DE&DEV_1234&CC_030000`}, []string{`PCI\VEN_10DE&CC_0300`, `PCI\CC_0300`}, nvidia, true},
		// In many laptops the card has no screen of its own, and its kind is 0302.
		{[]string{`PCI\VEN_10DE&DEV_1234&CC_030200`}, []string{`PCI\CC_0302`}, nvidia, true},
		// The sound that belongs to it, on the same card.
		{[]string{`PCI\VEN_10DE&DEV_1235&CC_040300`}, []string{`PCI\CC_0403`}, nvidia, false},
		{[]string{`pci\ven_8086&dev_1234&cc_030000`}, nil, intel, true},
		{[]string{`PCI\VEN_1002&DEV_1234`}, []string{`PCI\CC_0380`}, "amd", true},
		{[]string{`PCI\VEN_1414&DEV_5353&CC_030000`}, nil, "other", true},
		{nil, nil, "other", false},
	} {
		if got := vendorOfID(c.hardware); got != c.vendor {
			t.Errorf("%q is of %q, not %q", c.hardware, got, c.vendor)
		}
		if got := showsPictures(append(c.compatible, c.hardware...)); got != c.pictures {
			t.Errorf("%q: shows pictures: %v", c.hardware, got)
		}
	}
}

func TestWhatNvidiaSmiSays(t *testing.T) {
	x := &test{clean: newCleaner(nil)}
	got := x.readSmi("at the end", []byte("NVIDIA GeForce RTX 3060 Laptop GPU, 560.94, 6144, 512, 3, P8, 47\r\nNVIDIA GeForce GT 710, 472.12, 2048, 100, [N/A], [N/A], 40\r\n\r\nNo devices were found\r\n"))
	three := 3
	want := []NvidiaSmi{
		{When: "at the end", Name: "NVIDIA GeForce RTX 3060 Laptop GPU", Driver: "560.94", MemoryMB: 6144, UsedMB: 512, BusyPercent: &three, State: "P8", Celsius: 47},
		{When: "at the end", Name: "NVIDIA GeForce GT 710", Driver: "472.12", MemoryMB: 2048, UsedMB: 100, Celsius: 40},
	}
	if asJSON(t, got) != asJSON(t, want) {
		t.Errorf("%s\nnot %s", asJSON(t, got), asJSON(t, want))
	}
}

// Reading the PC is the part nobody could try before it reached an owner. It
// may fail, take for ever or fall over: the test goes on and says so.
func TestReadingThePCFails(t *testing.T) {
	stuck := make(chan bool)
	defer close(stuck)
	for name, look := range map[string]func() (PC, []string){
		"it never comes back": func() (PC, []string) { <-stuck; return PC{}, nil },
		"it falls over":       func() (PC, []string) { panic("not on this Windows") },
		"it finds little":     func() (PC, []string) { return PC{Cores: 8}, []string{"pc", "adapters"} },
	} {
		stop, cancel := context.WithCancelCause(context.Background())
		r, _ := tested(t, stop, standIn{}, func(o *Options, b *bench) {
			b.look, b.limits.pc = look, 200*time.Millisecond
			b.power = func() *Power { panic("nor this") }
			o.Progress = func(p Progress) {
				if p.Stage == stageProcessorOrdinary {
					cancel(ErrStopped)
				}
			}
		})
		cancel(nil)
		if !slices.Contains(r.NotKnown, "pc") || !slices.Contains(idsOf(r), "nvidia-encode/open") {
			t.Errorf("%s: not known %q, runs %q", name, r.NotKnown, idsOf(r))
		}
	}
}
