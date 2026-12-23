package hls

import "math"

// This file is the rule for how large a converted picture comes out.
//
// The rule is needed in two places: here, where the converter is told the
// size, and where it is decided what becomes of a film and the viewer is
// told what they get (package playback). Written down twice it would come
// apart, and the viewer would be told one size and shown another. So it is
// exported, for the other place to ask.

// Frame is the frame that a setting of so many lines stands for: 16:9, so
// 1920 by 1080 for 1080 lines, 1280 by 720 for 720 and 854 by 480 for 480.
func Frame(lines int) (w, h int) {
	return (lines*16/9 + 1) &^ 1, lines
}

// frameSlack is how much larger than the frame a picture may be and still be
// left at its size: an eightieth part, which is 13 lines at 1080, 9 at 720
// and 6 at 480. Encoders work in blocks of 16 lines, 1080 is not a whole
// number of them, and so many files made from 1080p hold 1088 lines, or a
// few more. To make such a picture smaller by less than a hundredth would
// blur all of it and save nothing.
const frameSlack = 80

// shrink is what a picture's sides are multiplied by to make it fit the
// frame of a setting: 1 if it is left as it is, never more. shown is its
// width with square pixels.
func shrink(shown, h float64, lines int) float64 {
	wide, high := Frame(lines)
	fw, fh := float64(wide), float64(high)
	if h > shown {
		// A picture that stands upright gets the frame turned on its side.
		// 1080 by 1920 is as much picture, and as much work, as 1920 by
		// 1080: a clip filmed with the phone held upright must not lose
		// two thirds of it to fit into a frame that lies down.
		fw, fh = fh, fw
	}
	if shown <= fw+fw/frameSlack && h <= fh+fh/frameSlack {
		return 1
	}
	return min(1, fw/shown, fh/h)
}

// Fit returns how many pixels wide and high a picture comes out when it is
// converted at a setting of so many lines (1080, 720, 480). The picture is
// given as it stands once it has been turned upright: w by h pixels stored,
// each of the shape sarNum:sarDen (1:1 is square, and is assumed when a
// number makes no sense). It comes out
//
//   - with square pixels: a picture stored with wider or narrower ones keeps
//     its height and is given the width it is shown at;
//   - never enlarged: no higher than it is stored, and no wider than it is
//     shown (give or take the fraction of a pixel that rounding costs);
//   - inside the setting's frame (see Frame), turned on its side for a
//     picture that is higher than it is wide, so that neither a very wide
//     film nor a tall one is more work than the setting suggests. A picture
//     larger than its frame by no more than a few lines keeps its size (see
//     frameSlack);
//   - with an even width and height, which the encoder insists on.
//
// A picture without a size gets none: 0 by 0.
func Fit(w, h, sarNum, sarDen, lines int) (int, int) {
	if w <= 0 || h <= 0 || lines <= 0 {
		return 0, 0
	}
	shown := shownWidth(w, sarNum, sarDen)
	scale := shrink(shown, float64(h), lines)
	even := func(v float64) int {
		n := 2 * int(math.Round(v*scale/2))
		if float64(n) >= v+1 {
			n -= 2 // an odd size is rounded down, not up
		}
		return max(n, 2)
	}
	return even(shown), even(float64(h))
}

// Fits reports whether a picture keeps its size when it is converted at a
// setting of so many lines, give or take the last odd pixel: nothing of its
// size is lost then. The picture is given as for Fit. One whose size is not
// known is taken to fit, since nothing can be said to be lost.
func Fits(w, h, sarNum, sarDen, lines int) bool {
	return w <= 0 || h <= 0 || lines <= 0 || shrink(shownWidth(w, sarNum, sarDen), float64(h), lines) == 1
}

// shownWidth is how wide a picture is once its pixels are made square.
func shownWidth(w, sarNum, sarDen int) float64 {
	if sarNum <= 0 || sarDen <= 0 {
		sarNum, sarDen = 1, 1
	}
	return float64(w) * float64(sarNum) / float64(sarDen)
}

// upright returns the picture's size and the shape of its pixels as they
// are once ffmpeg has turned it the way it is meant to be seen, which it
// does before anything else is done to the picture.
func (f PictureFacts) upright() (w, h, sarNum, sarDen int) {
	if f.Rotation == 90 || f.Rotation == 270 {
		return f.Height, f.Width, f.SarDen, f.SarNum
	}
	return f.Width, f.Height, f.SarNum, f.SarDen
}

// Size returns how many pixels wide and high this film's picture comes out
// when it is converted at a setting of so many lines (see Fit).
func (f PictureFacts) Size(lines int) (w, h int) {
	w, h, sarNum, sarDen := f.upright()
	return Fit(w, h, sarNum, sarDen, lines)
}
