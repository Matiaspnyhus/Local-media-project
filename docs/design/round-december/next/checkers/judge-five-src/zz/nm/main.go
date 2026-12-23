package main

import (
	"bufio"
	"fmt"
	"os"

	"github.com/Matiaspnyhus/Local-media-project/internal/naming"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Printf("%-75s CRASH %v\n", sc.Text(), r)
				}
			}()
			i := naming.Parse(sc.Text())
			if i.Kind == naming.Episode {
				fmt.Printf("%-75s show %q (%d) S%d E%d-%d\n", sc.Text(), i.Title, i.Year, i.Season, i.Episode, i.EpisodeEnd)
			} else {
				fmt.Printf("%-75s film %q (%d)\n", sc.Text(), i.Title, i.Year)
			}
		}()
	}
}
