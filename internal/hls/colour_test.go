package hls

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// What a film says about itself, and what its colours are taken to be.
func TestWhatAFilmsColoursAreTakenToBe(t *testing.T) {
	for _, c := range []struct {
		what string
		film PictureFacts
		want Colour
	}{
		{"an ordinary film", PictureFacts{Height: 800, Range: "tv", Matrix: "bt709", Primaries: "bt709", Transfer: "bt709"}, Colour{}},
		{"one that says nothing, in HD", PictureFacts{Height: 720}, Colour{}},
		{"and with a line less", PictureFacts{Height: 719}, Colour{Matrix: "smpte170m", Primaries: "smpte170m"}},
		{"an upright one goes by the lines it is stored with", PictureFacts{Width: 720, Height: 1280, Rotation: 0}, Colour{}},
		{"a wide one cut down to 1280 by 534 counts as a small one, as it does in browsers", PictureFacts{Width: 1280, Height: 534}, Colour{Matrix: "smpte170m", Primaries: "smpte170m"}},
		{"but not one stored with its bars, which are only not to be seen", PictureFacts{Width: 1280, Height: 534, CutLines: 186}, Colour{}},
		{"a small one that says it is BT.709", PictureFacts{Height: 360, Matrix: "bt709"}, Colour{}},
		{"a small one that says so of its primaries alone", PictureFacts{Height: 360, Primaries: "bt709"}, Colour{Matrix: "smpte170m"}},
		{"a European DVD", PictureFacts{Height: 576, Range: "tv", Matrix: "bt470bg", Primaries: "bt470bg", Transfer: "bt470bg"}, Colour{Matrix: "bt470bg", Primaries: "bt470bg"}},
		{"an American one", PictureFacts{Height: 480, Matrix: "smpte170m", Primaries: "smpte170m", Transfer: "smpte170m"}, Colour{Matrix: "smpte170m", Primaries: "smpte170m"}},
		{"HD with the matrix of a DVD", PictureFacts{Height: 1080, Matrix: "smpte170m"}, Colour{Matrix: "smpte170m"}},
		{"wide colours that are not HDR", PictureFacts{Height: 2160, Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "bt2020-10"}, Colour{Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"the same with only the matrix stated", PictureFacts{Height: 2160, Matrix: "bt2020nc"}, Colour{Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"or only the primaries", PictureFacts{Height: 2160, Primaries: "bt2020"}, Colour{Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"a phone's P3", PictureFacts{Height: 1080, Matrix: "bt709", Primaries: "smpte432"}, Colour{Primaries: "smpte432"}},
		{"a matrix no filter here undoes, and its nearest", PictureFacts{Height: 2160, Matrix: "bt2020c", Primaries: "bt2020"}, Colour{Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"words that are no names", PictureFacts{Height: 1080, Matrix: "bt709,null", Primaries: "x", Transfer: "y", Range: "z"}, Colour{}},
		{"full range", PictureFacts{Height: 1080, Range: "pc", Matrix: "bt709"}, Colour{Full: true}},
		{"full range by the name of its pixels alone", PictureFacts{Height: 480, Pixels: "yuvj422p", Matrix: "bt470bg", Primaries: "bt470bg"}, Colour{Matrix: "bt470bg", Primaries: "bt470bg", Full: true}},
		{"a recording of a computer's screen", PictureFacts{Height: 1080, Range: "pc", Matrix: "gbr", Pixels: "gbrp"}, Colour{RGB: true}},
		{"a small one", PictureFacts{Height: 480, Pixels: "bgr0"}, Colour{RGB: true}},
		{"one that says so, with nothing known of its pixels", PictureFacts{Height: 1080, Matrix: "gbr"}, Colour{RGB: true}},
		{"a film that says it is RGB, and is stored like any other", PictureFacts{Height: 1080, Range: "tv", Matrix: "gbr", Pixels: "yuv420p"}, Colour{}},
		{"a small one of those", PictureFacts{Height: 480, Matrix: "gbr", Pixels: "yuv420p"}, Colour{Matrix: "smpte170m", Primaries: "smpte170m"}},
		{"an old clip with a palette", PictureFacts{Height: 240, Range: "pc", Matrix: "gbr", Pixels: "pal8"}, Colour{RGB: true, Palette: true}},
		{"HD in VP8", PictureFacts{Codec: "vp8", Height: 720, Range: "tv", Matrix: "bt470bg", Primaries: "bt470bg", Pixels: "yuv420p"}, Colour{}},
		{"a small film in VP8", PictureFacts{Codec: "vp8", Height: 480, Matrix: "bt470bg", Pixels: "yuv420p"}, Colour{Matrix: "smpte170m", Primaries: "smpte170m"}},
		{"nothing but grey, whatever it says of colours", PictureFacts{Height: 480, Range: "tv", Matrix: "bt470bg", Primaries: "bt470bg", Pixels: "gray"}, Colour{Grey: true}},
		{"the same in 10 bits, saying nothing", PictureFacts{Height: 480, Pixels: "gray10le"}, Colour{Grey: true}},
		{"the same in full range", PictureFacts{Height: 1080, Range: "pc", Matrix: "gbr", Pixels: "gray"}, Colour{Grey: true, Full: true}},
		{"grey that can be seen through", PictureFacts{Height: 1080, Pixels: "ya8"}, Colour{Grey: true}},
		{"HDR in grey", PictureFacts{Height: 2160, Range: "tv", Transfer: "smpte2084", Pixels: "gray10le"}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020", Grey: true}},
		{"HDR10", PictureFacts{Height: 2160, Range: "tv", Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "smpte2084"}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"HDR10 that says only that", PictureFacts{Height: 540, Transfer: "smpte2084"}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"HDR in the colours of cinema", PictureFacts{Height: 2160, Matrix: "bt2020nc", Primaries: "smpte432", Transfer: "smpte2084"}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "smpte432"}},
		{"HDR in full range", PictureFacts{Height: 2160, Range: "pc", Transfer: "smpte2084"}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020", Full: true}},
		{"HLG", PictureFacts{Height: 2160, Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "arib-std-b67"}, Colour{Light: HLG, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"what an iPhone records", PictureFacts{Height: 1080, Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "arib-std-b67", DoVi: 8, DoViBase: 4}, Colour{Light: HLG, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision 5", PictureFacts{Height: 2160, Range: "pc", Pixels: "yuv420p10le", DoVi: 5}, Colour{Light: DolbyVision, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision 5, whatever else the file says", PictureFacts{Height: 2160, Matrix: "bt2020nc", Primaries: "bt2020", Transfer: "smpte2084", DoVi: 5}, Colour{Light: DolbyVision, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision from a disc", PictureFacts{Height: 2160, Transfer: "smpte2084", DoVi: 7, DoViBase: 6}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"the same, saying nothing of its picture", PictureFacts{Height: 2160, DoVi: 7}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision 8.1", PictureFacts{Height: 2160, DoVi: 8, DoViBase: 1}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision 8, with nothing known but that", PictureFacts{Height: 2160, DoVi: 8}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision 8.2, which has an ordinary picture", PictureFacts{Height: 1080, DoVi: 8, DoViBase: 2}, Colour{}},
		{"the same, saying so", PictureFacts{Height: 1080, Matrix: "bt709", Transfer: "bt709", DoVi: 8, DoViBase: 2}, Colour{}},
		{"Dolby Vision 8.4 that says nothing of its picture", PictureFacts{Height: 1080, DoVi: 8, DoViBase: 4}, Colour{Light: HLG, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"Dolby Vision 9", PictureFacts{Height: 1080, DoVi: 9}, Colour{}},
		{"AV1 with Dolby Vision's own colours", PictureFacts{Height: 2160, Range: "pc", DoVi: 10}, Colour{Light: DolbyVision, Matrix: "bt2020nc", Primaries: "bt2020"}},
		{"AV1 with HDR10 under it", PictureFacts{Height: 2160, Transfer: "smpte2084", DoVi: 10, DoViBase: 1}, Colour{Light: PQ, Matrix: "bt2020nc", Primaries: "bt2020"}},
	} {
		if got := c.film.Colour(); got != c.want {
			t.Errorf("%s (%+v):\n got %+v\nwant %+v", c.what, c.film, got, c.want)
		}
	}
}

// The steps the picture goes through, for each kind of film and with each
// converter. They are written out in full: what is right about them was
// found by measuring, and the tests after this one measure it again.
func TestTheStepsForEachKindOfFilm(t *testing.T) {
	shipped, bare := shippedFfmpeg, plainFfmpeg
	distribution, old := shipped, shipped
	distribution.Tonemapx, old.Bwdif = false, false
	// What comes first: what the frames are to say about their colours, and
	// the size they are to have.
	const (
		hd    = "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv,"
		pal   = "setparams=color_primaries=bt470bg:color_trc=iec61966-2-1:colorspace=bt470bg:range=tv,"
		inPQ  = "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv,"
		inHLG = "setparams=color_primaries=bt2020:color_trc=arib-std-b67:colorspace=bt2020nc:range=tv,"
	)
	all := func(size string) string { return "scale=" + size + ":flags=bicubic:interl=-1," }
	const (
		whole = "bwdif=mode=send_frame:parity=auto:deint=interlaced,"
		fps   = "fps=25/1:start_time=0.000,"
		notes = ",sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL"
		end   = ",setsar=1,format=yuv420p,setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
		tonex = ":t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=0:format=yuv420p,sidedata=mode=delete"
		zpq   = "zscale=t=linear:npl=203,format=gbrpf32le,tonemap=tonemap=mobius:desat=0:peak=49.26,zscale=p=bt709:t=bt709:m=bt709:r=tv,sidedata=mode=delete"
	)
	film := func(codec string, w, h int, change func(*PictureFacts)) PictureFacts {
		f := PictureFacts{Codec: codec, Width: w, Height: h, SarNum: 1, SarDen: 1, LastMs: 9960, EndMs: 10000, RateNum: 25, RateDen: 1}
		if change != nil {
			change(&f)
		}
		return f
	}
	pq := func(f *PictureFacts) { f.Matrix, f.Primaries, f.Transfer = "bt2020nc", "bt2020", "smpte2084" }
	used := map[string]bool{} // the filters that every ffmpeg must have
	for _, c := range []struct {
		what string
		film PictureFacts
		a    Abilities
		want string
	}{
		{"an ordinary film", film("h264", 1920, 800, nil), shipped, hd + all("1920:800") + whole + fps + "scale=1920:800:flags=bicubic" + notes + end},
		{"without the filter that makes frames whole", film("h264", 1920, 800, nil), old, hd + all("1920:800") + fps + "scale=1920:800:flags=bicubic" + notes + end},
		{"a film in a format that has no half-pictures", film("hevc", 3840, 2160, nil), shipped, hd + all("3840:2160") + fps + "scale=1920:1080:flags=bicubic" + notes + end},
		{"a clip that is turned upright", film("h264", 1920, 1080, func(f *PictureFacts) { f.Rotation = 90 }), shipped, hd + fps + "scale=1080:1920:flags=bicubic" + notes + end},
		{"a DVD", film("mpeg2video", 720, 576, func(f *PictureFacts) { f.SarNum, f.SarDen, f.Matrix, f.Primaries = 64, 45, "bt470bg", "bt470bg" }), shipped,
			pal + all("720:576") + whole + fps + "scale=1024:576:flags=bicubic,format=yuv420p,colorspace=primaries=bt709:trc=srgb:space=bt709:range=tv:format=yuv420p" + notes + end},
		{"an American DVD that is part film and part video", film("mpeg2video", 720, 480, func(f *PictureFacts) {
			f.RateNum, f.RateDen, f.HalfTicks, f.Matrix, f.Primaries = 30000, 1001, true, "bt709", "bt709"
		}), shipped,
			hd + all("720:480") + whole + "setpts=PTS+1001/30000/4/TB,fps=30000/1001:start_time=0.000,scale=720:480:flags=bicubic" + notes + end},
		{"HD in full range", film("mjpeg", 1280, 720, func(f *PictureFacts) { f.Pixels, f.Matrix, f.Primaries = "yuvj420p", "bt709", "bt709" }), shipped,
			strings.Replace(hd, "range=tv", "range=pc", 1) + all("1280:720") + whole + fps + "scale=1280:720:flags=bicubic:in_range=pc:out_range=tv" + notes + end},
		{"a recording of a computer's screen", film("h264", 1920, 1080, func(f *PictureFacts) { f.Pixels = "gbrp" }), shipped,
			fps + "scale=1920:1080:flags=bicubic:out_color_matrix=bt709:out_range=tv" + notes + end},
		{"the same in wide colours, which are named once it is no longer RGB", film("h264", 1920, 1080, func(f *PictureFacts) { f.Pixels, f.Primaries = "gbrp10le", "bt2020" }), shipped,
			fps + "scale=1920:1080:flags=bicubic:out_color_matrix=bt2020:out_range=tv,format=yuv420p,setparams=color_primaries=bt2020:color_trc=iec61966-2-1:colorspace=bt2020nc:range=tv," +
				"colorspace=primaries=bt709:trc=srgb:space=bt709:range=tv:format=yuv420p" + notes + end},
		{"one in a matrix that newer scalers stop at", film("h264", 1920, 1080, func(f *PictureFacts) { f.Pixels, f.Matrix, f.Primaries = "yuv444p", "ycgco", "bt709" }), shipped,
			hd + all("1920:1080") + whole + fps + "scale=1920:1080:flags=bicubic,format=yuv420p,setparams=color_primaries=bt709:color_trc=iec61966-2-1:colorspace=ycgco:range=tv," +
				"colorspace=primaries=bt709:trc=srgb:space=bt709:range=tv:format=yuv420p" + notes + end},
		{"an old clip with a palette, which is done away with first", film("msrle", 320, 240, func(f *PictureFacts) { f.Pixels = "pal8" }), shipped,
			fps + "format=bgr0,scale=320:240:flags=bicubic:out_color_matrix=bt709:out_range=tv" + notes + end},
		{"a film in nothing but grey", film("ffv1", 720, 576, func(f *PictureFacts) { f.Pixels = "gray" }), shipped,
			strings.Replace(hd, "range=tv", "range=pc", 1) + all("720:576") + fps + "scale=720:576:flags=bicubic:in_range=pc:out_range=pc,format=yuv444p," + strings.TrimSuffix(hd, ",") + notes + end},
		{"one in full range", film("png", 1920, 1080, func(f *PictureFacts) { f.Pixels, f.Range, f.Matrix = "gray", "pc", "gbr" }), shipped,
			strings.Replace(hd, "range=tv", "range=pc", 1) + all("1920:1080") + fps + "scale=1920:1080:flags=bicubic:in_range=pc:out_range=tv,format=yuv444p," + strings.TrimSuffix(hd, ",") + notes + end},
		{"HDR10 in nothing but grey", film("hevc", 3840, 2160, func(f *PictureFacts) { pq(f); f.Pixels = "gray10le" }), shipped,
			strings.Replace(inPQ, "range=tv", "range=pc", 1) + all("3840:2160") + fps + "scale=1920:1080:flags=bicubic:in_range=pc:out_range=pc,format=yuv444p12le," + inPQ +
				"format=yuv420p10le,tonemapx=tonemap=mobius:desat=0:peak=1000" + tonex + end},
		{"a picture of a few lines", film("h264", 320, 14, nil), shipped, strings.Replace(hd, "bt709:color_trc=bt709:colorspace=bt709", "smpte170m:color_trc=iec61966-2-1:colorspace=smpte170m", 1) +
			all("320:14") + fps + "scale=320:14:flags=bicubic,format=yuv420p,colorspace=primaries=bt709:trc=srgb:space=bt709:range=tv:format=yuv420p" + notes + end},
		{"HDR10, shrunk before anything is done to its colours", film("hevc", 3840, 2160, pq), shipped,
			inPQ + all("3840:2160") + fps + "scale=1920:1080:flags=bicubic,format=yuv420p10le,tonemapx=tonemap=mobius:desat=0:peak=1000" + tonex + end},
		{"HDR10 without tonemapx", film("hevc", 3840, 2160, pq), distribution,
			inPQ + all("3840:2160") + fps + "scale=1920:1080:flags=bicubic,format=yuv420p10le," + zpq + end},
		{"HLG", film("hevc", 1920, 1080, func(f *PictureFacts) { pq(f); f.Transfer = "arib-std-b67" }), shipped,
			inHLG + all("1920:1080") + fps + "scale=1920:1080:flags=bicubic,format=yuv420p10le,tonemapx=tonemap=reinhard:param=0.7:desat=0:peak=40" + tonex + end},
		{"HLG in full range without tonemapx, from television", film("h264", 1920, 1080, func(f *PictureFacts) { pq(f); f.Transfer, f.Range = "arib-std-b67", "pc" }), distribution,
			strings.Replace(inHLG, "range=tv", "range=pc", 1) + all("1920:1080") + whole + fps + "scale=1920:1080:flags=bicubic:in_range=pc:out_range=tv,format=yuv420p10le," + zpq + end},
		{"Dolby Vision 5, whose range is left alone and whose notes are followed", film("hevc", 3840, 2160, func(f *PictureFacts) { f.DoVi, f.Range = 5, "pc" }), shipped,
			inPQ + all("3840:2160") + fps + "scale=1920:1080:flags=bicubic,format=yuv420p10le,tonemapx=tonemap=mobius:desat=0:peak=1000" + strings.Replace(tonex, "apply_dovi=0", "apply_dovi=1", 1) + end},
	} {
		g, conv, err := Prepare(c.film, c.a, at1080)
		if err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		got := strings.TrimSuffix(strings.TrimPrefix(stepsOf(t, Spec{Path: "x", Grid: g, AudioTrack: -1, Convert: &conv}), "[0:v:0]"), "[v]")
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.what, got, c.want)
		}
		// The filters in it, and those that a run needs besides which begins in
		// the middle and converts the sound too.
		a := args(Spec{Path: "x", Grid: g, AudioTrack: 0, Convert: &conv}, 1, 8, 60)
		steps := got + "," + strings.TrimSuffix(strings.TrimPrefix(a[slices.Index(a, "-filter_complex")+1], "[0:v:0]"), "[v]") + "," + a[slices.Index(a, "-af")+1]
		for _, step := range strings.Split(steps, ",") {
			name, _, _ := strings.Cut(step, "=")
			if extra, known := map[string]bool{"bwdif": c.a.Bwdif, "tonemapx": c.a.Tonemapx, "zscale": c.a.Zscale, "tonemap": c.a.Tonemap}[name]; !known {
				if used[name] = true; !slices.Contains(basicFilters, name) {
					t.Errorf("%s: goes through %q, which no ffmpeg is asked for", c.what, name)
				}
			} else if !extra {
				t.Errorf("%s: goes through %q, which this ffmpeg does not have", c.what, name)
			}
		}
	}
	// And none is asked for that nothing uses: for want of it no film at all
	// would be converted.
	for _, name := range basicFilters {
		if !used[name] {
			t.Errorf("every ffmpeg is asked for the filter %q, which no kind of film here goes through", name)
		}
	}
	// What cannot be done is said, and nothing grey is made instead.
	for what, c := range map[string]struct {
		film PictureFacts
		a    Abilities
		want error
	}{
		"HDR10 with neither way":                 {film("hevc", 3840, 2160, pq), bare, ErrHDR},
		"HLG with neither way":                   {film("hevc", 1920, 1080, func(f *PictureFacts) { f.Transfer = "arib-std-b67" }), bare, ErrHDR},
		"Dolby Vision 5 with neither":            {film("hevc", 1920, 1080, func(f *PictureFacts) { f.DoVi = 5 }), bare, ErrDolbyVision},
		"Dolby Vision 5 without tonemapx":        {film("hevc", 1920, 1080, func(f *PictureFacts) { f.DoVi = 5 }), distribution, ErrDolbyVision},
		"an ordinary film with no encoder":       {film("h264", 1920, 1080, nil), Abilities{Basics: true}, ErrCannotConvert},
		"a film that says nothing of its timing": {PictureFacts{Width: 1920, Height: 1080}, shipped, ErrNoTiming},
		"a film without a size":                  {film("h264", 0, 0, nil), shipped, ErrNoTiming},
	} {
		if g, conv, err := Prepare(c.film, c.a, at1080); err != c.want || g.Valid() || conv.Num != 0 {
			t.Errorf("%s: %v with a list of %d cuts, want %v and nothing", what, err, len(g.Cuts), c.want)
		}
	}
}

// The script that measures how fast a PC converts takes a picture through the
// steps that are really run. It has them written out, so that it can be used
// anywhere there is an ffmpeg, and would otherwise measure what the program
// used to do.
func TestTheSpeedScriptMeasuresWhatIsRun(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "packaging", "speed-probe.sh"))
	if err != nil {
		t.Fatal(err)
	}
	noTonemapx := shippedFfmpeg
	noTonemapx.Tonemapx = false
	for _, c := range []struct {
		name string
		film PictureFacts
		a    Abilities
	}{
		{"STEPS_HD", PictureFacts{Codec: "h264", Width: 1920, Height: 1080, RateNum: 24000, RateDen: 1001, Matrix: "bt709", Primaries: "bt709", Transfer: "bt709"}, shippedFfmpeg},
		{"STEPS_OLD", PictureFacts{Codec: "mpeg4", Width: 720, Height: 576, RateNum: 25, RateDen: 1}, shippedFfmpeg},
		{"STEPS_TV", PictureFacts{Codec: "h264", Width: 1920, Height: 1080, RateNum: 25, RateDen: 1, FieldOrder: "tt", Matrix: "bt709", Primaries: "bt709", Transfer: "bt709"}, shippedFfmpeg},
		{"STEPS_TONEMAPX", PictureFacts{Codec: "hevc", Width: 3840, Height: 2160, RateNum: 24000, RateDen: 1001, Transfer: "smpte2084"}, shippedFfmpeg},
		{"STEPS_ZSCALE", PictureFacts{Codec: "hevc", Width: 3840, Height: 2160, RateNum: 24000, RateDen: 1001, Transfer: "smpte2084"}, noTonemapx},
	} {
		c.film.LastMs, c.film.EndMs = 9960, 10000
		g, conv, err := Prepare(c.film, c.a, at1080)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		steps := strings.TrimSuffix(strings.TrimPrefix(stepsOf(t, Spec{Path: "x", Grid: g, AudioTrack: -1, Convert: &conv}), "[0:v:0]"), "[v]")
		// The size it is brought to is the second one: the first is the film's.
		size := strings.LastIndex(steps, fmt.Sprintf("scale=%d:%d:", conv.W, conv.H))
		line := c.name + `="` + steps[:size] + strings.Replace(steps[size:], fmt.Sprintf("%d:%d", conv.W, conv.H), "SIZE", 1) + "\"\n"
		if !strings.Contains(strings.ReplaceAll(string(script), "\r", ""), "\n"+line) {
			t.Errorf("packaging/speed-probe.sh measures something else. What is run now, as it should stand there:\n%s", line)
		}
	}
}

// Whatever name for a matrix or for primaries a film comes with, the ffmpeg
// here takes it, and each step on the way knows what to do with it: not every
// name has numbers behind it in all of them, and one that has none can stop
// the whole run.
func TestFfmpegKnowsEveryColourByItsName(t *testing.T) {
	ffmpeg, _ := tools(t)
	hdr, err := abilitiesHere(t).toneFor(PQ)
	if err != nil {
		t.Fatal(err)
	}
	type try struct {
		own string // what the film's frames say, which is not always what is made of it
		Convert
	}
	var tries []try
	for own, m := range matrices {
		own = "colorspace=" + own
		tries = append(tries, try{own, Convert{Colour: Colour{Matrix: m}}}, try{own, Convert{Colour: Colour{Light: PQ, Matrix: m, Primaries: "bt2020"}, Tone: hdr}})
	}
	for own, p := range primaries {
		own = "color_primaries=" + own
		tries = append(tries, try{own, Convert{Colour: Colour{Primaries: p}}}, try{own, Convert{Colour: Colour{Light: HLG, Matrix: "bt2020nc", Primaries: p}, Tone: hdr}})
	}
	// Names that nothing is made of here. The film is taken for an ordinary
	// one, and ffmpeg must not stop at them either.
	for _, own := range []string{"colorspace=ictcp", "colorspace=smpte2085", "colorspace=chroma-derived-nc", "color_trc=log100", "color_trc=smpte428"} {
		tries = append(tries, try{own, Convert{}})
	}
	// All of them in one go, side by side, since each takes ffmpeg longer to
	// start than to do.
	var from, chains strings.Builder
	for n, c := range tries {
		// (The frames are of another size than the film's are said to be, so
		// that the scaler has something to do each time.)
		c.W, c.H, c.FrameW, c.FrameH = 64, 64, 48, 48
		if err := c.colourFits(); err != nil {
			t.Errorf("%+v: %v", c.Colour, err)
		}
		fmt.Fprintf(&from, "[a%d]", n)
		fmt.Fprintf(&chains, ";[a%d]setparams=%s,%s,nullsink", n, c.own, strings.Join(append(c.asTheFilmIs(), c.sizeAndColour()...), ","))
	}
	runFfmpeg(t, ffmpeg, nil, "-f", "lavfi", "-i", "color=gray:s=64x64:r=25:d=0.08,format=yuv420p10le",
		"-filter_complex", fmt.Sprintf("[0:v]split=%d[v]%s%s", len(tries)+1, from.String(), chains.String()), "-map", "[v]", "-f", "null", "-")
}
