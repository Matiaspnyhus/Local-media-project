package server

import (
	"strings"
	"testing"
)

// A file of subtitles that is only a list of other files shows nothing of
// them: it is a file that could not be read (see package onefile).
func TestSubtitlesBesideAFilmCannotPointElsewhere(t *testing.T) {
	ffmpeg := needFFmpeg(t)
	e := filmWith(t, []string{`0,'video','h264',1,0,0,0,'',''`, `1,'audio','aac',1,0,0,0,'eng',''`}, map[string]string{
		"Track Film (2019).no.ass": "ffconcat version 1.0\nfile Other.srt\n",
		"Track Film (2019).en.ass": styled(readCaptions),
		"Other.srt":                "1\n00:00:01,000 --> 00:00:02,000\nWords of another file\n\n",
	})
	e.s.ffmpeg = ffmpeg
	asked := 0
	for _, s := range e.play(t).Subtitles {
		w := e.do("GET", s.URL, remote, e.c, nil)
		switch s.Language {
		case "no":
			if asked++; w.Code == 200 || strings.Contains(w.Body.String(), "another file") {
				t.Errorf("the list of other files: answered %d with\n%s", w.Code, w.Body)
			}
		case "en": // a real one, to see that this is the way they are asked for
			if asked++; w.Code != 200 || len(lacking(w.Body.String(), readCaptions)) > 0 {
				t.Errorf("the real one: answered %d with\n%s", w.Code, w.Body)
			}
		}
	}
	if asked != 2 {
		t.Errorf("%d of the two files were offered", asked)
	}
}
