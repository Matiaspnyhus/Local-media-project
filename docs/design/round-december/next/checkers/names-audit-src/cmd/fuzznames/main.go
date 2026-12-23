package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

func try(s string) (p any, info naming.Info) {
	defer func() { p = recover() }()
	info = naming.Parse(s)
	return
}

func main() {
	for _, s := range []string{
		"Diziler/DİRİLİŞ ERTUĞRUL 101.mp4", "Diziler/DİRİLİŞ 101.mp4", "Diziler/İSTANBUL HİKAYESİ 123.mkv", "Diziler/KİRALIK AŞK 101.mp4", "İstanbul 101.mkv",
		"Startup.com.mkv", "Startup.com (2001).mkv", "[2019].mkv", "().mkv", "-.mp4", "....mp4", " .mkv", "{x}.mkv", "[Group].mkv", "www.site.org.mkv", "_.mkv", "(2019).mkv", "2019.mkv", "[1080p].mkv", "().().mkv",
		"Filmer/spider-man 2002.avi", "Filmer/spider-man.2002.dvdrip.xvid.avi", "Filmer/wall-e.2008.720p.mkv", "Filmer/wall-e 2008.mkv", "Filmer/ant-man 2015.mkv", "Filmer/kon-tiki 2012.mkv", "Filmer/x-men 2000.avi", "Filmer/kick-ass.2010.720p.mkv", "Filmer/spider-man 720p.mp4", "Filmer/wall-e.mkv", "Filmer/9-1-1.mkv",
	} {
		p, i := try(s)
		if p != nil {
			fmt.Printf("CRASH  %-45s %v\n", s, p)
		} else {
			fmt.Printf("ok     %-45s %s %q y=%d S%dE%d\n", s, i.Kind, i.Title, i.Year, i.Season, i.Episode)
		}
	}
	parts := []string{"İ", "Ⱥ", "K", "ẞ", "a", "Show", "s", "e", "x", "1", "10", "101", "2019", " ", ".", "-", "_", "(", ")", "[", "]", "{", "}", "1080p", "x264", "Season", "Episode", "Staffel", "CD1", "www", "com", "tmdb-12", "&", "'", ",", "/", "é", "映", "S01", "E01", "1x01", "\xff", "第", "話", "cap.", "part"}
	r := rand.New(rand.NewSource(1))
	crash := map[string]string{}
	empty := map[string]bool{}
	n := 0
	stop := time.Now().Add(20 * time.Second)
	for time.Now().Before(stop) {
		var b strings.Builder
		for k := 1 + r.Intn(9); k > 0; k-- {
			b.WriteString(parts[r.Intn(len(parts))])
		}
		s := b.String() + ".mkv"
		n++
		p, i := try(s)
		if p != nil {
			key := fmt.Sprint(p)
			if o, ok := crash[key]; !ok || len(s) < len(o) {
				crash[key] = s
			}
		} else if strings.TrimSpace(i.Title) == "" && len(empty) < 25 {
			empty[s] = true
		}
	}
	fmt.Println("tried", n, "random names; kinds of crash:", len(crash))
	k := 0
	for e, s := range crash {
		if k++; k > 6 {
			break
		}
		fmt.Printf("  %q: %s\n", s, e)
	}
	fmt.Println("names that give an empty title:", len(empty))
	for s := range empty {
		fmt.Printf("  %q\n", s)
	}
}
