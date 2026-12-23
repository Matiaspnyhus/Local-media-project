package hls

import (
	"errors"
	"fmt"
)

// This file is where it is decided how a film's picture is converted. All
// that depends on the film and on this PC's ffmpeg is decided here and
// nowhere else: Prepare takes what is known about both, and the setting that
// was chosen, and returns what a Spec needs. Foresee says beforehand whether
// that will work and what the viewer loses by it.

// Setting is how good the converted picture is to be. It is chosen
// elsewhere, by what this PC has time for and what the device can take.
type Setting struct {
	// Lines is the frame the picture is made to fit (see Fit).
	Lines int
	// Preset is how much work the encoder puts into each frame, and MaxRateK
	// the most the picture may take, in thousands of bits a second.
	Preset   Preset
	MaxRateK int
	// HalveFast says that of a film with more than 30 pictures a second only
	// every second one is converted.
	HalveFast bool
}

// ParsePreset finds a preset by the name the encoder has for it.
func ParsePreset(word string) (Preset, error) {
	for _, p := range []Preset{VeryFast, SuperFast, UltraFast} {
		if word == p.word() {
			return p, nil
		}
	}
	return VeryFast, fmt.Errorf("the converter knows no effort by the name %q", word)
}

// ErrNoTiming means that a film's picture cannot be converted because the
// file does not say enough about when its frames are shown. (The other
// reasons a film can be refused for are ErrCannotConvert, ErrHDR and
// ErrDolbyVision.)
var ErrNoTiming = errors.New("the film does not say enough about its picture to be cut into chunks")

// Outcome is what becomes of a film's picture when it is converted. All that
// is said in it is a loss, except the size.
type Outcome struct {
	// W and H are how many pixels wide and high the picture comes out. Both
	// are 0 if the film's own size is not known.
	W, H int
	// Smaller says that this is less than the film has.
	Smaller bool
	// HDR and DolbyVision say that the film has one or the other and is
	// shown in normal colour. A film in Dolby Vision is mostly in HDR too.
	HDR, DolbyVision bool
	// Halved says that every second picture is left out.
	Halved bool
	// Combed says that the film's frames are made up of two half-pictures
	// and stay that way: moving things have edges like a comb.
	Combed bool
}

// Foresee says what becomes of a film's picture when it is converted by this
// ffmpeg at this setting, or why it cannot be: ErrCannotConvert, ErrHDR or
// ErrDolbyVision, and no other.
//
// It can be asked with only some of the facts, before ProbePicture has
// looked at the film. What it goes by is the picture's size, the shape of
// its pixels and how it is turned, its frame rate, its transfer and its
// Dolby Vision profile. The more of these are missing the less it foresees:
// a film not known to be HDR is not said to lose it. Once the facts are
// there it can be asked again, and Prepare goes by the same.
func Foresee(f PictureFacts, a Abilities, s Setting) (Outcome, error) {
	if !a.CanConvert() {
		return Outcome{}, ErrCannotConvert
	}
	light := f.light()
	if _, err := a.toneFor(light); err != nil {
		return Outcome{}, err
	}
	w, h, sarNum, sarDen := f.upright()
	o := Outcome{
		Smaller:     !Fits(w, h, sarNum, sarDen, s.Lines),
		HDR:         light != NormalLight,
		DolbyVision: f.DoVi > 0,
		Halved:      s.HalveFast && f.RateDen > 0 && f.RateNum > 30*f.RateDen,
		Combed:      f.Interlaced() && !f.deinterlace(a),
	}
	o.W, o.H = Fit(w, h, sarNum, sarDen, s.Lines)
	return o, nil
}

// Prepare works out how a film's picture is converted by this ffmpeg at this
// setting: the list of cuts for the film, and the way to make them, which
// together go into a Spec. The error is one of those of Foresee, or
// ErrNoTiming, or says what is wrong with the setting.
func Prepare(f PictureFacts, a Abilities, s Setting) (Grid, Convert, error) {
	o, err := Foresee(f, a, s)
	if err == nil && s.Lines <= 0 {
		err = fmt.Errorf("the picture is to be made to fit a frame of %d lines", s.Lines)
	}
	if err != nil {
		return Grid{}, Convert{}, err
	}
	if o.Halved {
		// The converted picture runs at half the film's rate, and is cut by
		// that rate's clock.
		if f.RateNum%2 == 0 {
			f.RateNum /= 2 // 50 becomes 25, 60000/1001 becomes 30000/1001
		} else {
			f.RateDen *= 2
		}
	}
	g, c := f.Lattice()
	if !g.Valid() || o.W < 2 || o.H < 2 {
		return Grid{}, Convert{}, ErrNoTiming
	}
	c.W, c.H, c.Preset, c.MaxRateK = o.W, o.H, s.Preset, s.MaxRateK
	c.Deinterlace = f.deinterlace(a)
	c.Tone, _ = a.toneFor(c.Colour.Light)
	if err := c.fits(g); err != nil {
		return Grid{}, Convert{}, err
	}
	return g, c, nil
}

// deinterlace reports whether the step that makes whole frames out of
// half-pictures is put into this film's conversion (see mayInterlace).
func (f PictureFacts) deinterlace(a Abilities) bool {
	return a.Bwdif && f.mayInterlace()
}
