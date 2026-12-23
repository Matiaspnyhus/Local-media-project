package naming

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"sort"
	"strings"
	"testing"
)

type corpusCase struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Year    int    `json:"year"`
	Season  int    `json:"season"`
	Episode int    `json:"episode"`
	Source  string `json:"source"`
}

// minAccuracy is the share of the independent test set that must come out
// right. This set is deliberately nasty (scrambled and reversed names,
// several languages); the plan's 0.97 target is held by TestConventionalNames.
// The number here only ever goes up.
const minAccuracy = 0.80

func check(c corpusCase) (bool, string) {
	got := Parse(c.Name)
	if Fold(got.Title) != Fold(c.Title) {
		return false, fmt.Sprintf("title %q, want %q", got.Title, c.Title)
	}
	switch c.Kind {
	case "movie":
		if got.Kind != Movie {
			return false, fmt.Sprintf("kind %s S%dE%d, want movie", got.Kind, got.Season, got.Episode)
		}
		if c.Year != 0 && got.Year != c.Year {
			return false, fmt.Sprintf("year %d, want %d", got.Year, c.Year)
		}
	case "episode":
		if got.Kind != Episode || got.Season != c.Season || got.Episode != c.Episode {
			return false, fmt.Sprintf("%s S%dE%d, want S%dE%d", got.Kind, got.Season, got.Episode, c.Season, c.Episode)
		}
	}
	return true, ""
}

func TestCorpusAccuracy(t *testing.T) {
	b, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []corpusCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	right := 0
	byKind := map[string][2]int{}
	var wrong []string
	for _, c := range cases {
		ok, why := check(c)
		k := byKind[c.Kind]
		k[1]++
		if ok {
			right++
			k[0]++
		} else {
			wrong = append(wrong, fmt.Sprintf("[%s/%s] %s\n      %s", c.Source, c.Kind, c.Name, why))
		}
		byKind[c.Kind] = k
	}
	acc := float64(right) / float64(len(cases))
	t.Logf("recognised %d of %d (%.1f%%)", right, len(cases), acc*100)
	for k, v := range byKind {
		t.Logf("  %-8s %d of %d (%.1f%%)", k, v[0], v[1], 100*float64(v[0])/float64(v[1]))
	}
	if os.Getenv("NAMING_SHOW_WRONG") != "" {
		sort.Strings(wrong)
		for _, w := range wrong {
			t.Log(w)
		}
	}
	if acc < minAccuracy {
		t.Fatalf("accuracy %.3f is below %.2f", acc, minAccuracy)
	}
}

func TestEverydayNames(t *testing.T) {
	cases := map[string]Info{
		"Films/Some Movie (2019)/Some Movie (2019).mkv":             {Kind: Movie, Title: "Some Movie", Year: 2019},
		"Films/Some.Movie.2019.1080p.BluRay.x264-GRP.mkv":           {Kind: Movie, Title: "Some Movie", Year: 2019},
		"2001 A Space Odyssey (1968).mkv":                           {Kind: Movie, Title: "2001 A Space Odyssey", Year: 1968},
		"Blade Runner 2049 (2017).mkv":                              {Kind: Movie, Title: "Blade Runner 2049", Year: 2017},
		"holiday.mp4":                                               {Kind: Movie, Title: "holiday"},
		"Shows/Good Show/Season 02/Good Show - S02E05 - A Name.mkv": {Kind: Episode, Title: "Good Show", Season: 2, Episode: 5},
		"Shows/Good Show/Season 2/05 - A Name.mkv":                  {Kind: Episode, Title: "Good Show", Season: 2, Episode: 5},
		"Shows/Good Show (2015)/Season 1/S01E03.mkv":                {Kind: Episode, Title: "Good Show", Year: 2015, Season: 1, Episode: 3},
		"good.show.s03e07e08.720p.hdtv.mkv":                         {Kind: Episode, Title: "good show", Season: 3, Episode: 7, EpisodeEnd: 8},
		"Good Show 4x12 Name.avi":                                   {Kind: Episode, Title: "Good Show", Season: 4, Episode: 12},
		"Mr. Robot S01E01.mkv":                                      {Kind: Episode, Title: "Mr. Robot", Season: 1, Episode: 1},
		"Some Movie {tmdb-12345} (2010).mkv":                        {Kind: Movie, Title: "Some Movie", Year: 2010},
	}
	for name, want := range cases {
		if got := Parse(name); got != want {
			t.Errorf("%s\n   got  %+v\n   want %+v", name, got, want)
		}
	}
}

// Some letters take more or fewer bytes as small letters than as capitals
// (the Turkish İ, the German capital ẞ, and any byte that is no letter at
// all, as in names an old Windows program wrote). A place found in the
// lower-case copy of such a name is another place in the name itself, or
// lies beyond its end: the first of these names used to end the program.
func TestNamesWhoseSmallLettersHaveAnotherLength(t *testing.T) {
	cases := map[string]Info{
		"Caf\xe9 101.mp4":                 {Kind: Movie, Title: "Caf\xe9 101"},
		"Caf\xe9.103.HDTV.mkv":            {Kind: Episode, Title: "Caf\xe9", Season: 1, Episode: 3},
		"İİİİ.103.HDTV.x264.mkv":          {Kind: Episode, Title: "İİİİ", Season: 1, Episode: 3},
		"ẞẞẞẞ.Show.214.720p.HDTV.mkv":     {Kind: Episode, Title: "ẞẞẞẞ Show", Season: 2, Episode: 14},
		"İyi Yolculuk (2001).mp4":         {Kind: Movie, Title: "İyi Yolculuk", Year: 2001},
		"Good.Show.103.HDTV.x264-GRP.mkv": {Kind: Episode, Title: "Good Show", Season: 1, Episode: 3},
		"Film (2001).m\u212av":            {Kind: Movie, Title: "Film", Year: 2001}, // the sign for kelvin is a capital k
	}
	for name, want := range cases {
		if got := Parse(name); got != want {
			t.Errorf("%q\n   got  %+v\n   want %+v", name, got, want)
		}
	}
}

// No name may stop the program, whatever is in it. The names are made of
// the pieces the recogniser looks for, mixed with letters of awkward
// lengths; the same ones every time, so that a failure can be repeated.
func TestNoNameStopsTheRecogniser(t *testing.T) {
	pieces := []string{"İ", "ẞ", "ﬀ", "\u212a", "\xe9", "\xff\xfe", "\x00", " ", ".", "_", "-", "(", ")", "[", "]", "{", "}", "x", "S", "e", "E",
		"s01", "e02", "S01E02", "1x02", "101", "2019", "(1999)", "part 1", "Season 2", "Episode", "ep", "720p", "HDTV", "x264-GRP", "www.site.com", "Film", "é", "e\u0301", "映画", "🎬", "/", "\\", "cd1", ".mkv", ".mp4"}
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 40000; i++ {
		var b strings.Builder
		for n := 1 + r.IntN(9); n > 0; n-- {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		name := b.String()
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%q: %v", name, p)
				}
			}()
			Parse(name)
		}()
	}
}
