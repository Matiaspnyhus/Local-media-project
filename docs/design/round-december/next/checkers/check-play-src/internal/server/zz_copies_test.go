package server

import (
	"path/filepath"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
)

// A device that says of 4K that it is not smooth, and a film kept twice.
func TestZZTwoCopiesNotSmooth(t *testing.T) {
	phone := map[string]any{"containers": map[string]bool{"mp4": true, "matroska": true}, "video": map[string]bool{"h264": true, "hevc": true, "hevc10": true, "dovi5": false},
		"audio": map[string]bool{"aac": true, "ac3": true, "eac3": true}, "hls": true, "tall": map[string]bool{"h264": false, "hevc": false, "hevc10": false}, "pageFullscreen": true}
	stereo := sound("aac", "eng", "", true, false)
	for _, tc := range []struct {
		name         string
		converter    bool
		small, large []string
		about        string
	}{
		{"1080p H.264 plays as it is, 4K HDR HEVC, PC converts SDR only", true, []string{picture("h264", 8, 1920, 1080), stereo}, []string{picture("hevc", 10, 3840, 2160), stereo}, `color_transfer='smpte2084', codec_tag='hvc1'`},
		{"1080p HEVC plays as it is, 4K SDR, PC without converter", false, []string{picture("hevc", 8, 1920, 1080), stereo}, []string{picture("h264", 8, 3840, 2160), stereo}, ``},
		{"1080p H.264 plays as it is, 4K SDR, PC converts", true, []string{picture("h264", 8, 1920, 1080), stereo}, []string{picture("h264", 8, 3840, 2160), stereo}, ``},
	} {
		v := twoVersions(t)
		if tc.converter {
			m, err := hls.New("ffmpeg-is-not-run-here", filepath.Join(v.s.dataDir, "cache", "chunks"))
			if err != nil {
				t.Fatal(err)
			}
			v.s.hls, v.s.ffmpeg = m, "ffmpeg-is-not-run-here"
			zzPretend(v.env)
		}
		v.inspected(t, "1080p", "mp4", tc.small...)
		v.inspected(t, "2160p", "mp4", tc.large...)
		if tc.about != "" {
			if _, err := v.s.db.Exec(`UPDATE streams SET `+tc.about+` WHERE file_id=? AND kind='video'`, v.file["2160p"]); err != nil {
				t.Fatal(err)
			}
		}
		v.do("POST", "/api/capabilities", remote, v.c, phone)
		list, play := v.answers(t, v.c)
		t.Logf("%s:\n   list: the %s copy, %s/%s %q\n   Play: the %s copy, %s", tc.name, which(list.DurationMs), list.Playable, list.Method, list.Reasons, which(play.DurationMs), play.URL)
	}
}
