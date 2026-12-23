//go:build windows

package hwprobe

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// What is read from Windows, on the Windows this runs on. Nobody who wrote it had
// one, so the log of this test is where it can be seen: run it with -v.
//
// GitHub's machine has no graphics card, as far as is known, so what is said
// about adapters there may be nothing at all. Therefore every other device is
// read in the same way too: that proves the calls, if not the cards.
func TestWhatWindowsSays(t *testing.T) {
	pc, missing := lookAtPC()
	t.Logf("the PC: %s", asJSON(t, pc))
	t.Logf("could not be read: %q", missing)
	// These every Windows has.
	if pc.Build < 10000 || pc.Cores == 0 || pc.Processor == "" || pc.MemoryMB < 500 {
		t.Errorf("Windows did not say what every Windows says: %s", asJSON(t, pc))
	}
	if pc.PowerAtStart == nil {
		t.Error("nothing about where the power comes from")
	}
	t.Logf("nvidia-smi: %q", filepath.Base(findNvidiaSmi()))

	var all, named, working, withDriver, dated, texts int
	err := devices("", func(set windows.DevInfo, dev *windows.DevInfoData) {
		all++
		ids := append(deviceTexts(set, dev, windows.SPDRP_COMPATIBLEIDS), deviceTexts(set, dev, windows.SPDRP_HARDWAREID)...)
		a := readDevice(set, dev)
		count := func(n *int, is bool) {
			if is {
				*n++
			}
		}
		count(&texts, len(ids) > 0)
		count(&named, a.Name != "")
		count(&working, a.Works)
		count(&withDriver, a.Driver != "" && number(a.Driver) == a.Driver)
		count(&dated, a.DriverDate != "" && number(a.DriverDate) == a.DriverDate)
		if showsPictures(ids) || a.Problem != 0 {
			t.Logf("%q: %s", ids, asJSON(t, a))
		}
	})
	t.Logf("of %d devices %d have numbers, %d a name, %d work, %d have a driver's version and %d its date", all, texts, named, working, withDriver, dated)
	if err != nil || texts == 0 || named == 0 || working == 0 || withDriver == 0 || dated == 0 {
		t.Errorf("Windows' list of devices cannot be read as it should: %v", err)
	}
}
