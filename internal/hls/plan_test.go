package hls

import (
	"testing"
)

// shippedFfmpeg is what the ffmpeg that comes with the program can do, as
// far as it matters here, and plainFfmpeg one that has nothing but what every
// build has.
var (
	shippedFfmpeg = Abilities{X264: true, Basics: true, Tonemapx: true, Zscale: true, Tonemap: true, Bwdif: true}
	plainFfmpeg   = Abilities{X264: true, Basics: true}
)

// What a viewer will get, and what they lose, is said before anything is
// converted, and from as little as is known by then.
func TestWhatBecomesOfAFilmIsForeseen(t *testing.T) {
	for _, c := range []struct {
		what  string
		film  PictureFacts
		lines int
		able  Abilities
		want  Outcome
	}{
		// Little is known: what the library keeps about each file.
		{"a film of which only the size is known", PictureFacts{Width: 1920, Height: 800}, 1080, plainFfmpeg, Outcome{W: 1920, H: 800}},
		{"at a lower setting", PictureFacts{Width: 1920, Height: 800}, 720, plainFfmpeg, Outcome{W: 1280, H: 534, Smaller: true}},
		{"a film of which nothing is known", PictureFacts{}, 1080, plainFfmpeg, Outcome{}},
		{"HDR in 4K", PictureFacts{Width: 3840, Height: 2160, Transfer: "smpte2084"}, 1080, shippedFfmpeg, Outcome{W: 1920, H: 1080, Smaller: true, HDR: true}},
		{"HDR from television", PictureFacts{Width: 1920, Height: 1080, Transfer: "arib-std-b67"}, 1080, shippedFfmpeg, Outcome{W: 1920, H: 1080, HDR: true}},
		{"Dolby Vision 5, by its profile alone", PictureFacts{Width: 1920, Height: 1080, DoVi: 5}, 1080, shippedFfmpeg, Outcome{W: 1920, H: 1080, HDR: true, DolbyVision: true}},
		{"Dolby Vision 8, by its profile alone", PictureFacts{Width: 1920, Height: 1080, DoVi: 8}, 1080, shippedFfmpeg, Outcome{W: 1920, H: 1080, HDR: true, DolbyVision: true}},
		{"Dolby Vision over an ordinary picture", PictureFacts{Width: 1920, Height: 1080, DoVi: 8, DoViBase: 2}, 1080, plainFfmpeg, Outcome{W: 1920, H: 1080, DolbyVision: true}},
		// More lines than the setting has, but only just.
		{"1088 lines", PictureFacts{Width: 1920, Height: 1088}, 1080, plainFfmpeg, Outcome{W: 1920, H: 1088}},
		// Clips from phones.
		{"a clip recorded upright", PictureFacts{Width: 1080, Height: 1920}, 1080, plainFfmpeg, Outcome{W: 1080, H: 1920}},
		{"one that is turned upright", PictureFacts{Width: 1920, Height: 1080, Rotation: 90}, 720, plainFfmpeg, Outcome{W: 720, H: 1280, Smaller: true}},
		{"an iPhone's, in HDR", PictureFacts{Width: 1920, Height: 1080, Rotation: 270, Transfer: "arib-std-b67", DoVi: 8, DoViBase: 4}, 1080, shippedFfmpeg, Outcome{W: 1080, H: 1920, HDR: true, DolbyVision: true}},
		// Television.
		{"half-pictures, made whole", PictureFacts{Codec: "h264", Width: 1920, Height: 1080, FieldOrder: "tt", RateNum: 25, RateDen: 1}, 1080, shippedFfmpeg, Outcome{W: 1920, H: 1080}},
		{"half-pictures, and no filter to make them whole", PictureFacts{Codec: "h264", Width: 1920, Height: 1080, FieldOrder: "tt", RateNum: 25, RateDen: 1}, 1080, plainFfmpeg, Outcome{W: 1920, H: 1080, Combed: true}},
		{"half-pictures lying on their side", PictureFacts{Codec: "h264", Width: 1920, Height: 1080, FieldOrder: "bb", Rotation: 90}, 1080, shippedFfmpeg, Outcome{W: 1080, H: 1920, Combed: true}},
		{"a file that does not say", PictureFacts{Codec: "h264", Width: 1920, Height: 1080}, 1080, plainFfmpeg, Outcome{W: 1920, H: 1080}},
	} {
		got, err := Foresee(c.film, c.able, Setting{Lines: c.lines})
		if err != nil || got != c.want {
			t.Errorf("%s: %+v (%v), want %+v", c.what, got, err, c.want)
		}
	}
	// Many pictures a second, and a PC that has no time for all of them.
	for _, c := range []struct {
		num, den         int64
		halved           bool
		wantNum, wantDen int64
	}{
		{24000, 1001, false, 24000, 1001}, {25, 1, false, 25, 1}, {30000, 1001, false, 30000, 1001}, {30, 1, false, 30, 1},
		{50, 1, true, 25, 1}, {60000, 1001, true, 30000, 1001}, {60, 1, true, 30, 1},
		{48, 1, true, 24, 1}, {75, 2, true, 75, 4}, // (no film comes with these; the arithmetic must hold)
	} {
		film := PictureFacts{Codec: "h264", Width: 1280, Height: 720, SarNum: 1, SarDen: 1, LastMs: 9960, EndMs: 10000, RateNum: c.num, RateDen: c.den}
		for _, halve := range []bool{true, false} {
			s := at1080
			s.HalveFast = halve
			wantNum, wantDen := c.num, c.den
			if halve {
				wantNum, wantDen = c.wantNum, c.wantDen
			}
			o, err := Foresee(film, plainFfmpeg, s)
			g, conv, errToo := Prepare(film, plainFfmpeg, s)
			if err != nil || errToo != nil || o.Halved != (halve && c.halved) || conv.Num != wantNum || conv.Den != wantDen || !g.Valid() {
				t.Errorf("%d/%d pictures a second, to be halved if fast: %v: said to be halved: %v, converted at %d/%d (%v, %v); want %v and %d/%d",
					c.num, c.den, halve, o.Halved, conv.Num, conv.Den, err, errToo, halve && c.halved, wantNum, wantDen)
			}
		}
	}
}

// The forecast and the conversion agree, for every kind of film and with
// every ffmpeg: what is said to be impossible is not tried, what is said to
// be lost is, and the size is the one that was promised.
func TestAConversionIsWhatWasForeseen(t *testing.T) {
	var able []Abilities
	for n := range 1 << 6 {
		bit := func(k int) bool { return n>>k&1 == 1 }
		able = append(able, Abilities{X264: bit(0), Basics: bit(1), Tonemapx: bit(2), Zscale: bit(3), Tonemap: bit(4), Bwdif: bit(5)})
	}
	var films []PictureFacts
	for _, codec := range []string{"h264", "hevc", "mpeg2video", ""} {
		for _, light := range []PictureFacts{{}, {Transfer: "bt709"}, {Transfer: "smpte2084"}, {Transfer: "arib-std-b67"}, {DoVi: 5}, {DoVi: 8}, {DoVi: 8, DoViBase: 2}, {DoVi: 7, Transfer: "smpte2084"}} {
			for _, turn := range []int{0, 90} {
				for _, order := range []string{"", "progressive", "tt"} {
					f := light
					f.Codec, f.Rotation, f.FieldOrder = codec, turn, order
					f.Width, f.Height, f.SarNum, f.SarDen, f.LastMs, f.EndMs, f.RateNum, f.RateDen = 1440, 1080, 4, 3, 9960, 10000, 50, 1
					films = append(films, f)
				}
			}
		}
	}
	tried, refused := 0, 0
	for _, a := range able {
		for _, f := range films {
			for _, s := range []Setting{at1080, {Lines: 720, Preset: UltraFast, MaxRateK: 3000, HalveFast: true}} {
				o, errBefore := Foresee(f, a, s)
				g, c, err := Prepare(f, a, s)
				if err != errBefore {
					t.Fatalf("%+v with %+v: foreseen: %v; when it came to it: %v", f, a, errBefore, err)
				}
				hdr := f.Transfer == "smpte2084" || f.Transfer == "arib-std-b67" || f.DoVi == 5 || f.DoVi == 8 && f.DoViBase == 0
				var want error
				switch {
				case !a.X264 || !a.Basics:
					want = ErrCannotConvert
				case f.DoVi == 5 && !a.Tonemapx:
					want = ErrDolbyVision
				case hdr && !a.Tonemapx && !(a.Zscale && a.Tonemap):
					want = ErrHDR
				}
				if err != want {
					t.Fatalf("%+v with %+v: %v, want %v", f, a, err, want)
				}
				if err != nil {
					if refused++; g.Valid() || c.Num != 0 || o != (Outcome{}) {
						t.Fatalf("%+v with %+v: refused, and something is returned all the same: %+v %+v", f, a, c, o)
					}
					continue
				}
				tried++
				if o.W != c.W || o.H != c.H || o.Halved != (c.Num == 25) || o.HDR != (c.Tone != NoTone) || o.HDR != hdr || o.DolbyVision != (f.DoVi > 0) ||
					o.Smaller != (s.Lines == 720) || o.Combed && c.Deinterlace || (f.FieldOrder == "tt") != (o.Combed || f.FieldOrder == "tt" && c.Deinterlace) ||
					c.Deinterlace && !a.Bwdif || c.Preset != s.Preset || c.MaxRateK != s.MaxRateK {
					t.Fatalf("%+v with %+v at %+v:\nforeseen  %+v\nconverted %+v", f, a, s, o, c)
				}
				if err := c.fits(g); err != nil {
					t.Fatalf("%+v with %+v: %v", f, a, err)
				}
			}
		}
	}
	if tried < 1000 || refused < 1000 {
		t.Errorf("%d conversions were made ready and %d refused, too few of one to say anything", tried, refused)
	}
	// A setting that makes no sense is said to be one, and not put down to
	// the film.
	film := films[0]
	for _, s := range []Setting{{}, {Lines: 0, MaxRateK: 1000}, {Lines: -720, MaxRateK: 1000}, {Lines: 720}, {Lines: 720, MaxRateK: -5}, {Lines: 720, MaxRateK: 1 << 30}} {
		if _, _, err := Prepare(film, shippedFfmpeg, s); err == nil || err == ErrNoTiming || err == ErrCannotConvert {
			t.Errorf("asked for %+v: %v", s, err)
		}
	}
}

// The encoder's efforts by the names they are given in settings.
func TestAPresetIsFoundByItsName(t *testing.T) {
	for word, want := range map[string]Preset{"veryfast": VeryFast, "superfast": SuperFast, "ultrafast": UltraFast} {
		if got, err := ParsePreset(word); got != want || err != nil {
			t.Errorf("%q is preset %d (%v), want %d", word, got, err, want)
		}
	}
	for _, word := range []string{"", "medium", "VeryFast", "veryfast ", "veryfast,nice"} {
		if got, err := ParsePreset(word); err == nil {
			t.Errorf("%q is taken for preset %d", word, got)
		}
	}
}
