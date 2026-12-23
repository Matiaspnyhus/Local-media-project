package hls

import "testing"

// The size of the converted picture: with square pixels, never enlarged,
// inside the frame its setting stands for (or nearly), and even both ways.
func TestTheConvertedPictureIsNeverEnlargedAndAlwaysEven(t *testing.T) {
	for _, c := range []struct {
		w, h, sarNum, sarDen, height int
		wantW, wantH                 int
		what                         string
	}{
		{1920, 1080, 1, 1, 1080, 1920, 1080, "full HD stays as it is"},
		{1920, 1080, 1, 1, 720, 1280, 720, "and is made smaller when asked"},
		{1920, 1080, 1, 1, 480, 854, 480, ""},
		{3840, 2160, 1, 1, 1080, 1920, 1080, "4K"},
		{3840, 1600, 1, 1, 1080, 1920, 800, "a wide 4K film fits the frame by its width"},
		{1920, 800, 1, 1, 1080, 1920, 800, "a wide film is not made higher"},
		{1920, 800, 1, 1, 720, 1280, 534, ""},
		{1280, 720, 1, 1, 1080, 1280, 720, "a small picture is not enlarged"},
		{640, 360, 1, 1, 1080, 640, 360, ""},
		{720, 576, 64, 45, 1080, 1024, 576, "a widescreen DVD is as wide as it is shown"},
		{720, 576, 16, 15, 1080, 768, 576, "a DVD in the old shape"},
		{720, 480, 32, 27, 1080, 854, 480, "an American widescreen DVD"},
		{720, 480, 8, 9, 1080, 640, 480, "and one in the old shape, whose pixels are narrow"},
		{1440, 1080, 4, 3, 1080, 1920, 1080, "HDV"},
		{1440, 1080, 4, 3, 720, 1280, 720, ""},
		{853, 480, 1, 1, 1080, 852, 480, "an odd width is rounded down, not up"},
		{1921, 1081, 1, 1, 1080, 1920, 1080, ""},
		{639, 479, 1, 1, 1080, 638, 478, ""},
		{1080, 1920, 1, 1, 1080, 1080, 1920, "an upright picture gets the frame turned on its side"},
		{1080, 1920, 1, 1, 720, 720, 1280, ""},
		{1080, 1920, 1, 1, 480, 480, 854, ""},
		{2160, 3840, 1, 1, 1080, 1080, 1920, "an upright picture in 4K"},
		{1200, 1600, 1, 1, 1080, 1080, 1440, "one that is upright and not as narrow"},
		{1600, 1200, 1, 1, 1080, 1440, 1080, "comes out as the same one lying down does"},
		{1080, 1080, 1, 1, 1080, 1080, 1080, "a square picture"},
		{2160, 2160, 1, 1, 720, 720, 720, ""},
		{720, 576, 1, 2, 1080, 360, 576, "a picture is upright if it is once its pixels are square"},
		{576, 720, 16, 9, 480, 682, 480, "and not if it only is stored that way"},
		{1920, 1088, 1, 1, 1080, 1920, 1088, "a few lines more than the frame has are left"},
		{1920, 1090, 1, 1, 1080, 1920, 1090, ""},
		{1088, 1920, 1, 1, 1080, 1088, 1920, "also in an upright picture"},
		{1920, 1093, 1, 1, 1080, 1920, 1092, "13 of them at most"},
		{1920, 1094, 1, 1, 1080, 1896, 1080, "and with one more the picture is made to fit"},
		{1944, 1080, 1, 1, 1080, 1944, 1080, "the same goes for its width"},
		{1946, 1080, 1, 1, 1080, 1920, 1066, ""},
		{1280, 728, 1, 1, 720, 1280, 728, ""},
		{1280, 736, 1, 1, 720, 1252, 720, ""},
		{1920, 1088, 1, 1, 720, 1270, 720, "a picture that has to be made smaller is made to fit all the way"},
		{4096, 2160, 1, 1, 1080, 1920, 1012, "cinema 4K"},
		{320, 180, 1, 1, 1080, 320, 180, ""},
		{3, 3, 1, 1, 1080, 2, 2, "nothing comes out smaller than the encoder takes"},
		{1920, 1080, 0, 0, 1080, 1920, 1080, "a pixel shape that says nothing is square"},
		{0, 1080, 1, 1, 1080, 0, 0, "no picture, no size"},
		{1920, 1080, 1, 1, 0, 0, 0, ""},
	} {
		w, h := Fit(c.w, c.h, c.sarNum, c.sarDen, c.height)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%d by %d with %d:%d pixels, for %dp: %d by %d, want %d by %d %s", c.w, c.h, c.sarNum, c.sarDen, c.height, w, h, c.wantW, c.wantH, c.what)
		}
	}
	// And for any picture at all.
	for w := 16; w <= 4100; w += 37 {
		for h := 16; h <= 2200; h += 29 {
			for _, sar := range [][2]int{{1, 1}, {64, 45}, {8, 9}, {4, 3}} {
				for _, height := range []int{1080, 720, 480} {
					gw, gh := Fit(w, h, sar[0], sar[1], height)
					shown := float64(w) * float64(sar[0]) / float64(sar[1])
					if gw < 2 || gh < 2 || gw%2 != 0 || gh%2 != 0 || gh > h || float64(gw) >= shown+1 {
						t.Fatalf("%d by %d with %d:%d pixels, for %dp, comes out %d by %d", w, h, sar[0], sar[1], height, gw, gh)
					}
					// It stays inside the frame, whichever way round, unless it
					// was hardly larger and has kept its size.
					fw, fh := Frame(height)
					if shown < float64(h) {
						fw, fh = fh, fw
					}
					kept := float64(gw) > shown-2 && gh > h-2
					if kept != Fits(w, h, sar[0], sar[1], height) {
						t.Fatalf("%d by %d with %d:%d pixels, for %dp, comes out %d by %d, and is said to keep its size: %v", w, h, sar[0], sar[1], height, gw, gh, !kept)
					}
					if (gw > fw || gh > fh) && (!kept || gw > fw+fw/80 || gh > fh+fh/80) {
						t.Fatalf("%d by %d with %d:%d pixels, for %dp, comes out %d by %d, larger than the frame", w, h, sar[0], sar[1], height, gw, gh)
					}
					// An upright picture comes out as it would lying down.
					if tw, th := Fit(h, w, 1, 1, height); sar == [2]int{1, 1} && (tw != gh || th != gw) {
						t.Fatalf("%d by %d, for %dp, comes out %d by %d, and turned on its side %d by %d", w, h, height, gw, gh, tw, th)
					}
					// The shape is kept, as nearly as whole even numbers can.
					if got, want := float64(gw)/float64(gh), shown/float64(h); gw > 64 && gh > 64 && (got/want > 1.04 || want/got > 1.04) {
						t.Fatalf("%d by %d with %d:%d pixels, for %dp, comes out %d by %d: %.3f wide for its height, where the picture is %.3f", w, h, sar[0], sar[1], height, gw, gh, got, want)
					}
				}
			}
		}
	}
}

// The frame that a setting stands for, and what fits it.
func TestTheFrameOfEachSetting(t *testing.T) {
	for lines, want := range map[int][2]int{1080: {1920, 1080}, 720: {1280, 720}, 480: {854, 480}, 2160: {3840, 2160}} {
		if w, h := Frame(lines); w != want[0] || h != want[1] {
			t.Errorf("the frame of %d lines is %d by %d, want %d by %d", lines, w, h, want[0], want[1])
		}
	}
	for _, c := range []struct {
		w, h, sarNum, sarDen, lines int
		want                        bool
	}{
		{1920, 1080, 1, 1, 1080, true},
		{1920, 1080, 1, 1, 720, false},
		{1920, 1088, 1, 1, 1080, true}, // as many files store 1080p
		{1080, 1920, 1, 1, 1080, true}, // upright
		{1080, 1920, 1, 1, 720, false},
		{853, 480, 1, 1, 480, true},    // the odd pixel it loses does not count
		{720, 576, 64, 45, 480, false}, // a DVD, 1024 by 576 as it is shown
		{1440, 1080, 4, 3, 1080, true},
		{0, 0, 0, 0, 1080, true}, // nothing is known, so nothing is said to be lost
		{1920, 0, 1, 1, 480, true},
	} {
		if got := Fits(c.w, c.h, c.sarNum, c.sarDen, c.lines); got != c.want {
			t.Errorf("%d by %d with %d:%d pixels keeps its size at %d lines: %v, want %v", c.w, c.h, c.sarNum, c.sarDen, c.lines, got, c.want)
		}
	}
	// A film's facts give the picture as it is stored. What counts is how
	// it stands once it has been turned, its pixels with it: pixels that
	// were wide are then narrow, and the picture keeps its new height.
	for turn, want := range map[int][4]int{0: {1920, 1080, 1920, 1080}, 90: {1080, 1920, 810, 1440}, 180: {1920, 1080, 1920, 1080}, 270: {1080, 1920, 810, 1440}} {
		square, wide := PictureFacts{Width: 1920, Height: 1080, SarNum: 1, SarDen: 1, Rotation: turn}, PictureFacts{Width: 1440, Height: 1080, SarNum: 4, SarDen: 3, Rotation: turn}
		if w, h := square.Size(1080); w != want[0] || h != want[1] {
			t.Errorf("a picture stored as 1920 by 1080, turned by %d degrees, comes out %d by %d, want %d by %d", turn, w, h, want[0], want[1])
		}
		if w, h := wide.Size(1080); w != want[2] || h != want[3] {
			t.Errorf("a picture stored as 1440 by 1080 with wide pixels, turned by %d degrees, comes out %d by %d, want %d by %d", turn, w, h, want[2], want[3])
		}
	}
}
