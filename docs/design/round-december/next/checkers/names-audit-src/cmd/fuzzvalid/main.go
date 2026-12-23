package main

import (
	"fmt"
	"math/rand"
	"runtime/debug"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

func try(s string) (p any, st string) {
	defer func() {
		if p = recover(); p != nil {
			st = string(debug.Stack())
		}
	}()
	naming.Parse(s)
	return
}

func main() {
	// letters whose small form has another length in bytes, or that fold oddly
	var odd []string
	for r := rune(0x80); r < 0x20000; r++ {
		if l := unicode.ToLower(r); utf8.RuneLen(l) != utf8.RuneLen(r) && utf8.RuneLen(l) > 0 {
			odd = append(odd, string(r))
		}
	}
	fmt.Println("letters whose small form has another length:", len(odd), strings.Join(odd, " "))
	parts := append([]string{"a", "Show", "The", "1", "10", "101", "123", "2019", " ", " ", " ", ".", "-", " - ", "1080p", "x264", "Season 1/", "Episode", "CD1", "&", "'", ",", "/", "é", "S01E01", "1x01", "part 1"}, odd...)
	r := rand.New(rand.NewSource(7))
	stop := time.Now().Add(25 * time.Second)
	n, c := 0, 0
	best := map[string]string{}
	stack := ""
	for time.Now().Before(stop) {
		var b strings.Builder
		for k := 1 + r.Intn(7); k > 0; k-- {
			b.WriteString(parts[r.Intn(len(parts))])
		}
		s := b.String() + ".mkv"
		n++
		if p, st := try(s); p != nil {
			c++
			if stack == "" {
				stack = st
			}
			for _, o := range odd {
				if strings.Contains(s, o) {
					if have, ok := best[o]; !ok || len(s) < len(have) {
						best[o] = s
					}
				}
			}
		}
	}
	fmt.Println("tried", n, "valid names; crashed on", c)
	for o, s := range best {
		fmt.Printf("  %s (U+%04X): %q\n", o, []rune(o)[0], s)
	}
	fmt.Println(stack)
}
