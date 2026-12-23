package library

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestSubtitlesBesideTheirVideos(t *testing.T) {
	videos := []string{"Film.mkv", "Film.en.mkv", "Another Film (2010).mp4", "İyi Yolculuk (2001).mp4", "GROẞE FAHRT.mkv", "Caf\xe9.mkv"}
	subtitles := []string{
		"Film.srt", "film.EN.srt", "Film.no.forced.srt", "FILM.sdh.default.ass", "Films.srt", "Film 2.srt",
		"Another Film (2010).norwegian bokmaal.srt", "Another Film (2010)..da.vtt",
		"Iyi Yolculuk (2001).srt", // the film's name takes a byte more: this one ended the program
		"iyi yolculuk (2001).tr.srt", "große fahrt.de.srt", "Caf\xe9.fr.srt", "x.srt", ".srt", "Unknown.srt",
	}
	var got []string
	for video, files := range subtitlesBeside(videos, subtitles) {
		for _, f := range files {
			got = append(got, fmt.Sprintf("%q: %q %s %q %v", video, f.name, f.format, f.language, f.forced))
		}
	}
	want := []string{
		`"Film.mkv": "Film.srt" srt "" false`,
		`"Film.mkv": "film.EN.srt" srt "en" false`,
		`"Film.en.mkv": "film.EN.srt" srt "" false`,
		`"Film.mkv": "Film.no.forced.srt" srt "no" true`,
		`"Film.mkv": "FILM.sdh.default.ass" ass "" false`,
		`"Another Film (2010).mp4": "Another Film (2010).norwegian bokmaal.srt" srt "" false`,
		`"Another Film (2010).mp4": "Another Film (2010)..da.vtt" vtt "da" false`,
		`"İyi Yolculuk (2001).mp4": "Iyi Yolculuk (2001).srt" srt "" false`,
		`"İyi Yolculuk (2001).mp4": "iyi yolculuk (2001).tr.srt" srt "tr" false`,
		`"GROẞE FAHRT.mkv": "große fahrt.de.srt" srt "de" false`,
		`"Caf\xe9.mkv": "Caf\xe9.fr.srt" srt "fr" false`,
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The whole look, with the two names that used to end the program, and
// with one that nobody has thought of yet: whatever a name does to the
// recogniser, that file alone is left out, and its name is reported.
func TestOneUnluckyNameDoesNotStopALook(t *testing.T) {
	media := t.TempDir()
	write(t, filepath.Join(media, "İyi Yolculuk (2001).mp4"), "a film")
	write(t, filepath.Join(media, "Iyi Yolculuk (2001).srt"), "its subtitles")
	films := 3
	// (A Mac's disk takes no name that is not proper text.)
	if err := os.WriteFile(filepath.Join(media, "Caf\xe9 101.mp4"), []byte("a clip"), 0o600); err != nil {
		films--
	}
	write(t, filepath.Join(media, "Unlucky (2003).mkv"), "a film with a name that upsets the program")
	write(t, filepath.Join(media, "Quiet Orchard (2004).mkv"), "another film")
	recognise := parseName
	parseName = func(rel string) (info info) {
		if strings.HasPrefix(rel, "Unlucky") {
			panic("a fault nobody has thought of yet")
		}
		return recognise(rel)
	}
	t.Cleanup(func() { parseName = recognise })
	d := open(t)
	lib, _ := Add(d, media)
	res, err := Scan(d, lib)
	if err != nil || res.Added != films || res.Total != films {
		t.Fatalf("%+v %v, want the %d other films", res, err, films)
	}
	if len(res.LeftOut) != 1 || res.LeftOut[0] != "Unlucky (2003).mkv" {
		t.Errorf("left out %q, want the one film by its name", res.LeftOut)
	}
	if n := count(t, d, `SELECT count(*) FROM sidecars s JOIN files f ON f.id=s.file_id WHERE f.rel_path LIKE '%yi Yolculuk%'`); n != 1 {
		t.Errorf("the film has %d subtitle files, want 1", n)
	}
	// Once the program has learned to read the name, the film is there.
	parseName = recognise
	if res, err = Scan(d, lib); err != nil || res.Added != 1 || len(res.LeftOut) != 0 {
		t.Errorf("after the repair: %+v %v", res, err)
	}
}
