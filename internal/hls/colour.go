package hls

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
)

// This file is about colour: what a film's colours are, going by what is
// known about it, and the steps that turn them into the one kind that every
// device shows alike.
//
// A picture is stored as numbers, and four conventions say what colours the
// numbers stand for:
//
//   - the matrix: how brightness and the two colour differences that are
//     stored were worked out from red, green and blue. BT.601 for standard
//     definition, BT.709 for HD, BT.2020 for UHD.
//   - the primaries: which red, which green and which blue are meant.
//   - the transfer: how much light a stored brightness stands for. Ordinary
//     video has one curve for this, or as good as; HDR has two others.
//   - the range: whether black and white are stored as 16 and 235, as in
//     nearly all video ("limited", or "tv"), or as 0 and 255 ("full", "pc").
//
// Told the wrong one, a player shows wrong colours, and one that is told
// nothing guesses, each in its own way. So a converted picture is always the
// same kind, BT.709 in limited range, whatever the film was, and always says
// so: the guess is made once, here, and the picture is made to agree with it.
//
// What the film is comes from the facts and not from what its frames say
// while they are converted. The two may differ (some files are labelled and
// their frames are not, in others it is the other way round), and a run that
// starts in the middle of a film must take it for the same thing as one that
// starts at the top.

// Light is how a film stores brightness.
type Light int

const (
	// NormalLight is ordinary video.
	NormalLight Light = iota
	// PQ is the HDR of films on UHD discs and from streaming services: HDR10
	// and HDR10+, and Dolby Vision that is stored as one of these with notes
	// beside it (profiles 7 and 8.1). A brightness stands for a fixed amount
	// of light, up to 10,000 nits; an ordinary screen has a few hundred.
	PQ
	// HLG is the HDR of television, and what iPhones record (Dolby Vision
	// profile 8.4 is HLG with notes beside it).
	HLG
	// DolbyVision is Dolby Vision whose picture is stored in colours of its
	// own (profile 5, and its counterpart among AV1 films). Without the notes
	// that come with every frame it is purple and green.
	DolbyVision
)

// Colour is what a film's colours are, as far as the converter has to be
// told. The zero value is ordinary BT.709 in limited range, with which
// nothing has to be done.
type Colour struct {
	Light Light
	// Matrix and Primaries are named as ffmpeg names them, and are always
	// names from the lists below. Empty stands for BT.709's.
	Matrix    string
	Primaries string
	// Full says that black and white are stored as 0 and 255.
	Full bool
	// RGB says that the picture is stored as red, green and blue, and so has
	// no matrix. Palette says that it is, by way of a list of at most 256
	// colours, as very old clips are.
	RGB     bool
	Palette bool
	// Grey says that nothing but brightness is stored, as in some films in
	// black and white. (Most of those are stored as colour films are, with
	// colours that are all grey, and are nothing special.)
	Grey bool
}

// names returns the matrix and the primaries by ffmpeg's names for them.
func (k Colour) names() (matrix, prims string) {
	return cmp.Or(k.Matrix, "bt709"), cmp.Or(k.Primaries, "bt709")
}

// usual reports whether the colours are those that a converted picture has,
// but for how brightness is stored.
func (k Colour) usual() bool {
	matrix, prims := k.names()
	return matrix == "bt709" && prims == "bt709"
}

// The names of matrices and primaries that the filters used here know, by the
// names ffprobe gives them. What a film says of itself reaches a command line
// only by way of these.
var (
	matrices = map[string]string{"bt709": "bt709", "bt470bg": "bt470bg", "smpte170m": "smpte170m", "smpte240m": "smpte240m",
		"fcc": "fcc", "ycgco": "ycgco", "bt2020nc": "bt2020nc",
		// BT.2020 worked out in another order, which no film uses and no
		// filter here undoes. The ordinary BT.2020 is the nearest thing.
		"bt2020c": "bt2020nc"}
	primaries = map[string]string{"bt709": "bt709", "bt470m": "bt470m", "bt470bg": "bt470bg", "smpte170m": "smpte170m", "smpte240m": "smpte240m",
		"film": "film", "bt2020": "bt2020", "smpte428": "smpte428", "smpte431": "smpte431", "smpte432": "smpte432", "ebu3213": "ebu3213"}
)

// hdLines is how many lines a picture must be stored with for a player to
// take it for HD, and its colours for BT.709, when the film does not say.
const hdLines = 720

// light works out how the film stores brightness.
func (f PictureFacts) light() Light {
	switch {
	case f.DoVi == 5:
		return DolbyVision
	case f.Transfer == "smpte2084":
		return PQ
	case f.Transfer == "arib-std-b67":
		return HLG
	case f.DoVi == 0 || f.Transfer != "":
		return NormalLight
	}
	// Dolby Vision in a film that does not say how the picture under it is
	// stored. A number that comes with the profile does (see DoViBase), and
	// failing that the profile: two have ordinary video under them, AV1's is
	// like profile 5, and under all others there is HDR10.
	switch {
	case f.DoViBase == 2 || f.DoViBase == 0 && (f.DoVi == 4 || f.DoVi == 9):
		return NormalLight
	case f.DoViBase == 4:
		return HLG
	case f.DoViBase == 0 && f.DoVi == 10:
		return DolbyVision
	}
	return PQ
}

// rgb reports whether the picture is stored as red, green and blue. That
// goes by how its frames are stored. A film can also say so in place of a
// matrix, and some say it that are stored in brightness and colour like any
// other: it counts only where nothing else is known.
func (f PictureFacts) rgb() bool {
	if f.Pixels == "" {
		return f.Matrix == "gbr"
	}
	return strings.HasPrefix(f.Pixels, "gbr") || strings.Contains(f.Pixels, "rgb") || strings.Contains(f.Pixels, "bgr") || f.Pixels == "pal8"
}

// grey reports whether only the brightness of the picture is stored ("gray",
// "gray10le", ..., and "ya8" where it can be seen through as well).
func (f PictureFacts) grey() bool {
	return strings.HasPrefix(f.Pixels, "gray") || strings.HasPrefix(f.Pixels, "ya")
}

// Colour works out what the film's colours are. What the film says counts.
// Where it says nothing, it is taken for what players take it for, because
// the converted picture is to look as the film itself does:
//
//   - The matrix is BT.709's for a picture stored with 720 lines or more, and
//     BT.601's for a smaller one. That goes by the lines alone, as it does in
//     browsers: a wide film cut down to 1280 by 534 counts as a small one,
//     unless its bars are stored and only not to be seen.
//   - The primaries go with the matrix: BT.709's with BT.709's. With BT.601's
//     they are those of American television in a small picture, and BT.709's in
//     a large one, which was only given the wrong matrix.
//   - HDR is taken to be BT.2020, which it nearly always is.
//   - A film in VP8, an older format of the web, is taken to say nothing.
//     The format has only one word for its colours, BT.601's, which ffmpeg
//     passes on, and browsers pay no heed to it in HD.
//
// Ordinary video is all taken to have the same curve. There are several by
// name, and they are nearly the same, except for one: many European DVDs are
// labelled with a much steeper curve that their makers never used and that
// televisions and most players ignore. So it is ignored here.
func (f PictureFacts) Colour() Colour {
	c := Colour{Light: f.light(), RGB: f.rgb(), Palette: f.Pixels == "pal8", Grey: f.grey()}
	// (The colours Dolby Vision keeps to itself come with their own note of
	// the range, which is followed when they are turned into others.)
	c.Full = !c.RGB && c.Light != DolbyVision && (f.Range == "pc" || strings.HasPrefix(f.Pixels, "yuvj"))
	if c.Grey && c.Light == NormalLight {
		return c // grey is the same grey by any matrix and any primaries
	}
	m, p := matrices[f.Matrix], primaries[f.Primaries]
	if f.Codec == "vp8" {
		m, p = "", ""
	}
	hd := f.Height+f.CutLines >= hdLines
	switch {
	case m != "" && !c.RGB:
	case c.Light != NormalLight || p == "bt2020":
		m = "bt2020nc"
	case hd || c.RGB:
		m = "bt709"
	default:
		m = "smpte170m"
	}
	switch {
	case p != "":
	case c.Light != NormalLight || m == "bt2020nc":
		p = "bt2020"
	case hd || m == "bt709":
		p = "bt709"
	default:
		p = "smpte170m"
	}
	if m != "bt709" {
		c.Matrix = m
	}
	if p != "bt709" {
		c.Primaries = p
	}
	return c
}

// Tone is the way HDR is made into normal colour.
type Tone int

const (
	// NoTone is for a film in normal colour, which needs none.
	NoTone Tone = iota
	// ToneTonemapx is the filter of that name, which the ffmpeg that is
	// shipped with the program has: quick, and the only one that knows what to
	// do with Dolby Vision's own colours.
	ToneTonemapx
	// ToneZscale is a chain of the filters zscale and tonemap, which most
	// other builds of ffmpeg have. It gives the same picture for nearly three
	// times the work.
	ToneZscale
)

// Why the picture of a film cannot be converted by the ffmpeg on this PC.
var (
	ErrCannotConvert = errors.New("the ffmpeg on this PC cannot convert pictures")
	ErrHDR           = errors.New("the ffmpeg on this PC cannot turn HDR into normal colour")
	ErrDolbyVision   = errors.New("the ffmpeg on this PC cannot turn this kind of Dolby Vision (profile 5) into normal colour")
)

// toneFor chooses the way to make a film normal, or says why there is none.
// A film is refused rather than converted without: HDR shown as if it were
// normal colour is grey and flat.
func (a Abilities) toneFor(l Light) (Tone, error) {
	switch {
	case l == NormalLight:
		return NoTone, nil
	case a.Tonemapx:
		return ToneTonemapx, nil
	case l == DolbyVision:
		return NoTone, ErrDolbyVision
	case a.Zscale && a.Tonemap:
		return ToneZscale, nil
	}
	return NoTone, ErrHDR
}

// colourFits says what is wrong with how the film's colours are to be made
// normal, or nil.
func (c *Convert) colourFits() error {
	k := c.Colour
	if k.Light < NormalLight || k.Light > DolbyVision || c.Tone < NoTone || c.Tone > ToneZscale {
		return fmt.Errorf("the film's brightness is given as kind %d, to be made normal in way %d", k.Light, c.Tone)
	}
	if k.Matrix != "" && matrices[k.Matrix] != k.Matrix || k.Primaries != "" && primaries[k.Primaries] == "" {
		return fmt.Errorf("the film's colours are given as %q and %q", k.Matrix, k.Primaries)
	}
	switch {
	case k.Light == NormalLight && c.Tone != NoTone:
		return errors.New("the film is in normal colour, and is to be treated as HDR")
	case k.Light == DolbyVision && c.Tone != ToneTonemapx:
		return ErrDolbyVision
	case k.Light != NormalLight && c.Tone == NoTone:
		return ErrHDR
	}
	return nil
}

// How HDR is brought down to what an ordinary screen shows.
//
// The dark and middle tones are kept as they were graded; what is brighter is
// pressed together more and more, up to the brightest the format can hold. So
// nothing is cut off, and what is brighter in the film is never darker on the
// screen. White paper, 203 nits in films graded to the rules, comes out as 213
// of 255, 1,000 nits as 246 and 4,000 as 254. (A curve often used for this,
// bt2390 with 1,000 nits for the brightest there can be, turns back down for
// films that go further: a lamp of 4,000 nits comes out as 224, darker than
// the wall it lights.)
//
// The brightest the film may hold is always given as the most there can be,
// and never left to be read from the notes in the film: these may change
// from one scene to the next, or be missing from the frames a run begins
// with, and the picture would depend on where the run began.
//
// Both ways give the same picture of a PQ film, to within two steps of 255.
// They write the limits in units of their own: tonemapx in tens of nits, and
// tonemap in units of the 203 nits that zscale was told to call 1.
//
// For HLG, tonemapx leaves out a part of the format's own curve and shows
// everything a good deal too dark. A curve of another shape makes up for it:
// it comes within 13 steps of what the other way gives, from black to white.
const (
	pqTonemapx  = "tonemap=mobius:desat=0:peak=1000"
	hlgTonemapx = "tonemap=reinhard:param=0.7:desat=0:peak=40"
	toneZscale  = "zscale=t=linear:npl=203,format=gbrpf32le,tonemap=tonemap=mobius:desat=0:peak=49.26,zscale=p=bt709:t=bt709:m=bt709:r=tv"
)

// The notes that come with the frames of an HDR film, about the screen it was
// graded on, how bright it gets and the room it was filmed in, are taken off
// again. They would be written into the converted picture's header, where
// they are no longer true. An ordinary film may have been left with the first
// two; it keeps whatever else comes with its frames, such as the captions of
// American television.
const (
	noNotes    = "sidedata=mode=delete"
	noHDRNotes = "sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL"
)

// inBT709 states what the picture is by now. The encoder writes it into the
// header, and players go by it.
const inBT709 = "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"

// says returns the step that makes each frame say what the film's colours
// are.
func (k Colour) says() string {
	matrix, prims := k.names()
	transfer, full := "bt709", "tv"
	switch {
	case k.Light == HLG:
		transfer = "arib-std-b67"
	case k.Light != NormalLight:
		transfer = "smpte2084"
	case !k.usual():
		// The curve matters only where the primaries are changed, and for
		// that browsers reckon with sRGB's.
		transfer = "iec61966-2-1"
	}
	if k.Full || k.Grey {
		full = "pc" // for a picture in grey, see sizeAndColour
	}
	return "setparams=color_primaries=" + prims + ":color_trc=" + transfer + ":colorspace=" + matrix + ":range=" + full
}

// saysLater reports whether the frames can be made to say so only after they
// have been through the scaler. A picture stored as RGB has no matrix before
// that. And there is one matrix that the scaler of newer versions of ffmpeg
// refuses to take in, although it is not to do anything about it.
func (k Colour) saysLater() bool {
	return k.RGB || k.Matrix == "ycgco"
}

// asTheFilmIs returns the steps that come before all others. They make every
// frame one of the kind that the film is taken for.
//
// What a frame says about its colours is replaced by what the film is, since
// the steps that change colours go by what the frames say. (The frames of
// Dolby Vision 5 say that their range is full. Whether it is squeezed already
// is for the notes to say, which are followed further on: here nothing is to
// be done about it.)
//
// And a frame of another size is made as large as the others. A film has none,
// but a recording can: where one programme ends and the next begins, the
// frames may change their size, and what they say about their colours. By
// itself ffmpeg then takes all the steps down and puts them up anew, and the
// one that puts frames on their ticks begins again at the start of the film:
// an hour in, it makes up an hour of frames, which are thrown away after all
// the work has been done on them, and it comes out of it one frame late. So
// ffmpeg is told to leave the steps as they are (see convertArgs), and what is
// different is made alike here. Frames that are as they should be pass
// untouched, to the last bit.
func (c *Convert) asTheFilmIs() []string {
	k := c.Colour
	if k.RGB {
		return nil
	}
	if k.saysLater() {
		k.Matrix = ""
	}
	steps := []string{k.says()}
	if c.FrameW > 0 {
		// (Half-pictures are each made larger or smaller by themselves.)
		steps = append(steps, fmt.Sprintf("scale=%d:%d:flags=bicubic:interl=-1", c.FrameW, c.FrameH))
	}
	return steps
}

// sizeAndColour returns the steps that bring the film's frames to the size
// they are converted at, with square pixels, and their colours to BT.709 in
// limited range, stored in the one way every device plays.
//
// The size comes first: a 4K picture made into a 1080p one has a quarter of
// the pixels left to work out the colours of.
func (c *Convert) sizeAndColour() []string {
	k := c.Colour
	// The scaler also squeezes the full range into the limited one, and works
	// out brightness and colour differences for a picture stored as RGB.
	//
	// A picture of nothing but brightness is a case of its own. The scaler of
	// newer versions of ffmpeg takes every such picture for full range,
	// whatever it is told, and squeezes one that is in limited range already a
	// second time: black comes out dark grey and white light grey. So it is
	// told that the picture is in full range and is to stay so, which leaves
	// the numbers as they are, and afterwards they are called what they are.
	scale := fmt.Sprintf("scale=%d:%d:flags=bicubic", c.W, c.H)
	switch {
	case k.RGB && k.Matrix == "bt2020nc":
		scale += ":out_color_matrix=bt2020:out_range=tv"
	case k.RGB:
		scale += ":out_color_matrix=bt709:out_range=tv"
	case k.Full:
		scale += ":in_range=pc:out_range=tv"
	case k.Grey:
		scale += ":in_range=pc:out_range=pc"
	}
	steps := []string{scale}
	if k.Palette {
		// Older scalers work out the wrong colours from a palette. Without
		// one, each pixel has its own red, green and blue.
		steps = []string{"format=bgr0", scale}
	}
	if k.Grey {
		// From here on it is a film like any other, whose colours are all
		// grey. They are put in one for each pixel, and thinned out after
		// that: told to put in fewer straight away, or in 10 bits, the same
		// scalers miss grey by one step, towards green.
		pixels := "yuv444p"
		if k.Light != NormalLight {
			pixels = "yuv444p12le"
		}
		k.Grey, k.Full = false, false
		steps = append(steps, "format="+pixels, k.says())
	}
	// Before its colours are changed, a picture that could not be told so at
	// the start is told what they are.
	to := func(pixels string) {
		if steps = append(steps, "format="+pixels); k.saysLater() {
			steps = append(steps, k.says())
		}
	}
	if k.Light == NormalLight {
		if !k.usual() {
			// Ordinary video with another matrix or other primaries: European
			// and American television, wide-colour films that are not HDR.
			// (The step could be told what the film is by itself. But where
			// the frames say otherwise, or nothing, it then works its tables
			// out anew for every one of them, which for a small picture is
			// most of the work.)
			to("yuv420p")
			steps = append(steps, "colorspace=primaries=bt709:trc=srgb:space=bt709:range=tv:format=yuv420p")
		}
		return append(steps, noHDRNotes, "setsar=1", "format=yuv420p", inBT709)
	}
	to("yuv420p10le")
	tone := toneZscale
	if c.Tone == ToneTonemapx {
		// Dolby Vision's notes are followed only where the picture is nothing
		// without them. They could improve on HDR10 a little as well, but not
		// every frame of such a film has them, and not every device.
		curve, notes := pqTonemapx, "0"
		switch k.Light {
		case HLG:
			curve = hlgTonemapx
		case DolbyVision:
			notes = "1"
		}
		tone = "tonemapx=" + curve + ":t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=" + notes + ":format=yuv420p"
	}
	return append(steps, tone, noNotes, "setsar=1", "format=yuv420p", inBT709)
}
