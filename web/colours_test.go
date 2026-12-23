package web

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The page's colours stand in one list in src/styles.css, each with what it
// is by day and what it is in the evening. This holds the list against the
// places that have to repeat a colour from it, and against what people must
// be able to read: words 4.5 to 1 against what they stand on, and the edge
// of a button or a field, a sign or the frame of the keyboard 3 to 1.
func TestColours(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	css := read("src/styles.css")

	day, evening := map[string]string{}, map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^  (--[\w-]+): var\(--day, (.+)\) var\(--night, (.+)\);$`).FindAllStringSubmatch(css, -1) {
		day[m[1]], evening[m[1]] = m[2], m[3]
	}
	for _, m := range regexp.MustCompile(`(?m)^  (--[\w-]+): (#\w+);$`).FindAllStringSubmatch(css, -1) {
		day[m[1]], evening[m[1]] = m[2], m[2]
	}
	if len(day) < 20 {
		t.Fatalf("only %d colours were found in the list of styles.css; has its form changed?", len(day))
	}
	// A room where a film is open is the evening's, with a few colours darker.
	film := map[string]string{}
	for name, c := range evening {
		film[name] = c
	}
	darker := regexp.MustCompile(`(?m)^\.cinema \{ (--wall: .+) \}$`).FindStringSubmatch(css)
	if darker == nil {
		t.Fatal("the colours of a room where a film is open were not found in styles.css")
	}
	for _, m := range regexp.MustCompile(`(--[\w-]+): (#\w+);`).FindAllStringSubmatch(darker[1], -1) {
		film[m[1]] = m[2]
	}

	// No colour of the list is given a second value somewhere else.
	for name := range day {
		want := 1
		if strings.Contains(darker[1], name+":") {
			want = 2
		}
		if n := len(regexp.MustCompile(`[\s{;]`+name+`:`).FindAllString(css, -1)); n != want {
			t.Errorf("%s is set %d times in styles.css, and not only in the list", name, n)
		}
	}

	// The page for somebody who is not let in has none of the web app, so it
	// repeats the colours of the wall and of the words on it.
	bare := read("../internal/server/server.go")
	for _, list := range []map[string]string{day, evening} {
		if want := fmt.Sprintf("body{background:%s;color:%s", list["--wall"], list["--text"]); !strings.Contains(bare, want) {
			t.Errorf("internal/server/server.go does not say %q, the colours of the wall and of the words on it", want)
		}
	}

	// What a style sheet cannot take from its own list.
	for name, list := range map[string]map[string]string{"light": day, "dark": evening} {
		tag := fmt.Sprintf(`<meta name="theme-color" content="%s" media="(prefers-color-scheme: %s)" />`, list["--wall"], name)
		if !strings.Contains(read("index.html"), tag) {
			t.Errorf("index.html does not say %s, the colour of the wall", tag)
		}
		for _, sign := range []string{"--chevron", "--glass"} {
			if used := regexp.MustCompile(`%23\w{6}`).FindAllString(list[sign], -1); len(used) == 0 {
				t.Errorf("no colour was found in %s", sign)
			} else {
				for _, c := range used {
					if want := strings.Replace(list["--dim"], "#", "%23", 1); c != want {
						t.Errorf("%s (%s) is drawn in %s, and not in --dim (%s)", sign, name, c, want)
					}
				}
			}
		}
	}

	for _, pair := range []struct {
		least float64
		what  string
		on    string
	}{
		{4.5, "--text", "--wall --glow --card --well --hover --accent-soft --warn-soft --bad-soft"},
		{4.5, "--dim", "--wall --glow --card --well"},
		{4.5, "--accent", "--wall --card --accent-soft"},
		{4.5, "--warn", "--wall --card"},
		{4.5, "--on-accent", "--accent --accent-deep"},
		{4.5, "--on-plate", "--plate --plate-deep"},
		{3, "--edge", "--wall --card --well --plate"},
		{3, "--ring", "--wall --card --well"},
		{3, "--warn", "--warn-soft"},
		{3, "--bad", "--wall --card --well --bad-soft"},
		{3, "--accent", "--track"},
	} {
		for _, ground := range strings.Fields(pair.on) {
			for _, room := range []struct {
				name string
				list map[string]string
			}{{"by day", day}, {"in the evening", evening}, {"while a film is open", film}} {
				a, errA := brightness(room.list[pair.what])
				b, errB := brightness(room.list[ground])
				if errA != nil || errB != nil {
					t.Fatalf("%s or %s is not a colour: %v %v", pair.what, ground, errA, errB)
				}
				if r := (math.Max(a, b) + .05) / (math.Min(a, b) + .05); r < pair.least {
					t.Errorf("%s on %s %s: %.2f to 1, and it should be %.1f", pair.what, ground, room.name, r, pair.least)
				} else {
					t.Logf("%-12s on %-14s %-22s %5.2f", pair.what, ground, room.name, r)
				}
			}
		}
	}
}

// brightness is how light a colour like #1d2822 is, from 0 to 1, by the rule
// of the guidelines for readable pages (WCAG).
func brightness(c string) (float64, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(c, "#"), 16, 32)
	if err != nil || len(c) != 7 {
		return 0, fmt.Errorf("%q", c)
	}
	part := func(v uint64) float64 {
		s := float64(v&255) / 255
		if s <= .04045 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	return .2126*part(n>>16) + .7152*part(n>>8) + .0722*part(n), nil
}
