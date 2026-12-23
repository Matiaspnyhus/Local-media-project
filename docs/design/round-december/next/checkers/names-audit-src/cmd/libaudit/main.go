// An audit tool in a private copy of the code: makes files with the given
// names, scans them with the real scan, and prints what the library holds.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

func main() {
	list, work := os.Args[1], os.Args[2]
	media := filepath.Join(work, "media")
	f, _ := os.Open(list)
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		full := filepath.Join(media, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte("a file called "+p), 0o644)
		n++
	}
	d, err := db.Open(filepath.Join(work, "data"))
	if err != nil {
		panic(err)
	}
	defer d.Close()
	lib, err := library.Add(d, media)
	if err != nil {
		d.QueryRow(`SELECT id FROM libraries`).Scan(&lib)
	}
	res, err := library.Scan(d, lib)
	fmt.Printf("files made: %d; scan says %+v %v\n", n, res, err)
	Print(d)
}
