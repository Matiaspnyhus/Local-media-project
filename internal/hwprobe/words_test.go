package hwprobe

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// written lists every command with a name, in the order of the test.
func written() (all [][2]string) {
	films := usualFilms()
	add := func(name string, words []string) { all = append(all, [2]string{name, strings.Join(words, " ")}) }
	add("ask/version", askVersion)
	add("ask/hwaccels", askHwaccels)
	add("ask/devices", askDevices)
	add("ask/encoders", askEncoders)
	add("ask/filters", askFilters)
	add("ask/nvidia-smi", askNvidiaSmi)
	for _, id := range filmOrder {
		f := films[id]
		add("make/"+id, makeWords(f.source(), f.encode, f.file))
	}
	for _, s := range samples {
		add("make/"+s.id, makeWords(s.source(), s.encode, s.file()))
	}
	add("list/times", timesWords("sdr.mkv"))
	add("list/packets", packetWords("software-sdr-whole.mp4"))
	add("list/marks", marksWords("software-sdr-whole.mp4"))
	for _, r := range everyRun(films) {
		add(r.id, r.words(0))
	}
	add("compare/picture", samePictureWords("nvidia-full-hdr-whole.mp4", "software-hdr-whole.mp4"))
	for _, id := range []string{"sdr", "hdr", "far", "gaps"} {
		add("compare/join/"+id, joinWords("nvidia-full-"+id+"-join.mp4", "software-"+id+"-whole.mp4", films[id]))
	}
	for _, id := range []string{"sdr", "hdr"} {
		add("compare/source/"+id, sourceWords("nvidia-encode-"+id+"-whole.mp4", films[id]))
	}
	add("compare/still", stillWords("nvidia-full-hdr-whole.mp4", "software-hdr-whole.mp4", 6005))
	return all
}

// Every command there is, letter for letter. A word that changes here changes
// what the owner's card is asked, and with it what the report means: so it has
// to be changed in the list by hand as well, and in the document.
//
// (The list was made by this package after its words had been held to a second
// set, written from the document without looking at this one.)
func TestEveryCommand(t *testing.T) {
	b, err := os.ReadFile("testdata/commands.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	var order []string
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if name, words, ok := strings.Cut(line, "  "); ok && !strings.HasPrefix(line, "#") {
			want[name] = words
			order = append(order, name)
		}
	}
	var names []string
	for _, c := range written() {
		names = append(names, c[0])
		if want[c[0]] != c[1] {
			t.Errorf("%s\n    is %s\nlisted %s", c[0], c[1], want[c[0]])
		}
	}
	if !slices.Equal(names, order) {
		t.Errorf("the commands are\n%q\nand the list has\n%q", names, order)
	}
}

// Nothing that names a place on this PC may be in a command, and no word that
// holds a space: the lists here and the reports are read with spaces between
// the words.
func TestCommandsHoldNoPath(t *testing.T) {
	drive := regexp.MustCompile(`(^|[^A-Za-z])[A-Za-z]:[\\/]`)
	file := regexp.MustCompile(`\.(mkv|ts|mp4)$`)
	fixed := regexp.MustCompile(`^[a-z0-9-]+\.(mkv|ts|mp4)$`)
	n := 0
	for _, words := range everyCommand() {
		for _, w := range words {
			n++
			if w == "" || strings.ContainsAny(w, " \t\r\n\\") || drive.MatchString(w) || strings.HasPrefix(w, "/") || strings.HasPrefix(w, ".") || strings.Contains(w, "..") {
				t.Errorf("%q in %q", w, words)
			}
			if file.MatchString(w) && !fixed.MatchString(w) {
				t.Errorf("%q is no fixed name of a file", w)
			}
		}
	}
	if n < 3000 {
		t.Errorf("only %d words were looked at", n)
	}
}

// What the document says of the five films, which is what the program's own
// arithmetic makes of them. If that changes, the reports from before can not be
// compared with those from after, and Version has to go up.
func TestCuts(t *testing.T) {
	for id, want := range map[string]struct {
		cuts, targets []int64
		anchor        int64
		size          [2]int
	}{
		"sdr":  {[]int64{0, 3003, 6006, 9009}, []int64{0, 3, 6, 9}, 0, [2]int{1920, 1080}},
		"hdr":  {[]int64{0, 3003}, []int64{0, 3}, 0, [2]int{1920, 1080}},
		"hlg":  {[]int64{0}, []int64{0}, 0, [2]int{1280, 720}},
		"far":  {[]int64{0, 3003, 6006, 9009, 12012}, []int64{0, 3, 6, 9, 12}, 0, [2]int{1280, 720}},
		"gaps": {[]int64{1502, 5005, 8008, 11011, 14014}, []int64{2, 5, 8, 11, 14}, 1483, [2]int{1280, 720}},
	} {
		f := usualFilms()[id]
		if !reflect.DeepEqual(f.cuts, want.cuts) || !reflect.DeepEqual(f.targets, want.targets) || f.anchor != want.anchor || [2]int{f.w, f.h} != want.size {
			t.Errorf("%s: cuts %v, targets %v, anchor %d, %dx%d", id, f.cuts, f.targets, f.anchor, f.w, f.h)
		}
	}
}

func TestClock(t *testing.T) {
	for ms, want := range map[int64]string{0: "0.000", 5: "0.005", 5881: "5.881", 1800000: "1800.000", -1: "-0.001", -12345: "-12.345"} {
		if got := clock(ms); got != want {
			t.Errorf("%d is %q", ms, got)
		}
	}
}
