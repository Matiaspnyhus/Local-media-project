package naming

import (
	"math/rand"
	"runtime/debug"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Only names that are proper text (what Windows can hold). Every distinct
// place in the code that crashes is reported once.
func TestZZValidNames(t *testing.T) {
	bits := []string{"İ", "ı", "ß", "ẞ", "K", "Å", "å", "a\u030a", "e\u0301", "é", "Ⱥ", "Ⱦ", "🎬", "👨‍👩‍👧", "ø", "日本", "\u200b", "\ufeff", "ŉ", "ΐ", "ﬁ", "Ω", "ϴ",
		"103", "101", "S01E02", "s1e1", "1x02", "2019", "(2019)", "[1080p]", "1080p", "x264", "-", ".", "_", " ", "(", ")", "[", "]", "{", "}", "Season 1", "E05", "CD1", "- 08", "a", "The", "/", "..", ",", "&", "'", "%", "#", "$", "+", "~", "hdtv", "Part", "II", "{tmdb-603}", "-GRP", "BluRay", "PROPER"}
	end := time.Now().Add(20 * time.Second)
	n, bad := 0, map[string]bool{}
	for time.Now().Before(end) {
		var s string
		for i, k := 0, 1+rand.Intn(8); i < k; i++ {
			s += bits[rand.Intn(len(bits))]
		}
		s += ".mkv"
		if !utf8.ValidString(s) {
			continue
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					where := ""
					for _, l := range strings.Split(string(debug.Stack()), "\n") {
						if strings.Contains(l, "/naming/") && !strings.Contains(l, "zz_audit") {
							where = strings.TrimSpace(l)
							break
						}
					}
					where = strings.Split(where, " +0x")[0]
					if !bad[where] {
						bad[where] = true
						t.Errorf("%q: %v at %s", s, r, where)
					}
				}
			}()
			Parse(s)
		}()
		n++
	}
	t.Logf("%d names", n)
}
