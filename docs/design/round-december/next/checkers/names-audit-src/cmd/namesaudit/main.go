// An audit tool in a private copy of the code: runs the recogniser over a
// list of names with the answer a person would expect.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

func norm(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "&", " and ")
	r := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "å", "a", "ä", "a", "ö", "o", "ø", "o", "ü", "u")
	return naming.Fold(r.Replace(s))
}

func num(s string) (int, bool) { // value, matters
	s = strings.TrimSpace(s)
	if s == "?" {
		return 0, false
	}
	n, _ := strconv.Atoi(s)
	return n, true
}

func matches(got naming.Info, want string) (bool, string) {
	f := strings.Split(strings.TrimSpace(want), "|")
	for len(f) < 6 {
		f = append(f, "")
	}
	var why []string
	if f[0] == "M" {
		if got.Kind != naming.Movie {
			why = append(why, "should be a film")
		}
	} else if got.Kind != naming.Episode {
		why = append(why, "should be an episode")
	}
	if norm(got.Title) != norm(f[1]) {
		why = append(why, "title")
	}
	if n, m := num(f[2]); m && got.Year != n {
		why = append(why, "year")
	}
	if f[0] == "E" && got.Kind == naming.Episode {
		if n, m := num(f[3]); m && got.Season != n {
			why = append(why, "season")
		}
		if n, m := num(f[4]); m && got.Episode != n {
			why = append(why, "episode")
		}
		if n, m := num(f[5]); m && got.EpisodeEnd != n {
			why = append(why, "last episode")
		}
	}
	return len(why) == 0, strings.Join(why, ", ")
}

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	all := len(os.Args) > 2
	sc := bufio.NewScanner(f)
	type cnt struct{ ok, n int }
	per := map[string]*cnt{}
	var order []string
	total := cnt{}
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		p := strings.SplitN(line, " ; ", 3)
		cat, name, want := strings.TrimSpace(p[0]), p[1], p[2]
		got := naming.Parse(name)
		ok, why := false, ""
		for _, w := range strings.Split(want, " || ") {
			o, y := matches(got, w)
			if o {
				ok = true
				break
			}
			if why == "" {
				why = y
			}
		}
		if per[cat] == nil {
			per[cat] = &cnt{}
			order = append(order, cat)
		}
		per[cat].n++
		total.n++
		if ok {
			per[cat].ok++
			total.ok++
		}
		if !ok || all {
			mark := "WRONG"
			if ok {
				mark = "ok   "
			}
			fmt.Printf("%s %s  %-75s -> %s %q y=%d", mark, cat, name, got.Kind, got.Title, got.Year)
			if got.Kind == naming.Episode {
				fmt.Printf(" S%dE%d", got.Season, got.Episode)
				if got.EpisodeEnd > 0 {
					fmt.Printf("-%d", got.EpisodeEnd)
				}
			}
			if !ok {
				fmt.Printf("   [%s; wanted %s]", why, want)
			}
			fmt.Println()
		}
	}
	fmt.Println()
	for _, c := range order {
		fmt.Printf("%s %d of %d\n", c, per[c].ok, per[c].n)
	}
	fmt.Printf("all: %d of %d (%.1f%%)\n", total.ok, total.n, 100*float64(total.ok)/float64(total.n))
}
