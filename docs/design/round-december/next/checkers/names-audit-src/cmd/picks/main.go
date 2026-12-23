package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/Matiaspnyhus/Local-media-project/internal/metadata"
	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

type raw struct {
	Results []struct {
		ID            int    `json:"id"`
		Title         string `json:"title"`
		OriginalTitle string `json:"original_title"`
		Name          string `json:"name"`
		OriginalName  string `json:"original_name"`
		ReleaseDate   string `json:"release_date"`
		FirstAirDate  string `json:"first_air_date"`
	} `json:"results"`
}

func rec(n string) (out []metadata.Result) {
	b, err := os.ReadFile("/home/user/Local-media-project/internal/metadata/testdata/" + n)
	if err != nil {
		panic(err)
	}
	var r raw
	json.Unmarshal(b, &r)
	for _, x := range r.Results {
		y := x.ReleaseDate + x.FirstAirDate
		yr := 0
		if len(y) >= 4 {
			yr, _ = strconv.Atoi(y[:4])
		}
		out = append(out, metadata.Result{ID: x.ID, Title: x.Title + x.Name, OriginalTitle: x.OriginalTitle + x.OriginalName, Year: yr})
	}
	return
}

func one(t, o string, y int) []metadata.Result {
	return []metadata.Result{{ID: 1, Title: t, OriginalTitle: o, Year: y}}
}

func main() {
	am, ma := rec("search-movie-amelie.json"), rec("search-movie-matrix.json")
	type c struct {
		file string
		hits []metadata.Result
		note string
	}
	cases := []c{
		{"Amelie (2001).mkv", am, "recorded"},
		{"Le fabuleux destin d'Amelie Poulain (2001).mkv", am, "recorded"},
		{"Den fabelaktige Amelie fra Montmartre (2001).mkv", am, "recorded"},
		{"Die fabelhafte Welt der Amelie (2001).mkv", am, "recorded"},
		{"Amelie fran Montmartre (2001).mkv", am, "recorded"},
		{"Amelie Poulain (2001).mkv", am, "recorded"},
		{"The Matrix (1999).mkv", ma, "recorded"},
		{"Matrix (1999).mkv", ma, "recorded"},
		{"Matrix.mkv", ma, "recorded"},
		{"Matrix, The (1999).mkv", ma, "recorded"},
		{"The Matrix 1 (1999).mkv", ma, "recorded"},
		{"The Matrix.mkv", ma, "recorded"},
		{"Løvenes Konge (1994).mkv", one("The Lion King", "The Lion King", 1994), ""},
		{"Der König der Löwen (1994).mkv", one("The Lion King", "The Lion King", 1994), ""},
		{"Ringenes Herre - To tårn (2002).mkv", one("The Lord of the Rings: The Two Towers", "The Lord of the Rings: The Two Towers", 2002), ""},
		{"The Lord of the Rings - The Two Towers (2002).mkv", one("The Lord of the Rings: The Two Towers", "The Lord of the Rings: The Two Towers", 2002), ""},
		{"The Two Towers (2002).mkv", one("The Lord of the Rings: The Two Towers", "The Lord of the Rings: The Two Towers", 2002), ""},
		{"Rocky 3 (1982).mkv", one("Rocky III", "Rocky III", 1982), ""},
		{"Back to the Future 2 (1989).mkv", one("Back to the Future Part II", "Back to the Future Part II", 1989), ""},
		{"Mission Impossible 3 (2006).mkv", one("Mission: Impossible III", "Mission: Impossible III", 2006), ""},
		{"Kill Bill 1 (2003).mkv", one("Kill Bill: Vol. 1", "Kill Bill: Vol. 1", 2003), ""},
		{"Terminator 2 (1991).mkv", one("Terminator 2: Judgment Day", "Terminator 2: Judgment Day", 1991), ""},
		{"Alien 3 (1992).mkv", one("Alien³", "Alien³", 1992), ""},
		{"Star Wars Episode IV - A New Hope (1977).mkv", one("Star Wars", "Star Wars", 1977), ""},
		{"Borat (2006).mkv", one("Borat: Cultural Learnings of America for Make Benefit Glorious Nation of Kazakhstan", "Borat: Cultural Learnings of America for Make Benefit Glorious Nation of Kazakhstan", 2006), ""},
		{"Dr. Strangelove (1964).mkv", one("Dr. Strangelove or: How I Learned to Stop Worrying and Love the Bomb", "", 1964), ""},
		{"Ocean's 11 (2001).mkv", one("Ocean's Eleven", "Ocean's Eleven", 2001), ""},
		{"Avengers (2012).mkv", one("The Avengers", "The Avengers", 2012), ""},
		{"Indiana Jones - Raiders of the Lost Ark (1981).mkv", one("Raiders of the Lost Ark", "Raiders of the Lost Ark", 1981), ""},
		{"Harry Potter and the Sorcerer's Stone (2001).mkv", one("Harry Potter and the Philosopher's Stone", "Harry Potter and the Philosopher's Stone", 2001), ""},
		{"Das weisse Band (2009).mkv", one("The White Ribbon", "Das weiße Band - Eine deutsche Kindergeschichte", 2009), ""},
		{"Spider-Man - No Way Home (2021).mkv", one("Spider-Man: No Way Home", "Spider-Man: No Way Home", 2021), ""},
		{"Spiderman (2002).mkv", one("Spider-Man", "Spider-Man", 2002), ""},
		{"Kon-Tiki (2012).mkv", one("Kon-Tiki", "Kon-Tiki", 2012), ""},
		{"Se7en (1995).mkv", one("Se7en", "Se7en", 1995), ""},
		{"Seven (1995).mkv", one("Se7en", "Se7en", 1995), ""},
	}
	found := 0
	for _, x := range cases {
		i := naming.Parse("Filmer/" + x.file)
		r, ok := metadata.Pick(i.Title, i.Year, x.hits)
		s := "NOTHING"
		if ok {
			found++
			s = "found   " + r.Title
		}
		fmt.Printf("%-9s %-55s %s   (first answer: %s, %d)\n", x.note, x.file, s, x.hits[0].Title, x.hits[0].Year)
	}
	fmt.Printf("%d of %d found\n", found, len(cases))
	fmt.Println("\nsame key for different titles:")
	for _, p := range [][2]string{{"Andy", "Y"}, {"The Sandlot", "The Slot"}, {"Hollland", "Holll"}, {"Brand", "Br"}} {
		_, ok := metadata.Pick(p[0], 0, one(p[1], p[1], 2000))
		fmt.Println("  ", p, ok)
	}
}
