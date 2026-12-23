package library

import (
	"path"
	"strings"
)

var subtitleExt = map[string]string{".srt": "srt", ".vtt": "vtt", ".ass": "ass", ".ssa": "ssa", ".sub": "sub"}

// beside is a subtitle file that sits next to a video, and what its name
// says about it.
type beside struct {
	name, format, language string
	forced                 bool
}

// subtitlesBeside sorts the subtitle files of one folder to the videos in
// it: "Film.srt", "Film.en.srt" and "Film.en.forced.srt" belong to
// "Film.mkv", whichever letters are capitals. A name is only ever cut at
// its own full stops. (It used to be cut at the length of the video's name,
// and a letter such as the Turkish İ takes more bytes than the I that
// stands for it in the subtitle's name: that cut lay beyond the end of the
// name, and ended the program.)
func subtitlesBeside(videos, subtitles []string) map[string][]beside {
	byStem := make(map[string][]string, len(videos))
	for _, v := range videos {
		stem := strings.ToLower(strings.TrimSuffix(v, path.Ext(v)))
		byStem[stem] = append(byStem[stem], v)
	}
	out := map[string][]beside{}
	for _, name := range subtitles {
		ext := path.Ext(name)
		stem, after := name[:len(name)-len(ext)], ""
		for {
			for _, v := range byStem[strings.ToLower(stem)] {
				out[v] = append(out[v], besideFrom(name, strings.ToLower(ext), after))
			}
			dot := strings.LastIndexByte(stem, '.')
			if dot < 0 {
				break
			}
			stem, after = stem[:dot], stem[dot+1:]+"."+after
		}
	}
	return out
}

// besideFrom reads what stands between the video's name and the ending:
// "en.forced".
func besideFrom(name, ext, middle string) beside {
	b := beside{name: name, format: subtitleExt[ext]}
	for _, part := range strings.Split(strings.ToLower(strings.Trim(middle, ".")), ".") {
		switch {
		case part == "forced":
			b.forced = true
		case part == "sdh" || part == "cc" || part == "hi" || part == "default" || part == "":
		case b.language == "" && len(part) <= 8:
			b.language = part
		}
	}
	return b
}
