package hwprobe

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// The examples as they stand in the document, and some more.
func TestCleaning(t *testing.T) {
	for _, c := range []struct {
		in    string
		names []string
		want  string
		kept  bool
	}{
		{`Could not create directory C:\Users\MARIEN~1`, nil, `Could not create directory [path]`, true},
		{`Cannot load C:\Program Files\Some Maker\nvapi64.dll while starting`, nil, `Cannot load [path]nvapi64.dll while starting`, true},
		{`[h264_nvenc @ 000001f2a3b4c5d6] Loaded Nvenc version 13.0`, nil, `[h264_nvenc] Loaded Nvenc version 13.0`, true},
		{`[h264_nvenc @ 0x561c1ae74480] Loaded Nvenc version 13.0`, nil, `[h264_nvenc] Loaded Nvenc version 13.0`, true},
		{`hello Sam, resampling failed`, []string{"Sam"}, ``, false},
		{`resampling failed, max 8, user data ok, test 3`, []string{"Sam", "Max", "User", "Test"}, `resampling failed, max 8, user data ok, test 3`, true},
		{`driver 32.0.15.6094, file 9.18.13.697, code 887a0005, from 192.168.1.20`, nil, `driver 32.0.15.6094, file 9.18.13.697, code 887a0005, from [address]`, true},
		{`CUDA_ERROR_SHARED_OBJECT_SYMBOL_NOT_FOUND`, nil, `CUDA_ERROR_SHARED_OBJECT_SYMBOL_NOT_FOUND`, true},
		{`GPU-1b2c3d4e-0000-1111-2222-333344445555 found`, nil, `GPU-[number] found`, true},

		{`at 0x7ffd12345678, error 0x887a0005, 123456789012 bytes, 0000abcdef12`, nil, `at [address], error 0x887a0005, 123456789012 bytes, [address]`, true},
		{`opening "D:/Films/A Title (2001)/film.mkv" failed: no such file`, nil, `opening "[path]" failed: no such file`, true},
		{`opening "D:/Local Media/hw/software-sdr-whole.mp4" failed`, nil, `opening "[path]software-sdr-whole.mp4" failed`, true},
		{`\\SOMEPC\share\x.log: denied, and /home/someone/x.txt too`, nil, `[path]: denied, and [path]`, true},
		{`and/or, 24000/1001, [out#0/mp4], 8/10/12 bits, a \ b`, nil, `and/or, 24000/1001, [out#0/mp4], 8/10/12 bits, a \ b`, true},
		// Every way there is to write a path.
		{`file:C:/Users/Someone Else/x.mkv: No such file`, nil, `file:[path]: No such file`, true},
		{`file:///home/someone/a b.mkv: No such file`, nil, `file:[path]: No such file`, true},
		{`file://nas-of-petra/films/a b.mkv: No such file`, nil, `file:[path]: No such file`, true},
		{`//nas-of-petra/films/x.mkv`, nil, `[path]`, true},
		{`\Device\HarddiskVolume3\Users\Petra Someone\x.log, denied`, nil, `[path]`, true},
		{`in \Users\Petra Someone\x: denied`, nil, `in [path]: denied`, true},
		{`Users\Petra Someone\x: denied`, nil, `[path]: denied`, true},
		{`\\?\C:\Users\Petra Someone\sdr.mkv: denied`, nil, `[path]sdr.mkv: denied`, true},
		{`\\?\Volume{0}\Petra Someone\x: denied`, nil, `[path]: denied`, true},
		{`~petra/films/x: denied`, nil, `[path]: denied`, true},
		// And an address.
		{`https://example.org/some/page, www.example.org/petra and rtsp://petra@example.org:554/x`, nil, `[address] [address] and [address]`, true},
		{`from petra.someone@example.org to <petra@mail.example.org>`, nil, `from [address] to <[address]>`, true},
		{`from fe80::1c2b:3a4d:5e6f:7a8b%12 to [2001:db8:0:1::5]:8096, ::ffff:192.168.1.5 and 2001:db8:1:2::/64.`, nil,
			`from [address] to [[address]]:8096, [address] and [address]/64.`, true},
		{`card 00-1A-2B-3C-4D-5E, 00:1a:2b:3c:4d:5e`, nil, `card [address], [address]`, true},
		{`at 00:00:10.01, std::bad_alloc, #0:0:0, 'qsv=qs@dx11', 12:34:56`, nil, `at 00:00:10.01, std::bad_alloc, #0:0:0, 'qsv=qs@dx11', 12:34:56`, true},
		{`Using device NVIDIA GeForce RTX 3060 Laptop GPU`, []string{"LAPTOP-7F3K2Q", "DESKTOP-1"}, `Using device NVIDIA GeForce RTX 3060 Laptop GPU`, true},
		{`this is LAPTOP-7F3K2Q speaking`, []string{"LAPTOP-7F3K2Q"}, ``, false},
		{`Driver does not support the required nvenc API version`, []string{"The Kids"}, `Driver does not support the required nvenc API version`, true},
		{`for kids`, []string{"The Kids"}, ``, false},
		{"J\xf8rgen was here", []string{"Jørgen"}, ``, false}, // written by a program that knows no UTF-8
		{"J\xc3\xb8rgen\xff was here", []string{"Jørgen"}, ``, false},
		{"JØRGEN was here", []string{"jørgen"}, ``, false},
		// Written by one that knows only English letters.
		{"LUKASZ was here", []string{"Łukasz"}, ``, false},
		{"Tangeras was here", []string{"Tangerås"}, ``, false},
		{"Tangera\u030as was here", []string{"Tangerås"}, ``, false},
		{"Strauss was here", []string{"Strauß"}, ``, false},
		{"the maximum is 8, max 9", []string{"Mäx"}, `the maximum is 8, max 9`, true},
		// PCs have numbers in their names.
		{"driver 32.0.15.6094 waits for 15 of 9520 frames on a 3060", []string{"OMEN-15", "Dell-XPS-15-9520", "RTX-3060"}, "driver 32.0.15.6094 waits for 15 of 9520 frames on a 3060", true},
		{"greetings from the OMEN", []string{"OMEN-15"}, ``, false},
		{"tab\there, bell\a gone, \x1b[31mred", nil, "tab here, bell gone, [31mred", true},
		{"temperature 45 \xb0C", nil, "temperature 45 ?C", true},
		{strings.Repeat("x", 400), nil, strings.Repeat("x", maxLine), true},
	} {
		got, kept := newCleaner(c.names).line([]byte(c.in))
		if got != c.want || kept != c.kept {
			t.Errorf("%q\n got %q, %v\nwant %q, %v", c.in, got, kept, c.want, c.kept)
		}
	}
}

// People have the names that drivers use for other things, too. Then what the
// drivers said must stay readable, and the report says how many names were not
// looked for.
func TestOrdinaryNames(t *testing.T) {
	c := newCleaner([]string{"Max", "Sam", "User", "Test", "sam", "X", "SAM-15", "x1"})
	if c.unsearchable != 6 || !slices.Equal(c.private, []string{"sam"}) {
		t.Errorf("%d are not looked for, and these are: %q", c.unsearchable, c.private)
	}
	for _, f := range failures {
		for _, w := range f.words {
			if s, ok := c.line([]byte(w)); !ok {
				t.Errorf("%q would be lost", w)
			} else if s == "" {
				t.Errorf("%q would be empty", w)
			}
		}
	}
}

func TestNames(t *testing.T) {
	c := newCleaner([]string{"Sam", "RTX-3060", "GAMING-I7", "Łukasz"})
	for in, want := range map[string]string{
		"card of Łukasz":                                "",
		"NVIDIA GeForce RTX 3060 Laptop GPU":            "NVIDIA GeForce RTX 3060 Laptop GPU",
		"  Intel(R)  Core(TM) i7-10750H CPU @ 2.60GHz ": "Intel(R) Core(TM) i7-10750H CPU @ 2.60GHz",
		"Sam's special card":                            "",
		"Card\x00 \x01name \u00e9":                      "Card name",
		strings.Repeat("ab ", 60):                       strings.Repeat("ab ", 60)[:maxName],
	} {
		if got := c.name(in); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
	for in, want := range map[string]string{"32.0.15.6094": "32.0.15.6094", "8-14-2024": "8-14-2024", "": "", "32.0 beta": "", strings.Repeat("1", 50): ""} {
		if got := number(in); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
	// The names of this very PC and account are looked for, as far as they can be.
	if len(names()) == 0 {
		t.Error("nothing was found that names this PC or account")
	}
	if h, _ := os.Hostname(); h != "" && !slices.Contains(names(), h) {
		t.Error("the name of the PC is not among them")
	}
}

func TestWhatIsKept(t *testing.T) {
	c := newCleaner([]string{"Sam"})
	lines := said(`[info] Input #0, lavfi, from 'testsrc2'
[h264_nvenc @ 0x561c1ae74480] [verbose] Loaded Nvenc version 13.0
[h264_nvenc @ 0x561c1ae74480] [debug] nothing of interest
[error] Error at Sam's
[warning] deprecated
[warning] deprecated

a line of the driver's own`)
	got, removed := c.said(lines, false)
	want := []string{"[h264_nvenc] [verbose] Loaded Nvenc version 13.0", "[warning] deprecated (2 times)", "a line of the driver's own"}
	if !slices.Equal(got, want) || removed != 1 {
		t.Errorf("%q, %d removed", got, removed)
	}

	var many [][]byte
	for i := range 100 {
		many = append(many, fmt.Appendf(nil, "[error] number %d", i))
	}
	got, _ = c.said(many, true)
	if len(got) != keepGood || got[keepGood-1] != "[error] number 11" {
		t.Errorf("of a good run %d lines are kept, up to %q", len(got), got[len(got)-1])
	}
	got, _ = c.said(many, false)
	if len(got) != 2*keepBad+1 || got[keepBad] != "(60 lines left out)" || got[keepBad-1] != "[error] number 19" || got[2*keepBad] != "[error] number 99" {
		t.Errorf("of a bad run %d lines are kept: %q", len(got), got)
	}
}
