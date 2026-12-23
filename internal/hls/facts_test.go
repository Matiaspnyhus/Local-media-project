package hls

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// What ffprobe answered, recorded, for a few kinds of file. The parser is
// tested on these without running anything.
const (
	// A film as most are: Matroska, 23.976 frames a second. Its sound starts
	// a few thousandths of a second before the picture, which is where the
	// file's own clock starts.
	probedFilm = `{"packets":[{"pts_time":"0.000000"}],"programs":[],"streams":[{"width":1920,"height":800,"sample_aspect_ratio":"1:1",
		"field_order":"progressive","color_space":"bt709","r_frame_rate":"24000/1001","avg_frame_rate":"24000/1001","start_time":"0.000000",
		"tags":{"DURATION":"01:52:25.025000000"}}],"format":{"format_name":"matroska,webm","start_time":"-0.005000","duration":"6745.030000"}}`
	// A TV recording: MPEG-TS lists the picture twice (once under its
	// programme), starts its clock anywhere, and attaches empty notes.
	probedRecording = `{"packets":[{"pts_time":"36001.440000","side_data_list":[{}]}],
		"programs":[{"streams":[{"width":720,"height":576,"sample_aspect_ratio":"64:45","field_order":"tt","r_frame_rate":"50/1","avg_frame_rate":"25/1",
		"start_time":"36001.440000","duration":"3600.000000","side_data_list":[{}]}]}],
		"streams":[{"width":720,"height":576,"sample_aspect_ratio":"64:45","field_order":"tt","r_frame_rate":"50/1","avg_frame_rate":"25/1",
		"start_time":"36001.440000","duration":"3600.000000","side_data_list":[{}]}],
		"format":{"format_name":"mpegts","start_time":"36001.429978","duration":"3600.010022"}}`
	// A phone's video: MP4, filmed upright so stored on its side, and at a
	// rate that is 30 frames a second on a good day.
	probedPhone = `{"packets":[{"pts_time":"0.000000"}],"programs":[],"streams":[{"width":1920,"height":1080,"sample_aspect_ratio":"1:1",
		"color_space":"bt709","field_order":"progressive","r_frame_rate":"30/1","avg_frame_rate":"163830/5987","start_time":"0.000000","duration":"59.870000",
		"tags":{},"side_data_list":[{"rotation":-90}]}],"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","start_time":"0.000000","duration":"59.904000"}}`
	// The three above are answers to the question in its short form, without
	// the notes and the first frame (see ProbePicture). In the ones below
	// packets and frames come in one list, which has another name.
	//
	// HDR10, which says so on the file and on its frames.
	probedHDR = `{"packets_and_frames":[{"type":"packet","pts_time":"0.000000"},{"type":"frame","pix_fmt":"yuv420p10le","interlaced_frame":0,"top_field_first":0,
		"color_range":"tv","color_space":"bt2020nc","color_primaries":"bt2020","color_transfer":"smpte2084","side_data_list":[
		{"side_data_type":"H.26[45] User Data Unregistered SEI message"},{"side_data_type":"Mastering display metadata"},{"side_data_type":"Content light level metadata"}]}],
		"programs":[],"stream_groups":[],"streams":[{"codec_name":"hevc","width":3840,"height":2160,"sample_aspect_ratio":"1:1","pix_fmt":"yuv420p10le","color_range":"tv",
		"color_space":"bt2020nc","color_transfer":"smpte2084","color_primaries":"bt2020","field_order":"progressive","r_frame_rate":"24000/1001","avg_frame_rate":"24000/1001",
		"start_time":"0.000000","tags":{"DURATION":"00:00:12.012000000"}}],"format":{"format_name":"matroska,webm","start_time":"0.000000","duration":"12.012000"}}`
	// Dolby Vision profile 5, which says nothing else about its colours.
	probedDolby = `{"packets_and_frames":[{"type":"packet","pts_time":"0.000000"},{"type":"frame","pix_fmt":"yuv420p10le","interlaced_frame":0,"top_field_first":0,
		"color_range":"pc","side_data_list":[{"side_data_type":"H.26[45] User Data Unregistered SEI message"},{"side_data_type":"Dolby Vision RPU Data"},
		{"side_data_type":"Dolby Vision Metadata","components":[{"pieces":[{}]},{"pieces":[{}]},{"pieces":[{}]}]}]}],"programs":[],"stream_groups":[],
		"streams":[{"codec_name":"hevc","width":640,"height":360,"pix_fmt":"yuv420p10le","color_range":"pc","r_frame_rate":"24/1","avg_frame_rate":"24/1",
		"start_time":"0.000000","duration":"0.208333","tags":{},"side_data_list":[{"dv_profile":5,"dv_bl_signal_compatibility_id":0}]}],
		"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","start_time":"0.000000","duration":"0.208333"}}`
	// A camcorder's tape in an AVI file. The file says nothing of its
	// frames being made up of half-pictures; the frames do.
	probedTape = `{"packets_and_frames":[{"type":"packet","pts_time":"0.000000"},{"type":"frame","pix_fmt":"yuv420p","interlaced_frame":1,"top_field_first":0}],
		"programs":[],"stream_groups":[],"streams":[{"codec_name":"dvvideo","width":720,"height":576,"sample_aspect_ratio":"16:15","pix_fmt":"yuv420p","r_frame_rate":"25/1",
		"avg_frame_rate":"25/1","start_time":"0.000000","duration":"2.000000"}],"format":{"format_name":"avi","start_time":"0.000000","duration":"2.000000"}}`
)

func TestPictureFactsAreReadFromWhatFfprobeSays(t *testing.T) {
	f, end, err := parsePicture([]byte(probedFilm))
	want := PictureFacts{StartMs: 0, ContainerStartMs: -5, EndMs: 6745025, RateNum: 24000, RateDen: 1001,
		Width: 1920, Height: 800, SarNum: 1, SarDen: 1, FieldOrder: "progressive", Matrix: "bt709", Format: "matroska,webm"}
	if err != nil || f != want || end != 6745025 {
		t.Errorf("a film:\n got %+v, picture ends %d (%v)\nwant %+v, picture ends 6745025", f, end, err, want)
	}
	if !f.Indexed() || f.LeadMs() != 2000 {
		t.Errorf("a Matroska film: lists its key frames %v, lead-in %d ms; want true and 2000", f.Indexed(), f.LeadMs())
	}

	f, end, err = parsePicture([]byte(probedRecording))
	want = PictureFacts{StartMs: 36001440, ContainerStartMs: 36001430, EndMs: 39601440, RateNum: 25, RateDen: 1,
		Width: 720, Height: 576, SarNum: 64, SarDen: 45, FieldOrder: "tt", Format: "mpegts"}
	if err != nil || f != want || end != 39601440 {
		t.Errorf("a recording:\n got %+v, picture ends %d (%v)\nwant %+v, picture ends 39601440", f, end, err, want)
	}
	// Where a jump does not land on a key frame, the lead-in goes by how
	// far apart they were found to be: at least 2 seconds, at most 15, and
	// 15 when nothing was found.
	for gap, lead := range map[int64]int64{0: 15000, 480: 2000, 1500: 2000, 1501: 2001, 6000: 6500, 14500: 15000, 30000: 15000} {
		f.KeyGapMs = gap
		if f.Indexed() || f.LeadMs() != lead {
			t.Errorf("a recording with key frames %d ms apart: lead-in %d ms, want %d", gap, f.LeadMs(), lead)
		}
	}

	f, end, err = parsePicture([]byte(probedPhone))
	want = PictureFacts{StartMs: 0, ContainerStartMs: 0, EndMs: 59904, RateNum: 30, RateDen: 1,
		Width: 1920, Height: 1080, SarNum: 1, SarDen: 1, Rotation: 270, FieldOrder: "progressive", Matrix: "bt709", Format: "mov,mp4,m4a,3gp,3g2,mj2"}
	if err != nil || f != want || end != 59870 {
		t.Errorf("a phone's video:\n got %+v, picture ends %d (%v)\nwant %+v, picture ends 59870", f, end, err, want)
	}
	// It is turned upright before it is scaled, so it comes out upright, and
	// as large as it is.
	if w, h := f.Size(1080); w != 1080 || h != 1920 {
		t.Errorf("a phone's upright video comes out %d by %d, want 1080 by 1920", w, h)
	}
	// The facts survive being stored and read back.
	stored, _ := json.Marshal(want)
	var back PictureFacts
	if err := json.Unmarshal(stored, &back); err != nil || back != want {
		t.Errorf("stored as %s and read back as %+v (%v)", stored, back, err)
	}
}

// What the first frame says about its colours and its half-pictures, and the
// note about Dolby Vision.
func TestPictureFactsFromTheFirstFrame(t *testing.T) {
	const mp4 = "mov,mp4,m4a,3gp,3g2,mj2"
	for _, c := range []struct {
		name, answer string
		want         PictureFacts
	}{
		{"HDR10", probedHDR, PictureFacts{EndMs: 12012, Codec: "hevc", Pixels: "yuv420p10le", RateNum: 24000, RateDen: 1001, Width: 3840, Height: 2160, SarNum: 1, SarDen: 1,
			FieldOrder: "progressive", Range: "tv", Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "smpte2084", Format: "matroska,webm"}},
		{"Dolby Vision 5", probedDolby, PictureFacts{EndMs: 208, Codec: "hevc", Pixels: "yuv420p10le", RateNum: 24, RateDen: 1, Width: 640, Height: 360, SarNum: 1, SarDen: 1,
			Range: "pc", DoVi: 5, Format: mp4}},
		// The profile was lost from the file. Its frames have the notes.
		{"Dolby Vision 5 that only its frames tell of", strings.Replace(probedDolby, `{"dv_profile":5,"dv_bl_signal_compatibility_id":0}`, `{}`, 1),
			PictureFacts{EndMs: 208, Codec: "hevc", Pixels: "yuv420p10le", RateNum: 24, RateDen: 1, Width: 640, Height: 360, SarNum: 1, SarDen: 1, Range: "pc", DoVi: 5, Format: mp4}},
		{"a camcorder's tape", probedTape, PictureFacts{EndMs: 2000, Codec: "dvvideo", Pixels: "yuv420p", RateNum: 25, RateDen: 1, Width: 720, Height: 576, SarNum: 16, SarDen: 15,
			FieldOrder: "bb", Format: "avi"}},
	} {
		f, _, err := parsePicture([]byte(c.answer))
		if err != nil || f != c.want {
			t.Errorf("%s:\n got %+v (%v)\nwant %+v", c.name, f, err, c.want)
		}
		stored, _ := json.Marshal(f)
		var back PictureFacts
		if err := json.Unmarshal(stored, &back); err != nil || back != f {
			t.Errorf("%s: stored as %s and read back as %+v (%v)", c.name, stored, back, err)
		}
	}

	// A frame, and the file around it. What the frame says counts, and what
	// the file says fills the gaps.
	answer := func(frame, stream string) []byte {
		return []byte(`{"packets_and_frames":[{"type":"packet","pts_time":"0"},{"type":"frame","interlaced_frame":0` + frame + `},{"type":"frame","color_space":"fcc","interlaced_frame":1}],
			"streams":[{"width":1920,"height":1080,"start_time":"0"` + stream + `}],"format":{"format_name":"x"}}`)
	}
	const hdr = `,"color_range":"tv","color_space":"bt2020nc","color_primaries":"bt2020","color_transfer":"smpte2084"`
	const none = `,"color_range":"unknown","color_space":"unknown","color_primaries":"reserved","color_transfer":"unknown"`
	for _, c := range []struct {
		what, frame, stream                  string
		rng, matrix, primaries, transfer     string
		fieldOrder, pixels                   string
		dovi, base                           int
		wantLight                            Light
		wantInterlaced, wantPossiblyHalfPics bool
	}{
		{"HDR that only the frames tell of", hdr, "", "tv", "bt2020nc", "bt2020", "smpte2084", "", "", 0, 0, PQ, false, true},
		{"HDR that only the file tells of", "", hdr, "tv", "bt2020nc", "bt2020", "smpte2084", "", "", 0, 0, PQ, false, true},
		{"the same, with frames that say they do not know", none, hdr, "tv", "bt2020nc", "bt2020", "smpte2084", "", "", 0, 0, PQ, false, true},
		{"some of it here and some of it there", `,"color_space":"bt2020nc","color_transfer":"arib-std-b67"`, `,"color_primaries":"bt2020","color_range":"tv","color_transfer":"bt709"`,
			"tv", "bt2020nc", "bt2020", "arib-std-b67", "", "", 0, 0, HLG, false, true},
		{"nothing anywhere", none, none, "", "", "", "", "", "", 0, 0, NormalLight, false, true},
		// Television's HDR, which says on its frames that it is none.
		{"HLG that the first frame does not know of yet", `,"color_space":"bt2020nc","color_primaries":"bt2020","color_transfer":"bt2020-10"`, `,"color_transfer":"arib-std-b67"`,
			"", "bt2020nc", "bt2020", "arib-std-b67", "", "", 0, 0, HLG, false, true},
		{"wide colour without HDR", `,"color_transfer":"bt2020-10"`, `,"color_transfer":"bt2020-10"`, "", "", "", "bt2020-10", "", "", 0, 0, NormalLight, false, true},
		{"a frame that knows it is ordinary, in a file that says HLG", `,"color_transfer":"bt709"`, `,"color_transfer":"arib-std-b67"`, "", "", "", "bt709", "", "", 0, 0, NormalLight, false, true},
		{"half-pictures, though the file says otherwise", `,"interlaced_frame":1,"top_field_first":1`, `,"field_order":"progressive"`, "", "", "", "", "tt", "", 0, 0, NormalLight, true, true},
		{"half-pictures whose order the file knows better", `,"interlaced_frame":1,"top_field_first":1`, `,"field_order":"tb"`, "", "", "", "", "tb", "", 0, 0, NormalLight, true, true},
		{"numbers written as text", `,"interlaced_frame":"1","top_field_first":"0"`, `,"side_data_list":[{"dv_profile":"8","dv_bl_signal_compatibility_id":"4"}]`, "", "", "", "", "bb", "", 8, 4, HLG, true, true},
		{"what an iPhone records", hdr, `,"codec_name":"hevc","side_data_list":[{"dv_profile":8,"dv_bl_signal_compatibility_id":4},{"rotation":-90}]`, "tv", "bt2020nc", "bt2020", "smpte2084", "", "", 8, 4, PQ, false, false},
		{"a profile there is not", "", `,"side_data_list":[{"dv_profile":0},{"dv_profile":1e9},{"dv_profile":"x"},{"dv_profile":-5}]`, "", "", "", "", "", "", 0, 0, NormalLight, false, true},
		{"Dolby Vision's notes on frames that say they are HDR10", hdr + `,"side_data_list":[{"side_data_type":"Dolby Vision RPU Data"}]`, "", "tv", "bt2020nc", "bt2020", "smpte2084", "", "", 0, 0, PQ, false, true},
		{"the frame knows better what its pixels are", `,"pix_fmt":"yuvj420p"`, `,"pix_fmt":"yuv420p"`, "", "", "", "", "", "yuvj420p", 0, 0, NormalLight, false, true},
		{"a picture stored as RGB", `,"pix_fmt":"gbrp","color_space":"gbr"`, "", "", "gbr", "", "", "", "gbrp", 0, 0, NormalLight, false, false},
		{"a word far too long to be one", `,"color_space":"` + strings.Repeat("x", 40) + `"`, "", "", "", "", "", "", "", 0, 0, NormalLight, false, true},
	} {
		f, _, err := parsePicture(answer(c.frame, c.stream))
		if err != nil || f.Range != c.rng || f.Matrix != c.matrix || f.Primaries != c.primaries || f.Transfer != c.transfer || f.FieldOrder != c.fieldOrder || f.Pixels != c.pixels || f.DoVi != c.dovi || f.DoViBase != c.base {
			t.Errorf("%s: read as %+v (%v)", c.what, f, err)
		}
		if f.Colour().Light != c.wantLight || f.Interlaced() != c.wantInterlaced || f.mayInterlace() != c.wantPossiblyHalfPics {
			t.Errorf("%s: light of kind %d, half-pictures %v, possibly %v; want %d, %v, %v", c.what, f.Colour().Light, f.Interlaced(), f.mayInterlace(), c.wantLight, c.wantInterlaced, c.wantPossiblyHalfPics)
		}
	}
	// HDR10's notes, on a frame that says nothing else.
	const notes = `,"side_data_list":[{"side_data_type":"H.26[45] User Data Unregistered SEI message"},{"side_data_type":"Mastering display metadata"}]`
	for _, c := range []struct {
		what, frame string
		f           PictureFacts
		want        string
	}{
		{"HDR10's notes and no other word", notes, PictureFacts{Pixels: "yuv420p10le"}, "smpte2084"},
		{"how bright it gets", `,"side_data_list":[{"side_data_type":"Content light level metadata"}]`, PictureFacts{Pixels: "yuv422p12le"}, "smpte2084"},
		{"HDR10+'s notes", `,"side_data_list":[{"side_data_type":"HDR Dynamic Metadata SMPTE2094-40 (HDR10+)"}]`, PictureFacts{Pixels: "yuv420p10le"}, "smpte2084"},
		{"other notes", `,"side_data_list":[{"side_data_type":"ATSC A53 Part 4 Closed Captions"}]`, PictureFacts{Pixels: "yuv420p10le"}, ""},
		{"no notes", "", PictureFacts{Pixels: "yuv420p10le"}, ""},
		{"notes left over in a film with 8 bits", notes, PictureFacts{Pixels: "yuv420p"}, ""},
		{"notes left over in a film that says it is ordinary", notes, PictureFacts{Pixels: "yuv420p10le", Transfer: "bt709"}, "bt709"},
		{"television's HDR with such notes", notes, PictureFacts{Pixels: "yuv420p10le", Transfer: "arib-std-b67"}, "arib-std-b67"},
		{"Dolby Vision, which has a number for what is under it", notes, PictureFacts{Pixels: "yuv420p10le", DoVi: 8, DoViBase: 4}, ""},
	} {
		f := c.f
		if f.notesSay(answer(c.frame, "")); f.Transfer != c.want {
			t.Errorf("%s: the transfer is %q, want %q", c.what, f.Transfer, c.want)
		}
	}
	// Formats that never have two half-pictures in a frame, and a picture
	// that is turned before anything could be done about them.
	for _, codec := range []string{"hevc", "vvc", "av1", "vp8", "vp9"} {
		if (PictureFacts{Codec: codec}).mayInterlace() {
			t.Errorf("a film in %s is taken to have half-pictures", codec)
		}
	}
	// Nor pictures in nothing but grey, or of a few lines or columns.
	for what, c := range map[string]struct {
		f    PictureFacts
		want bool
	}{
		"in grey":                        {PictureFacts{Pixels: "gray", Width: 640, Height: 480}, false},
		"in grey of 10 bits":             {PictureFacts{Pixels: "gray10le", Width: 640, Height: 480}, false},
		"of 14 lines":                    {PictureFacts{Pixels: "yuv420p", Width: 640, Height: 14}, false},
		"of 14 columns":                  {PictureFacts{Pixels: "yuv420p", Width: 14, Height: 640}, false},
		"of 16 by 16":                    {PictureFacts{Pixels: "yuv420p", Width: 16, Height: 16}, true},
		"of which the size is not known": {PictureFacts{Pixels: "yuv420p"}, true},
	} {
		if got := c.f.mayInterlace(); got != c.want {
			t.Errorf("a picture %s: half-pictures are made whole: %v, want %v", what, got, c.want)
		}
	}
	for turn, want := range map[int]bool{0: true, 90: false, 180: false, 270: false} {
		if f := (PictureFacts{Codec: "h264", Rotation: turn}); f.mayInterlace() != want {
			t.Errorf("a film turned by %d degrees: half-pictures are made whole: %v, want %v", turn, !want, want)
		}
	}
}

// Kept facts are looked up again when their number is another. So the number
// must go up with every change to what is found: this list is what goes with
// the number below it, and a change to one is a change to both.
func TestTheFactsGoUpInNumberWhenTheyChange(t *testing.T) {
	const version, found = 2, "start last containerStart end codec pixels rateNum rateDen halfTicks width height sarNum sarDen rotation cutLines fieldOrder range matrix primaries transfer dovi doviBase format keyGap soundLasts"
	var names []string
	for of, n := reflect.TypeOf(PictureFacts{}), 0; n < of.NumField(); n++ {
		name, _, _ := strings.Cut(of.Field(n).Tag.Get("json"), ",")
		names = append(names, name)
	}
	if got := strings.Join(names, " "); got != found || FactsVersion != version {
		t.Errorf("version %d of the facts is\n%s\nand here is version %d:\n%s\nWhen the facts change, raise FactsVersion, and write both down here.", version, found, FactsVersion, got)
	}
}

func TestPictureFactsFromOddAnswers(t *testing.T) {
	stream := func(fields string) string {
		return `{"streams":[{"width":640,"height":480,` + fields + `}],"format":{"format_name":"avi","start_time":"0.000000","duration":"10.000000"}}`
	}
	// Things a file may leave out, or say in a way that means nothing. None
	// of it stops the film from being converted.
	f, end, err := parsePicture([]byte(stream(`"sample_aspect_ratio":"N/A","field_order":"unknown","color_space":"unknown","r_frame_rate":"0/0","avg_frame_rate":"0/0","start_time":"0.080000","duration":"N/A"`)))
	if err != nil || f.SarNum != 1 || f.SarDen != 1 || f.FieldOrder != "" || f.Matrix != "" || f.RateNum != 25 || f.RateDen != 1 || f.StartMs != 80 || f.EndMs != 10000 || end != 0 || f.Rotation != 0 {
		t.Errorf("a file that says little: %+v, picture ends %d (%v)", f, end, err)
	}
	for sar, want := range map[string][2]int{"0:1": {1, 1}, "1:0": {1, 1}, "-4:3": {1, 1}, "8:9": {8, 9}, "16:15": {16, 15}, "4/3": {4, 3}, "": {1, 1}, "x:y": {1, 1}, "100000:1": {1, 1}} {
		f, _, err := parsePicture([]byte(stream(`"sample_aspect_ratio":"` + sar + `","start_time":"0"`)))
		if err != nil || f.SarNum != want[0] || f.SarDen != want[1] {
			t.Errorf("a pixel shape given as %q was read as %d:%d (%v), want %d:%d", sar, f.SarNum, f.SarDen, err, want[0], want[1])
		}
	}
	for turn, want := range map[string]int{"90": 90, "-90": 270, "180": 180, "-180": 180, "270": 90 + 180, "0": 0, "-0": 0, "89.6": 90, "360": 0, "1e9": 0,
		`"-90"`: 270, `"90.000"`: 90, `"sideways"`: 0, `null`: 0, `true`: 0, `[90]`: 0, `{"degrees":90}`: 0} {
		f, _, err := parsePicture([]byte(stream(`"start_time":"0","side_data_list":[{},{"rotation":` + turn + `}]`)))
		if err != nil || f.Rotation != want {
			t.Errorf("a picture turned by %s was read as turned by %d (%v), want %d", turn, f.Rotation, err, want)
		}
	}
	// Edges that are not to be seen.
	for note, want := range map[string][2]int{
		`"crop_top":60,"crop_bottom":60,"crop_left":0,"crop_right":0`: {640, 360}, `"crop_left":8,"crop_right":"8"`: {624, 480}, `"crop_top":1`: {640, 479},
		`"crop_top":240,"crop_bottom":240`: {640, 480}, `"crop_left":4294967295`: {640, 480}, `"crop_top":-20,"crop_left":null,"crop_right":"wide"`: {640, 480},
	} {
		f, _, err := parsePicture([]byte(stream(`"start_time":"0","side_data_list":[{"rotation":90},{` + note + `}]`)))
		if err != nil || f.Width != want[0] || f.Height != want[1] || f.CutLines != 480-want[1] || f.Rotation != 90 {
			t.Errorf("a picture with the note %s was read as %d by %d, with %d lines cut off, turned by %d (%v), want %v", note, f.Width, f.Height, f.CutLines, f.Rotation, err, want)
		}
	}
	// No start given for the picture: the first frame stored says it.
	f, _, err = parsePicture([]byte(`{"packets":[{"pts_time":"0.042000"}],"streams":[{"width":640,"height":480,"start_time":"N/A"}],"format":{"format_name":"avi"}}`))
	if err != nil || f.StartMs != 42 || f.EndMs != 0 {
		t.Errorf("a file that does not say when its picture starts: %+v (%v)", f, err)
	}
	// Nor where its own clock starts: then ffmpeg does not know either, and
	// takes the times it is told to jump to as they stand.
	if f.ContainerStartMs != 0 {
		t.Errorf("a file that does not say where its clock starts is taken to start it at %d ms, want 0", f.ContainerStartMs)
	}
	// Where a file ends. Most state a length, to be counted from where the
	// clock starts; what stands in a Matroska file is where it ends, counted
	// from zero, if ffmpeg wrote it, and the length if others did. That is
	// one and the same when the clock starts at zero, or as good as.
	for _, c := range []struct {
		format, start, length string
		pictureMs, want       int64
	}{
		{"mpegts", "36001.429978", "3600.010022", 36001440, 39601440},
		{"matroska,webm", "0.000000", "12.012000", 0, 12012},
		{"matroska,webm", "-0.005000", "6745.030000", 0, 6745025},
		{"matroska,webm", "5.042000", "25.073000", 5042, 25073},               // twenty seconds of film
		{"matroska,webm", "36000.042000", "36020.073000", 36000042, 36020073}, // the same, ten hours in
		{"matroska,webm", "36000.042000", "20.031000", 36000042, 36020073},    // the length is noted, not the end
		{"mov,mp4,m4a,3gp,3g2,mj2", "5.042000", "20.031000", 5042, 25073},
		{"avi", "N/A", "10.000000", 0, 10000},
		{"matroska,webm", "N/A", "36060.000000", 36000000, 36060000}, // no start, but an end
		{"matroska,webm", "N/A", "60.000000", 36000000, 36060000},    // no start and a length
		{"matroska,webm", "0", "N/A", 0, 0},
	} {
		f, _, err := parsePicture([]byte(fmt.Sprintf(`{"packets":[{"pts_time":"%f"}],"streams":[{"width":640,"height":480}],"format":{"format_name":"%s","start_time":"%s","duration":"%s"}}`,
			float64(c.pictureMs)/1000, c.format, c.start, c.length)))
		if err != nil || f.EndMs != c.want {
			t.Errorf("a %s file that starts at %s and states %s: ends at %d ms (%v), want %d", c.format, c.start, c.length, f.EndMs, err, c.want)
		}
	}
	// A Matroska file notes each track's length as a time of day, counted
	// from zero. Only one that reads as such is believed.
	for tag, want := range map[string]int64{"00:00:15.000000000": 15000, "01:52:25.025000000": 6745025, "00:00:15": 15000, "15": 0, "00:61:00.0": 0, "a:b:c": 0, "-1:00:00.0": 0, "": 0} {
		_, end, err := parsePicture([]byte(stream(`"start_time":"0.5","tags":{"DURATION":"` + tag + `"}`)))
		if err != nil || end != want {
			t.Errorf("a picture track whose length is noted as %q is taken to end at %d ms (%v), want %d", tag, end, err, want)
		}
	}
	// Answers that are no use at all are refused, with a reason.
	for _, bad := range []string{``, `{`, `[]`, `null`, `{}`, `{"streams":[]}`, `{"streams":[{"width":0,"height":480,"start_time":"0"}]}`,
		`{"streams":[{"width":640,"height":-1,"start_time":"0"}]}`, `{"streams":[{"width":640000,"height":480,"start_time":"0"}]}`,
		`{"streams":[{"width":640,"height":480}]}`, `{"streams":[{"width":640,"height":480,"start_time":"NaN"}]}`,
		`{"streams":[{"width":"640","height":480,"start_time":"0"}]}`} {
		if f, _, err := parsePicture([]byte(bad)); err == nil {
			t.Errorf("the answer %q was read as %+v", bad, f)
		}
	}
}

func TestFrameRatesAreSnappedToTheUsualOnes(t *testing.T) {
	for _, c := range []struct {
		avg, base string
		num, den  int64
	}{
		{"24000/1001", "24000/1001", 24000, 1001},
		{"24/1", "24/1", 24, 1},
		{"25/1", "25/1", 25, 1},
		{"30000/1001", "30000/1001", 30000, 1001},
		{"30/1", "30/1", 30, 1},
		{"50/1", "50/1", 50, 1},
		{"60000/1001", "60000/1001", 60000, 1001},
		{"60/1", "60/1", 60, 1},
		// As files really state them: nearly, not exactly.
		{"2997/125", "24000/1001", 24000, 1001},
		{"19001/317", "60/1", 60000, 1001},
		{"359/12", "30/1", 30000, 1001},
		// TV with half-pictures: the average is frames, the base rate fields.
		{"25/1", "50/1", 25, 1},
		{"30000/1001", "60000/1001", 30000, 1001},
		// Uneven recordings average below their real rate.
		{"163830/5987", "30/1", 30, 1},
		{"24/1", "30/1", 24, 1}, // but an average that is itself a usual rate is believed
		{"2743/100", "90000/1", 30000, 1001},
		// Slow and fast ones keep an even pace: each frame shown twice, or
		// every second one shown.
		{"15/1", "15/1", 30, 1},
		{"25/2", "25/2", 25, 1},
		{"12/1", "12/1", 24, 1},
		{"10/1", "10/1", 30, 1},
		{"120/1", "120/1", 60, 1},
		{"100/1", "100/1", 50, 1},
		{"120000/1001", "120000/1001", 60000, 1001},
		{"48/1", "48/1", 24, 1},
		// Anything else: the nearest.
		{"17/1", "17/1", 24000, 1001},
		{"1000/1", "1000/1", 60, 1},
		{"1/1", "1/1", 24000, 1001},
		// Nothing stated, or nonsense.
		{"0/0", "25/1", 25, 1},
		{"0/0", "0/0", 25, 1},
		{"", "", 25, 1},
		{"x", "-30/1", 25, 1},
		{"1/0", "30/0", 25, 1},
	} {
		if num, den := snapRate(rate(c.avg), rate(c.base)); num != c.num || den != c.den {
			t.Errorf("a picture at %q frames a second (counted in %q) is converted at %d/%d, want %d/%d", c.avg, c.base, num, den, c.num, c.den)
		}
	}
}

// How the pictures of an American DVD come, by when they are shown: those of a
// film stay for three half-pictures and for two by turns, those of video for
// two.
func TestHowThePicturesOfAnAmericanDVDCome(t *testing.T) {
	// So many pictures from this moment on, for so many half-pictures each, by
	// turns, in whole milliseconds as Matroska has them.
	row := func(from float64, n int, stays ...float64) (times []int64) {
		at := from
		for i := range n {
			times = append(times, int64(math.Round(at)))
			at += stays[i%len(stays)] * 1001 / 60
		}
		return times
	}
	join := func(rows ...[]int64) (all []int64) {
		for _, r := range rows {
			all = append(all, r...)
		}
		return all
	}
	// Places in a film whose turns are never broken: after so many turns of
	// five half-pictures.
	later := func(turns int) float64 { return float64(turns) * 5 * 1001 / 60 }
	field := 1001 / 60.0
	// A film from start on whose turns of three and two are broken after so
	// many pictures: there two that stay alike come one after the other.
	broken := func(start float64, places []int, breaks map[int]float64) (times []int64) {
		at, stays := start, 3.0
		for i := range places[len(places)-1] + 144 {
			if slices.ContainsFunc(places, func(p int) bool { return i >= p && i < p+144 }) {
				times = append(times, int64(math.Round(at)))
			}
			at += stays * field
			if breaks[i] != stays {
				stays = 5 - stays
			}
		}
		return times
	}
	for _, c := range []struct {
		what      string
		times     []int64
		some, all bool
	}{
		{"a film", join(row(0, 144, 3, 2), row(later(7000)+3*field, 144, 2, 3), row(later(14003), 144, 3, 2)), true, true},
		{"a film that begins with a picture shown for two", join(row(0, 144, 2, 3), row(later(7000), 144, 2, 3), row(later(14003)+2*field, 144, 3, 2)), true, true},
		{"a film whose turns were broken twice between two places", broken(0, []int{0, 5000, 9000}, map[int]float64{1000: 3, 2001: 3}), true, false},
		{"broken once", broken(0, []int{0, 5000, 9000}, map[int]float64{1001: 2}), true, false},
		{"broken near the end, before the last place", broken(0, []int{0, 5000, 9000}, map[int]float64{8000: 3}), true, false},
		{"broken in the middle of a place", broken(0, []int{0, 5000, 9000}, map[int]float64{5030: 3}), true, false},
		{"broken twice in its first second, and never again", broken(0, []int{0, 5000, 9000}, map[int]float64{2: 3, 5: 3}), true, false},
		{"the places in another order", join(row(later(14003), 144, 3, 2), row(0, 144, 3, 2)), true, true},
		{"places that overlap", join(row(0, 144, 3, 2), row(0, 288, 3, 2)), true, true},
		{"a film whose turns change once in a place", join(row(0, 71, 3, 2), row(0+71*2.5*1001/60+1001/120.0, 73, 3, 2)), true, true},
		{"video", join(row(0, 180, 2), row(600000, 180, 2)), false, false},
		{"a film with video in one of three places", join(row(0, 144, 3, 2), row(600000, 180, 2), row(1200000, 144, 3, 2)), true, false},
		{"half a second of video at one place", join(row(0, 144, 3, 2), row(600000, 132, 3, 2), row(600000+132*2.5*1001/60, 15, 2)), true, false},
		{"video with a little film", join(row(0, 170, 2), row(170*2*1001/60, 8, 3, 2), row(600000, 180, 2)), true, false},
		{"pictures at the end of a place that were not read", append(row(0, 141, 3, 2), 6048), true, true},
		{"a picture missing in the middle", append(row(0, 60, 3, 2), row(61*2.5*1001/60, 80, 2, 3)...), true, true},
		{"too few to say", row(0, 30, 3, 2), true, false},
		{"one", []int64{0}, false, false},
		{"none", nil, false, false},
		{"film from another part of the world", row(0, 144, 2.4), false, false},
	} {
		start := int64(0)
		if len(c.times) > 0 {
			start = slices.Min(c.times)
		}
		if some, all := dvdPace(c.times, start); some != c.some || all != c.all {
			t.Errorf("%s: some stay for three half-pictures: %v, all as in a film: %v; want %v and %v", c.what, some, all, c.some, c.all)
		}
	}
	// Only such a film is looked at more closely, once, from its beginning to
	// its end, and what cannot be found out changes nothing.
	dvd := PictureFacts{Codec: "mpeg2video", Format: "matroska,webm", RateNum: 30000, RateDen: 1001, StartMs: 40, LastMs: 6000000, EndMs: 6000040}
	for what, c := range map[string]struct {
		change func(*PictureFacts)
		asked  int
	}{
		"a DVD": {func(*PictureFacts) {}, 1}, "one on its disc": {func(f *PictureFacts) { f.Format = "mpeg" }, 0}, "a European one": {func(f *PictureFacts) { f.RateNum, f.RateDen = 25, 1 }, 0},
		"one that says it is a film": {func(f *PictureFacts) { f.RateNum = 24000 }, 0}, "a film in another format": {func(f *PictureFacts) { f.Codec = "h264" }, 0},
	} {
		f, asked := dvd, 0
		c.change(&f)
		before := f
		f.readDVD(func(a ...string) ([]byte, error) {
			asked++
			if got := strings.Join(a, " "); !strings.Contains(got, "-read_intervals 0.040%+6,856.325%+6,") || !strings.HasSuffix(got, ",5994.040%+6") || strings.Count(got, "%") != 8 {
				t.Errorf("%s: looked at in places: %s", what, got)
			}
			return nil, errors.New("no")
		})
		if asked != c.asked || f != before {
			t.Errorf("%s: asked about %d times, want %d; %+v became %+v", what, asked, c.asked, before, f)
		}
	}
	dvd.LastMs, dvd.EndMs, dvd.StartMs = 0, 0, 0 // nothing known of its length: its beginning says it
	dvd.readDVD(func(a ...string) ([]byte, error) {
		return []byte(`{"packets":[{"pts_time":"0.000"},{"pts_time":"0.050"}]}`), nil
	})
	if dvd.RateNum != 30000 || !dvd.HalfTicks {
		t.Errorf("two pictures, 50 ms apart: %+v", dvd)
	}
}

func TestKeyFrameGapsAndTheLastFrame(t *testing.T) {
	// A list of packets as ffprobe gives it: not in the order they are
	// shown, a key frame every so often, and the odd line that says nothing.
	times, keys, err := parsePackets([]byte(`{"packets":[{"pts_time":"1.480000","flags":"K__","side_data_list":[{}]},{"pts_time":"1.600000","flags":"___"},
		{"pts_time":"1.520000","flags":"__D"},{"pts_time":"N/A","flags":"___"},{"flags":"K__"},{"pts_time":"7.480000","flags":"K_"},{"pts_time":"7.440000","flags":"___"},
		{"pts_time":"10.480000","flags":"K__"},{"pts_time":"12.000000","flags":"___"}]}`))
	if err != nil || fmt.Sprint(times) != "[1480 1600 1520 7480 7440 10480 12000]" || fmt.Sprint(keys) != "[true false false true false true false]" {
		t.Fatalf("the packets were read as %v %v (%v)", times, keys, err)
	}
	if gap := keyGap(1480, times, keys); gap != 6000 {
		t.Errorf("the longest wait for a key frame is %d ms, want 6000", gap)
	}
	// The wait for the first key frame counts, and so does the time after
	// the last one seen.
	if gap := keyGap(0, []int64{0, 4000, 5000, 9000}, []bool{false, true, true, false}); gap != 4000 {
		t.Errorf("no key frame until 4 s, then a second apart, then none for 4 s: %d ms, want 4000", gap)
	}
	if gap := keyGap(0, []int64{0, 1000, 2000, 50000}, []bool{true, true, true, false}); gap != 48000 {
		t.Errorf("no key frame from 2 s to 50 s: %d ms, want 48000", gap)
	}
	// Only the first minute is looked at, and nothing from before the start.
	if gap := keyGap(10000, []int64{500, 10000, 12000, 69000, 71000, 99000}, []bool{true, true, true, true, true, true}); gap != 57000 {
		t.Errorf("key frames at 10, 12 and 69 s, then outside the minute: %d ms, want 57000", gap)
	}
	if gap := keyGap(0, nil, nil); gap != 0 {
		t.Errorf("no packets: %d", gap)
	}
	if _, _, err := parsePackets([]byte(`not json`)); err == nil {
		t.Error("junk was read as a list of packets")
	}
}

// Which sound tracks last as long as the picture, from ffprobe's list of the
// sound near the end of a film.
func TestWhichSoundTracksLastIsReadFromTheirLastPackets(t *testing.T) {
	// A film with four sound tracks, which the file numbers 1, 2, 4 and 5
	// (3 is something else), and its picture's last frame at 100 s. The
	// first track goes on past it. The second stops 4 seconds before it,
	// which is near enough. The third has nothing in the last 5 seconds: its
	// last packet starts 5.03 s before and is 0.02 s long. The fourth has
	// nothing here at all.
	answer := []byte(`{"packets":[{"stream_index":1,"pts_time":"94.000000","duration_time":"0.032000"},{"stream_index":4,"pts_time":"94.970000","duration_time":"0.020000"},
		{"stream_index":2,"pts_time":"95.980000","duration_time":"0.021000","side_data_list":[{}]},{"stream_index":1,"pts_time":"100.500000","duration_time":"0.032000"},
		{"stream_index":2,"pts_time":"N/A"},{"stream_index":7,"pts_time":"100.000000"},{"pts_time":"100.000000"}],
		"programs":[],"streams":[{"index":1},{"index":2},{"index":4},{"index":5}]}`)
	bits, err := parseSound(answer, 100000-soundLastsMs)
	if err != nil || bits != 0b0011 {
		t.Errorf("the tracks that last are %04b (%v), want 0011: the first two", bits, err)
	}
	for n, want := range map[int]bool{0: true, 1: true, 2: false, 3: false, 4: false, -1: false, 64: false, 1000: false} {
		if lasts(bits, n) != want {
			t.Errorf("sound track %d lasts: %v, want %v", n, !want, want)
		}
	}
	// A packet that says how long it is counts to its end; one that does
	// not, to its start.
	short := []byte(`{"packets":[{"stream_index":0,"pts_time":"94.990000","duration_time":"0.010000"},{"stream_index":1,"pts_time":"94.990000"}],"streams":[{"index":0},{"index":1}]}`)
	if bits, _ := parseSound(short, 95000); bits != 0b01 {
		t.Errorf("a packet that ends exactly in time, and one that starts just too early: %02b, want 01", bits)
	}
	// A file without sound, a file with more sound tracks than are kept
	// count of, and an answer that is not one.
	if bits, err := parseSound([]byte(`{"packets":[],"streams":[]}`), 0); bits != 0 || err != nil {
		t.Errorf("no sound: %b %v", bits, err)
	}
	var many strings.Builder
	many.WriteString(`{"packets":[{"stream_index":63,"pts_time":"9"},{"stream_index":64,"pts_time":"9"}],"streams":[`)
	for n := 0; n < 66; n++ {
		fmt.Fprintf(&many, `%s{"index":%d}`, strings.Repeat(",", min(n, 1)), n)
	}
	many.WriteString(`]}`)
	if bits, err := parseSound([]byte(many.String()), 0); bits != 1<<63 || err != nil {
		t.Errorf("66 sound tracks, the 64th and 65th still going: %b %v", bits, err)
	}
	if _, err := parseSound([]byte(`not json`), 0); err == nil {
		t.Error("junk was read as a list of sound packets")
	}
	// The facts survive being stored and read back with this in them, and a
	// conversion is told what the facts say.
	f := PictureFacts{StartMs: 0, LastMs: 9960, EndMs: 10000, RateNum: 25, RateDen: 1, Width: 320, Height: 180, SarNum: 1, SarDen: 1, Format: "matroska,webm", SoundLasts: 0b101}
	stored, _ := json.Marshal(f)
	var back PictureFacts
	if err := json.Unmarshal(stored, &back); err != nil || back != f || !strings.Contains(string(stored), `"soundLasts":5`) {
		t.Errorf("stored as %s and read back as %+v (%v)", stored, back, err)
	}
	if _, c := f.Lattice(); c.SoundLasts != 0b101 {
		t.Errorf("the conversion is told that the tracks that last are %b, want 101", c.SoundLasts)
	}
}

// The same facts from the real ffprobe, for the films the converter is
// tested with.
func TestPictureFactsOfRealFiles(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	ctx := context.Background()
	for name, want := range map[string]PictureFacts{
		"film24":    {StartMs: 0, LastMs: 22564, RateNum: 24000, RateDen: 1001, SoundLasts: 1},
		"tv25":      {StartMs: 1440, LastMs: 17400, RateNum: 25, RateDen: 1, KeyGapMs: 600, SoundLasts: 1},
		"phone":     {StartMs: 0, LastMs: 15967, RateNum: 30, RateDen: 1, SoundLasts: 1},
		"frozen":    {StartMs: 0, LastMs: 18967, RateNum: 30, RateDen: 1, SoundLasts: 1},
		"longsound": {StartMs: 0, LastMs: 9792, RateNum: 24, RateDen: 1, SoundLasts: 1},
		"longgop":   {StartMs: 1480, LastMs: 20440, RateNum: 25, RateDen: 1, KeyGapMs: 6000, SoundLasts: 1},
		// Its one sound track stops 18 seconds before its picture does.
		"shortsound": {StartMs: 0, LastMs: 21958, RateNum: 24, RateDen: 1, SoundLasts: 0},
	} {
		src := convertFilm(t, ffmpeg, name)
		f, err := ProbePicture(ctx, ffprobe, src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		// The two MPEG-TS films start where ffmpeg's writer of such files
		// chooses to start them, which has been 1.4 seconds in for years
		// but is not ours to rely on: they are judged from their own start.
		if strings.Contains(f.Format, "mpegts") {
			want.LastMs += f.StartMs - want.StartMs
			want.StartMs = f.StartMs
			if f.StartMs < 500 || f.Indexed() {
				t.Errorf("%s: the recording starts at %d ms and counts as listing its key frames: %v", name, f.StartMs, f.Indexed())
			}
		}
		if f.StartMs != want.StartMs || f.LastMs != want.LastMs || f.RateNum != want.RateNum || f.RateDen != want.RateDen || f.KeyGapMs != want.KeyGapMs {
			t.Errorf("%s: starts %d, last frame %d, rate %d/%d, key frames %d ms apart;\nwant starts %d, last frame %d, rate %d/%d, key frames %d ms apart",
				name, f.StartMs, f.LastMs, f.RateNum, f.RateDen, f.KeyGapMs, want.StartMs, want.LastMs, want.RateNum, want.RateDen, want.KeyGapMs)
		}
		if f.Width != 320 || f.Height != 180 || f.SarNum != 1 || f.SarDen != 1 || f.Rotation != 0 || f.FieldOrder != "progressive" || f.EndMs <= f.LastMs || f.ContainerStartMs > f.StartMs {
			t.Errorf("%s: %+v", name, f)
		}
		// Each has one sound track.
		if f.SoundLasts != want.SoundLasts {
			t.Errorf("%s: the sound tracks that last as long as the picture are %b, want %b", name, f.SoundLasts, want.SoundLasts)
		}
	}
	// A file that is not there, and no ffprobe to ask.
	if _, err := ProbePicture(ctx, ffprobe, convertFilm(t, ffmpeg, "film24")+".gone"); err == nil {
		t.Error("a file that is not there has a picture")
	}
	if _, err := ProbePicture(ctx, "", "x"); err == nil {
		t.Error("without ffprobe a picture was found")
	}
}

// A recording that was only put into another kind of file keeps its clock,
// which may start hours in. Where such a Matroska file ends decides how many
// chunks the film is taken to have, so it must come out right whichever way
// the file says it.
func TestWhereAMatroskaFileThatStartsLateEnds(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	film := convertFilm(t, ffmpeg, "film24") // its last frame is shown 22.564 s after its first
	for _, hours := range []int64{0, 10} {
		start := hours*3600000 + 5000
		p := filepath.Join(t.TempDir(), fmt.Sprintf("late-%d.mkv", hours))
		runFfmpeg(t, ffmpeg, nil, "-i", film, "-c", "copy", "-output_ts_offset", strconv.FormatInt(start/1000, 10), p)
		check := func(how string) {
			f, err := ProbePicture(context.Background(), ffprobe, p)
			g, _ := f.Lattice()
			// (The sound may start a few thousandths of a second before the
			// picture, and the file's clock with it.)
			if err != nil || f.StartMs < start || f.StartMs > start+10 || f.ContainerStartMs > f.StartMs || f.ContainerStartMs < start-10 ||
				f.LastMs != f.StartMs+22564 || f.EndMs <= f.LastMs || f.EndMs > f.LastMs+200 || len(g.Cuts) != 8 {
				t.Errorf("a file that starts %d ms in and notes %s: the picture starts at %d (the clock at %d), last frame at %d, ends at %d, %d chunks (%v); want the last frame %d ms after the first, the end just after it, and 8 chunks",
					start, how, f.StartMs, f.ContainerStartMs, f.LastMs, f.EndMs, len(g.Cuts), err, 22564)
			}
		}
		check("where it ends, counted from zero, as ffmpeg does")
		// Other programs note how long the film is. The number is in the
		// file's head: the element 0x4489, eight bytes long.
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		at := bytes.Index(b[:min(len(b), 4096)], []byte{0x44, 0x89, 0x88}) + 3
		if at < 3 {
			t.Fatal("the file does not say how long it is where it was expected to")
		}
		noted := math.Float64frombits(binary.BigEndian.Uint64(b[at:]))
		if noted < float64(start) {
			t.Fatalf("this ffmpeg notes %.0f ms for a film that starts at %d ms: it has changed its ways", noted, start)
		}
		binary.BigEndian.PutUint64(b[at:], math.Float64bits(noted-float64(start)))
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		check("how long it is, as others do")
	}
}

// What the real ffprobe finds out about pictures of the kinds that are more
// than made smaller: HDR, Dolby Vision, and television's half-pictures.
func TestTheKindOfPictureOfRealFiles(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	// A tape from a digital camcorder. Such files say nothing about
	// half-pictures; it is marked on each frame.
	tape := filepath.Join(t.TempDir(), "tape.avi")
	runFfmpeg(t, ffmpeg, nil, "-f", "lavfi", "-i", "testsrc2=size=720x576:rate=50:duration=1", "-vf", "interlace=scan=bff:lowpass=0", "-c:v", "dvvideo", "-pix_fmt", "yuv420p", tape)
	hdr := PictureFacts{Codec: "hevc", Pixels: "yuv420p10le", FieldOrder: "progressive", Range: "tv", Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "smpte2084"}
	hlg := hdr
	hlg.Transfer = "arib-std-b67"
	for name, want := range map[string]PictureFacts{
		"hdr10":  hdr,
		"hlg":    hlg,
		"dolby5": {Codec: "hevc", Pixels: "yuv420p10le", Range: "pc", DoVi: 5}, // MP4 says nothing about half-pictures
		"tv50i":  {Codec: "mpeg2video", Pixels: "yuv420p", FieldOrder: "tt", Range: "tv"},
		tape:     {Codec: "dvvideo", Pixels: "yuv420p", FieldOrder: "bb"},
	} {
		path := name
		if name != tape {
			path = convertFilm(t, ffmpeg, name)
		}
		f, err := ProbePicture(context.Background(), ffprobe, path)
		got := PictureFacts{Codec: f.Codec, Pixels: f.Pixels, FieldOrder: f.FieldOrder, Range: f.Range, Matrix: f.Matrix, Primaries: f.Primaries, Transfer: f.Transfer, DoVi: f.DoVi, DoViBase: f.DoViBase}
		if got.Interlaced() && want.Interlaced() {
			// The first letter is the half that is shown first, which is what
			// counts. In which order they are stored is up to the encoder.
			got.FieldOrder = got.FieldOrder[:1] + want.FieldOrder[1:]
		}
		if err != nil || got != want {
			t.Errorf("%s (%v):\n got %+v\nwant %+v", filepath.Base(path), err, got, want)
		}
	}
}

// A film can say that it is HDR in the picture itself, on the file around
// it, or in both places, and the two can disagree. It can also give itself
// away by the notes HDR10 has and nothing else. It is taken for the same
// thing each time, and made into the very same normal picture.
func TestHDRIsFoundWhereverTheFilmSaysSo(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	for name, notes := range map[string]string{
		"says nothing.mkv":   "",
		"only the notes.mkv": ":max-cll=1000,400:master-display=G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,1)",
	} {
		runFfmpeg(t, ffmpeg, nil, "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=2", "-vf", "format=yuv420p10le",
			"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "log-level=error"+notes, in(name))
	}
	// The same picture four times, with other words on it.
	onFile := func(primaries, transfer, matrix string) []string {
		return []string{"-color_primaries", primaries, "-color_trc", transfer, "-colorspace", matrix}
	}
	onPicture := []string{"-bsf:v", "hevc_metadata=colour_primaries=9:transfer_characteristics=16:matrix_coefficients=9"}
	for name, words := range map[string][]string{
		"both.mkv":              append(onFile("bt2020", "smpte2084", "bt2020nc"), onPicture...),
		"only the file.mkv":     onFile("bt2020", "smpte2084", "bt2020nc"),
		"only the file.mp4":     append(onFile("bt2020", "smpte2084", "bt2020nc"), "-tag:v", "hvc1"),
		"only the picture.ts":   onPicture,
		"the file is wrong.mkv": append(onFile("bt709", "bt709", "bt709"), onPicture...),
	} {
		runFfmpeg(t, ffmpeg, nil, append(append([]string{"-i", in("says nothing.mkv"), "-c", "copy"}, words...), in(name))...)
	}
	converted := func(name string) (Colour, []byte) {
		spec, _ := convertSpec(t, ffprobe, in(name))
		spec.AudioTrack = -1
		return spec.Convert.Colour, toEncoder(t, ffmpeg, spec)
	}
	hdr, want := converted("both.mkv")
	if hdr != (Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}) {
		t.Errorf("a film that says everywhere that it is HDR is taken for %+v", hdr)
	}
	for _, name := range []string{"only the file.mkv", "only the file.mp4", "only the picture.ts", "the file is wrong.mkv", "only the notes.mkv"} {
		colour, got := converted(name)
		if colour != hdr || len(got) == 0 || !bytes.Equal(got, want) {
			t.Errorf("%s: taken for %+v, and made into another picture than when the film says it everywhere: %v", name, colour, !bytes.Equal(got, want))
		}
	}
	if colour, got := converted("says nothing.mkv"); colour.Light != NormalLight || bytes.Equal(got, want) {
		t.Errorf("a film that says nothing is taken for %+v, and becomes the same picture: %v", colour, bytes.Equal(got, want))
	}
}
