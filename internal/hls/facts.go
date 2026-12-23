package hls

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
)

// FactsVersion is the number of the way PictureFacts are found. Facts that
// are kept are to be kept together with this number, and looked up again if
// it is another one by now: it goes up whenever a look at a film finds more
// than it used to, or finds something differently.
const FactsVersion = 2

// PictureFacts is what has to be known about a film before its picture can
// be converted: where its clock stands, how fast its frames come, what
// shape and what colours they have, and which of its sound tracks last as
// long as the picture. ffprobe finds it with three short looks at the file
// (see ProbePicture). It does not change while the file does not, so it is
// worth keeping (see FactsVersion).
type PictureFacts struct {
	// StartMs is when the first frame is shown and LastMs when the last one
	// is, on the file's own clock, in milliseconds. LastMs is 0 if the last
	// frame could not be found.
	StartMs int64 `json:"start"`
	LastMs  int64 `json:"last,omitempty"`
	// ContainerStartMs is where the file's clock starts, which is the start
	// of whichever of its tracks starts first: ffmpeg counts from there when
	// it is told where to jump to, and from zero, as here, when the file does
	// not say. EndMs is where the file ends, going by the length it states,
	// or 0 if it states none.
	ContainerStartMs int64 `json:"containerStart"`
	EndMs            int64 `json:"end,omitempty"`
	// Codec is how the picture is stored ("h264", "mpeg2video", ...), and
	// Pixels what its frames are once decoded ("yuv420p", "yuv420p10le",
	// "gbrp", ...), both as ffprobe names them.
	Codec  string `json:"codec,omitempty"`
	Pixels string `json:"pixels,omitempty"`
	// RateNum/RateDen is the frame rate, as one of the usual rates: the one
	// the film has, or the nearest to it.
	RateNum int64 `json:"rateNum"`
	RateDen int64 `json:"rateDen"`
	// HalfTicks says that some frames of the film are shown half-way between
	// two ticks of that rate (see dvdPace).
	HalfTicks bool `json:"halfTicks,omitempty"`
	// Width and Height are the frame as stored, in pixels, less the edges
	// that the file says are not to be seen, where ffmpeg goes by that.
	// SarNum:SarDen is the shape of one pixel (1:1 is square; DVDs and some
	// broadcasts have pixels that are wider or narrower). Rotation is how far
	// the picture is to be turned to stand upright, as phones record it: 0,
	// 90, 180 or 270. CutLines is how many lines Height lacks for those
	// edges: there is one thing that goes by all of them (see Colour).
	Width    int `json:"width"`
	Height   int `json:"height"`
	SarNum   int `json:"sarNum"`
	SarDen   int `json:"sarDen"`
	Rotation int `json:"rotation,omitempty"`
	CutLines int `json:"cutLines,omitempty"`
	// FieldOrder says whether each frame is one picture ("progressive") or
	// two half-pictures taken at different moments, as on TV ("tt", "bb",
	// "tb", "bt"), going by the start of the film. It is what the file says,
	// or what is marked on the first frame where the file says nothing or
	// something else. Empty when neither says (see mayInterlace).
	FieldOrder string `json:"fieldOrder,omitempty"`
	// Range, Matrix, Primaries and Transfer are what the film says about its
	// colours, as ffprobe names them ("tv", "bt2020nc", "bt2020",
	// "smpte2084", ...). A film may say it on its frames, in the file around
	// them, on both or on neither: what the first frame says counts, and
	// what the file says fills the gaps. Empty where neither says, except
	// that a film with HDR10's notes and no word on its transfer is given
	// HDR10's (see notesSay). What is made of it all is worked out by Colour.
	Range     string `json:"range,omitempty"`
	Matrix    string `json:"matrix,omitempty"`
	Primaries string `json:"primaries,omitempty"`
	Transfer  string `json:"transfer,omitempty"`
	// DoVi is the profile of a film in Dolby Vision (5, 7, 8, ...), and 0 for
	// any other. DoViBase says what its picture is to a player that knows
	// nothing of Dolby Vision, by the number the file gives for it: 1 or 6 is
	// HDR10, 2 ordinary video and 4 HLG; 0 is nothing that can be shown.
	DoVi     int `json:"dovi,omitempty"`
	DoViBase int `json:"doviBase,omitempty"`
	// Format is the kind of file, as ffprobe names it.
	Format string `json:"format"`
	// KeyGapMs is the longest time between two key frames in the first
	// minute of the picture. It is only looked for in files where a jump
	// does not land on a key frame (see Indexed), and is 0 otherwise.
	KeyGapMs int64 `json:"keyGap,omitempty"`
	// SoundLasts says which of the film's sound tracks go on to the
	// picture's last frame, or to within a few seconds of it (soundLastsMs):
	// one bit for each track, the lowest for the first, counted as ffmpeg
	// counts them. A track whose bit is not set stops earlier, or it could
	// not be found out. The converter is told to wait for the picture
	// however long it takes only beside a sound track that lasts (see
	// convertArgs).
	SoundLasts uint64 `json:"soundLasts,omitempty"`
}

// soundLastsMs is how long before the picture's last frame a sound track may
// stop and still be said to last as long as the picture. Well under the ten
// seconds ffmpeg waits by itself for a track that has nothing.
const soundLastsMs = 5000

// lasts reads one track's bit out of PictureFacts.SoundLasts: whether sound
// track n, counted from 0, is known to go on to the picture's last frame or
// near enough. It is not for a track that is not there (-1 is "no sound").
func lasts(bits uint64, n int) bool {
	return n >= 0 && n < 64 && bits>>uint(n)&1 == 1
}

// Indexed reports whether the file is of a kind that lists its own key
// frames (Matroska and MP4), so that ffmpeg, told to start somewhere, starts
// at the key frame before it. In other kinds (MPEG-TS above all) it starts
// wherever the time falls and shows nothing until a key frame comes by.
func (f PictureFacts) Indexed() bool {
	return strings.Contains(f.Format, "matroska") || strings.Contains(f.Format, "mp4")
}

// matroska reports whether the file is of the kind that MKV and WebM are.
func (f PictureFacts) matroska() bool {
	return strings.Contains(f.Format, "matroska")
}

// Interlaced reports whether the film is known to store two half-pictures in
// each frame, taken at different moments, as television does. Shown as they
// are, moving things have edges like a comb.
func (f PictureFacts) Interlaced() bool {
	return f.FieldOrder != "" && f.FieldOrder != "progressive"
}

// mayInterlace reports whether the step that makes such frames whole belongs
// in this film's conversion. It does unless it cannot be needed: what a file
// says of itself describes its first frames, and a recording can begin with
// a film and go on with a football match. Frames that are whole already go
// through the step untouched, to the last bit, so putting it in where it
// turns out not to be needed costs nothing.
//
// It cannot be needed in formats whose frames ffmpeg never hands out woven
// together (HEVC, which stores half-pictures one by one, would be damaged by
// it), nor in a picture stored as RGB, or in nothing but grey: no television
// does that, and older versions of the step do not know every such kind. Nor
// in a picture of only a few lines or columns, which the step refuses. And it
// cannot help a picture that is to be turned: ffmpeg does that before any
// other step, and what were lines are then columns.
func (f PictureFacts) mayInterlace() bool {
	switch f.Codec {
	case "hevc", "vvc", "av1", "vp8", "vp9":
		return false
	}
	const few = 16
	if f.Width > 0 && f.Width < few || f.Height > 0 && f.Height < few {
		return false
	}
	return f.Rotation == 0 && !f.rgb() && !f.grey()
}

// The lead-in: how long before a chunk the converter is started, so that
// by the chunk's first frame it is decoding the film properly.
const (
	leadMs    = 2000  // where a jump lands on a key frame
	maxLeadMs = 15000 // however far apart the key frames are
)

// LeadMs is how long before a chunk the converter is to be started for
// this film. Two seconds do where a jump lands on a key frame. Elsewhere it
// must have passed a key frame by the time the chunk begins, or the chunk
// would begin with whatever picture came first after it: so there the
// lead-in is the longest wait for a key frame that was seen, and a little
// more. A film whose key frames are further apart than the most allowed
// here shows a late picture for a moment after a jump, at the right time.
func (f PictureFacts) LeadMs() int64 {
	if f.Indexed() {
		return leadMs
	}
	if f.KeyGapMs <= 0 {
		return maxLeadMs // not known: as careful as can be
	}
	return min(max(leadMs, f.KeyGapMs+500), maxLeadMs)
}

// Lattice works out where this film is cut when its picture is converted
// (see the function Lattice), and fills in everything the converter is told
// that follows from the film alone: its clock, its frames and its colours.
// How large and how good the picture is to be, and whatever depends on what
// this PC's ffmpeg can do, is added by Prepare, which is the function to call.
func (f PictureFacts) Lattice() (Grid, Convert) {
	g, c := Lattice(f.StartMs, f.LastMs, f.EndMs, f.RateNum, f.RateDen)
	c.ContainerStartMs, c.LeadMs, c.SoundLasts, c.Colour, c.HalfTicks = f.ContainerStartMs, f.LeadMs(), f.SoundLasts, f.Colour(), f.HalfTicks
	if f.Rotation == 0 && !f.rgb() {
		// Only a recording has frames of more than one size, and none is
		// stored like this. (A picture that is to be turned is turned before
		// the first step here could see to its size.)
		c.FrameW, c.FrameH = f.Width, f.Height
	}
	return g, c
}

// snapRate chooses the frame rate a picture is converted at from the two
// rates ffprobe gives for it: avg is the number of frames divided by the
// time they take, and base the rate the frames' times are counted in. It
// returns one of usualRates.
//
// A film with an even rate has the same value in both and is given exactly
// that. A film recorded unevenly (a phone that drops frames in poor light)
// averages below its real rate, so there the base rate is believed if it is
// a usual one. A rate that is neither is tried doubled, tripled and so on,
// and divided the same way, which keeps a 15 or 120 frames per second film
// evenly paced; failing all that it is the nearest usual rate.
func snapRate(avg, base float64) (num, den int64) {
	usual := func(v float64) (int64, int64, bool) {
		if !(v > 0) || math.IsInf(v, 0) {
			return 0, 0, false
		}
		best, off := usualRates[0], math.Inf(1)
		for _, r := range usualRates {
			if d := math.Abs(math.Log(v * float64(r[1]) / float64(r[0]))); d < off {
				best, off = r, d
			}
		}
		return best[0], best[1], off < 0.005
	}
	for _, v := range []float64{avg, base} {
		if n, d, ok := usual(v); ok {
			return n, d
		}
	}
	for _, v := range []float64{avg, base} {
		for _, k := range []float64{2, 3, 4, 0.5, 1.0 / 3, 0.25} {
			if n, d, ok := usual(v * k); ok {
				return n, d
			}
		}
	}
	for _, v := range []float64{avg, base} {
		if n, d, _ := usual(v); n > 0 {
			return n, d
		}
	}
	return 25, 1 // the file says nothing at all: any rate shows its frames
}

// How the pictures of an American DVD are read.
//
// Such a DVD shows 29.97 frames a second, each made of two half-pictures, and
// a cinema film has 23.976 pictures a second. Most DVDs of films store those
// pictures whole and have the player show every second one for three
// half-pictures instead of two: 50 ms, and then 33. What is said of the rate
// is still 29.97. Put on the ticks of that rate, every other picture falls
// half-way between two of them, and in a Matroska file, whose times are in
// whole milliseconds, it is rounded now this way and now that: about twice a
// second two pictures land on one tick, and one of them is lost.
//
// So such a file is looked at in a few places, and what is found there
// decides. Where every place has the pictures of a film, all in step, the film
// is converted at the rate it was filmed at: then each picture has a tick of
// its own and all stay equally long, as they do in the cinema. Many series are
// part film and part video, which does have 29.97 pictures a second. They keep
// that rate, and so do films that are not in step all through; their frames are
// put on their ticks in a way that loses none (see convertArgs).
const (
	dvdPlaces  = 8    // how many places are looked at, from the beginning to the end
	dvdPlaceMs = 6000 // and how much of the film at each
)

// dvdPace says how the pictures of a film stated to have 29.97 a second come,
// by when some of them are shown: any that stay for three half-pictures, and
// all as in a cinema film, wherever it was looked. The times are of several
// places in the film, in any order; start is when its first picture is shown.
//
// All as in a cinema film also means that at that film's rate, counted from
// the start, each picture gets a tick of its own. The turns of two and three
// can be broken, at a cut or where a chapter begins, and each break moves all
// that follows by a fifth of a tick. In one of the five ways in which the
// pictures can then lie on the ticks, every other one comes just before the
// middle between two of them and the next just after it: they share a tick,
// and half of all pictures would be lost up to the next break. So every place
// has to lie on the ticks in the same way: where they differ, there are such
// breaks, and what lies between the places is not known.
func dvdPace(times []int64, start int64) (some, all bool) {
	times = slices.Compact(slices.Sorted(slices.Values(times)))
	ticks := func(t int64) (nearest, off float64) {
		at := float64(t-start) * 24 / 1001
		nearest = math.Floor(at + 0.5)
		return nearest, at - nearest
	}
	places, films := 0, 0
	twos, threes := 0, 0 // how many pictures stay for two half-pictures here, and how many for three
	apart, off := 0, 0.0 // how many of them do not get the next tick, and how far off their ticks they are, added up
	lies := math.NaN()   // how far off they are on average, at the first place that is as in a film
	for i := 1; i <= len(times); i++ {
		if i < len(times) && times[i]-times[i-1] < 1000 {
			// (Any other distance is a hole: at the end of a place some of
			// the last pictures shown have not been read yet.)
			switch stays := times[i] - times[i-1]; {
			case stays >= 32 && stays <= 35:
				twos++
			case stays >= 49 && stays <= 51:
				threes++
			default:
				continue
			}
			before, _ := ticks(times[i-1])
			now, by := ticks(times[i])
			if off += by; now != before+1 {
				apart++
			}
			continue
		}
		// Here one place ends. In a film there are as many of one as of the
		// other, give or take one in forty: a fifth of a second of video
		// among six of film is more than that.
		if n := twos + threes; n >= 40 {
			if places++; max(twos-threes, threes-twos)*40 <= n && apart <= 1 {
				if off /= float64(n); math.IsNaN(lies) {
					lies = off
				}
				if math.Abs(off-lies) < 0.1 { // two ways to lie are a fifth of a tick apart, or more
					films++
				}
			}
		}
		some = some || threes > 0
		twos, threes, apart, off = 0, 0, 0, 0
	}
	return some, places > 0 && films == places
}

// readDVD looks at how the pictures come in a film that may be from an
// American DVD, as dvdPace has it. look asks ffprobe about the film's picture.
func (f *PictureFacts) readDVD(look func(...string) ([]byte, error)) {
	if f.Codec != "mpeg2video" || !f.matroska() || f.RateNum != 30000 || f.RateDen != 1001 {
		return
	}
	var places []string
	for n := range int64(dvdPlaces) {
		at := f.StartMs + n*max(0, max(f.LastMs, f.EndMs)-f.StartMs-dvdPlaceMs)/(dvdPlaces-1)
		places = append(places, clock(at)+"%+"+strconv.Itoa(dvdPlaceMs/1000))
	}
	out, err := look("-show_entries", "packet=pts_time", "-read_intervals", strings.Join(places, ","))
	if err != nil {
		return // it is then taken for what it says it is
	}
	times, _, err := parsePackets(out)
	if err != nil {
		return
	}
	some, all := dvdPace(times, f.StartMs)
	if all {
		f.RateNum, f.RateDen = 24000, 1001
	}
	f.HalfTicks = some && !all
}

// What ffprobe prints, as far as it is read here. Nearly every value is
// text. The few that are numbers are read whichever way they are written
// (see figure): one that a version writes otherwise must not make the whole
// answer unreadable.
type probedPicture struct {
	Packets []probedPacket `json:"packets"`
	// Asked for packets and frames together, ffprobe lists them in one row.
	Mixed   []probedPacket `json:"packets_and_frames"`
	Streams []struct {
		Index      int    `json:"index"`
		Codec      string `json:"codec_name"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		Sar        string `json:"sample_aspect_ratio"`
		FieldOrder string `json:"field_order"`
		probedColours
		BaseRate  string `json:"r_frame_rate"`
		AvgRate   string `json:"avg_frame_rate"`
		StartTime string `json:"start_time"`
		Duration  string `json:"duration"`
		Tags      struct {
			Duration string `json:"DURATION"`
		} `json:"tags"`
		SideData []struct {
			Rotation any `json:"rotation"`
			DoVi     any `json:"dv_profile"`
			DoViBase any `json:"dv_bl_signal_compatibility_id"`
			Left     any `json:"crop_left"`
			Right    any `json:"crop_right"`
			Top      any `json:"crop_top"`
			Bottom   any `json:"crop_bottom"`
		} `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		Name      string `json:"format_name"`
		StartTime string `json:"start_time"`
		Duration  string `json:"duration"`
	} `json:"format"`
}

// probedColours is said of the file's picture track and of each frame, in
// the same words.
type probedColours struct {
	Pixels    string `json:"pix_fmt"`
	Range     string `json:"color_range"`
	Matrix    string `json:"color_space"`
	Primaries string `json:"color_primaries"`
	Transfer  string `json:"color_transfer"`
}

// probedPacket is one entry of ffprobe's list: a packet, as a frame is
// stored, or a frame once it has been decoded, which has Type "frame".
type probedPacket struct {
	Type     string `json:"type"`
	Time     string `json:"pts_time"`
	Flags    string `json:"flags"`
	Stream   int    `json:"stream_index"`
	Duration string `json:"duration_time"`
	// Of a frame only.
	probedColours
	Interlaced any `json:"interlaced_frame"`
	TopFirst   any `json:"top_field_first"`
	SideData   []struct {
		Type string `json:"side_data_type"`
	} `json:"side_data_list"`
}

// less returns how much is left of a side of the picture when its two ends
// are cut off. A note that would leave nothing is no use to anybody.
func less(side int, ends ...any) int {
	rest := float64(side)
	for _, end := range ends {
		if n, ok := figure(end); ok && n > 0 {
			rest -= math.Floor(n)
		}
	}
	if rest < 1 {
		return side
	}
	return int(rest)
}

// figure reads a value that ffprobe writes as a number, or as text.
func figure(v any) (float64, bool) {
	n, ok := v.(float64)
	if text, isText := v.(string); isText {
		read, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		n, ok = read, err == nil
	}
	return n, ok && !math.IsNaN(n) && !math.IsInf(n, 0)
}

// said returns the first of these words that says something. ffprobe has
// words for what it has not been told.
func said(words ...string) string {
	for _, w := range words {
		switch w {
		case "", "unknown", "unspecified", "reserved", "N/A":
			continue
		}
		if len(w) < 32 {
			return w
		}
	}
	return ""
}

// millis reads a time in seconds, as ffprobe prints it, into milliseconds.
func millis(s string) (int64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.Abs(v) > 1e12 {
		return 0, false
	}
	return int64(math.Round(v * 1000)), true
}

// clockMillis reads a length written as hours:minutes:seconds, which is how
// a Matroska file notes the length of each of its tracks.
func clockMillis(s string) (int64, bool) {
	p := strings.Split(strings.TrimSpace(s), ":")
	if len(p) != 3 {
		return 0, false
	}
	h, err1 := strconv.ParseInt(p[0], 10, 64)
	m, err2 := strconv.ParseInt(p[1], 10, 64)
	sec, ok := millis(p[2])
	if err1 != nil || err2 != nil || !ok || h < 0 || h > 1e6 || m < 0 || m > 59 || sec < 0 {
		return 0, false
	}
	return (h*60+m)*60000 + sec, true
}

// ratio reads "a/b" or "a:b" as two numbers.
func ratio(s string) (a, b float64, ok bool) {
	x, y, found := strings.Cut(strings.TrimSpace(s), "/")
	if !found {
		x, y, found = strings.Cut(strings.TrimSpace(s), ":")
	}
	a, err1 := strconv.ParseFloat(x, 64)
	b, err2 := strconv.ParseFloat(y, 64)
	return a, b, found && err1 == nil && err2 == nil
}

// rate reads a frame rate as ffprobe prints it ("24000/1001"); 0 if it
// says none ("0/0").
func rate(s string) float64 {
	if a, b, ok := ratio(s); ok && a > 0 && b > 0 {
		return a / b
	}
	return 0
}

// parsePicture reads ffprobe's first answer about a file: everything but
// the last frame and the key frames. pictureEnd is where the picture track
// itself says it ends, or 0 if it does not say: a hint for where to look
// for the last frame.
func parsePicture(out []byte) (f PictureFacts, pictureEnd int64, err error) {
	var p probedPicture
	if err := json.Unmarshal(out, &p); err != nil {
		return f, 0, fmt.Errorf("ffprobe's answer could not be read: %w", err)
	}
	if len(p.Streams) == 0 {
		return f, 0, errors.New("the file has no picture")
	}
	s := p.Streams[0]
	if s.Width <= 0 || s.Height <= 0 || s.Width > 1<<15 || s.Height > 1<<15 {
		return f, 0, fmt.Errorf("the picture's size is given as %d by %d", s.Width, s.Height)
	}
	// The first packet, and the frame that was decoded from it. There is no
	// frame when the film begins in the middle of things, or when none was
	// asked for (see ProbePicture).
	var packet, frame probedPacket
	for _, k := range append(p.Mixed, p.Packets...) {
		if k.Type == "frame" && frame.Type == "" {
			frame = k
		} else if k.Type != "frame" && packet.Time == "" {
			packet = k
		}
	}
	f.Width, f.Height, f.SarNum, f.SarDen, f.Format = s.Width, s.Height, 1, 1, p.Format.Name
	f.Codec, f.Pixels = said(s.Codec), said(frame.Pixels, s.Pixels)
	if a, b, ok := ratio(s.Sar); ok && a >= 1 && b >= 1 && a/b < 100 && b/a < 100 && a < 1<<20 && b < 1<<20 {
		f.SarNum, f.SarDen = int(a), int(b)
	}
	switch s.FieldOrder {
	case "progressive", "tt", "bb", "tb", "bt":
		f.FieldOrder = s.FieldOrder
	}
	if woven, _ := figure(frame.Interlaced); woven == 1 && !f.Interlaced() {
		// AVI files never say it of the whole film, and digital camcorders'
		// tapes, which are kept in them, are nothing else.
		f.FieldOrder = "bb"
		if top, _ := figure(frame.TopFirst); top == 1 {
			f.FieldOrder = "tt"
		}
	}
	f.Matrix, f.Primaries, f.Transfer = said(frame.Matrix, s.Matrix), said(frame.Primaries, s.Primaries), said(frame.Transfer, s.Transfer)
	if s.Transfer == "arib-std-b67" && strings.HasPrefix(f.Transfer, "bt2020-") {
		// European television says of its HDR that it is wide colour without
		// HDR, for the sake of older sets, and beside it, in a note, what it
		// really is. Where a recording begins in the middle of things, an
		// older ffprobe has not come by the note yet when it shows the first
		// frame, but has when it speaks of the whole.
		f.Transfer = s.Transfer
	}
	switch r := said(frame.Range, s.Range); r {
	case "tv", "pc":
		f.Range = r
	}
	for _, d := range s.SideData {
		if turn, ok := figure(d.Rotation); ok && math.Abs(turn) <= 360 {
			// ffprobe gives the turn as anything from -180 to 180.
			f.Rotation = ((int(math.Round(turn/90))*90)%360 + 360) % 360
		}
		if profile, ok := figure(d.DoVi); ok && profile >= 1 && profile < 100 {
			base, _ := figure(d.DoViBase)
			f.DoVi, f.DoViBase = int(profile), max(0, min(int(base), 15))
		}
		// Some do away with black bars by a note in the file that they are
		// not to be seen. An ffmpeg whose ffprobe reports the note has cut
		// them off before the first step here gets to see a frame, and an
		// older one knows nothing about it.
		f.Width, f.Height = less(f.Width, d.Left, d.Right), less(f.Height, d.Top, d.Bottom)
		f.CutLines = s.Height - f.Height
	}
	if f.DoVi == 0 && said(frame.Transfer) == "" && f.Range == "pc" {
		// Dolby Vision has its profile written on the file. Where that was
		// lost, as when a film was taken out of one file and put into
		// another by an older program, the notes on the frames give it away.
		// Profile 5 is the one whose frames say nothing else about their
		// colours.
		for _, d := range frame.SideData {
			if strings.HasPrefix(d.Type, "Dolby Vision") {
				f.DoVi = 5
			}
		}
	}
	f.RateNum, f.RateDen = snapRate(rate(s.AvgRate), rate(s.BaseRate))

	// The picture's start: as the file states it, or failing that the first
	// frame stored in it.
	start, ok := millis(s.StartTime)
	if !ok {
		start, ok = millis(packet.Time)
	}
	if !ok {
		return f, 0, errors.New("the file does not say when its picture starts")
	}
	f.StartMs = start
	// The start of the file's own clock is left at zero when ffprobe cannot
	// tell it. ffmpeg cannot either, then, and takes the place it is told to
	// jump to for a time on that clock, as it stands.
	f.ContainerStartMs, _ = millis(p.Format.StartTime)
	if d, ok := millis(p.Format.Duration); ok && d > 0 {
		f.EndMs = f.ContainerStartMs + d
		if f.matroska() && d > start {
			// What ffmpeg writes into a Matroska file for its length is where
			// it ends, counted from zero. That is the length as well when the
			// clock starts at zero, and hours more when it does not. (Other
			// programs do write the length: see ProbePicture.)
			f.EndMs = min(f.EndMs, d)
		}
		if f.EndMs <= start {
			f.EndMs = start + d
		}
	}
	if d, ok := millis(s.Duration); ok && d > 0 {
		pictureEnd = start + d
	} else if d, ok := clockMillis(s.Tags.Duration); ok && d > 0 {
		pictureEnd = d // counted from zero on the file's clock, not from the picture's start
	}
	return f, pictureEnd, nil
}

// fileSays reads what a file says about its picture's colours, and fills
// with it what the picture itself does not say.
func (f *PictureFacts) fileSays(out []byte) {
	var p probedPicture
	if json.Unmarshal(out, &p) != nil || len(p.Streams) == 0 {
		return
	}
	s := p.Streams[0]
	f.Matrix, f.Primaries, f.Transfer = said(f.Matrix, s.Matrix), said(f.Primaries, s.Primaries), said(f.Transfer, s.Transfer)
	if f.Range == "" && (s.Range == "tv" || s.Range == "pc") {
		f.Range = s.Range
	}
}

// notesSay is for a film that says nowhere how it stores brightness. If its
// first frame comes with the notes that belong to HDR10 (what screen it was
// graded on, how bright it gets) it is taken for that: shown as ordinary
// video it would be grey. A film with 8 bits to a colour is not, since HDR
// needs more: there the notes are left over from the film it was made from.
func (f *PictureFacts) notesSay(out []byte) {
	if f.Transfer != "" || f.DoVi > 0 || !strings.HasSuffix(f.Pixels, "10le") && !strings.HasSuffix(f.Pixels, "12le") {
		return
	}
	var p probedPicture
	if json.Unmarshal(out, &p) != nil {
		return
	}
	for _, k := range p.Mixed {
		if k.Type != "frame" {
			continue
		}
		for _, d := range k.SideData {
			if d.Type == "Mastering display metadata" || d.Type == "Content light level metadata" || strings.HasPrefix(d.Type, "HDR Dynamic Metadata SMPTE2094") {
				f.Transfer = "smpte2084"
			}
		}
		return
	}
}

// parsePackets reads ffprobe's list of the picture's packets: when each is
// shown, in milliseconds, and whether it is a key frame.
func parsePackets(out []byte) (times []int64, keys []bool, err error) {
	var p probedPicture
	if err := json.Unmarshal(out, &p); err != nil {
		return nil, nil, fmt.Errorf("ffprobe's answer could not be read: %w", err)
	}
	for _, k := range p.Packets {
		if t, ok := millis(k.Time); ok {
			times, keys = append(times, t), append(keys, strings.HasPrefix(k.Flags, "K"))
		}
	}
	return times, keys, nil
}

// parseSound reads ffprobe's list of the sound tracks and of their packets
// near the end of the film, and returns which tracks last (see
// PictureFacts.SoundLasts): those with sound that ends at or after untilMs.
func parseSound(out []byte, untilMs int64) (uint64, error) {
	var p probedPicture
	if err := json.Unmarshal(out, &p); err != nil {
		return 0, fmt.Errorf("ffprobe's answer could not be read: %w", err)
	}
	// ffprobe numbers the tracks through the whole file; ffmpeg is told
	// which sound track by its place among the sound tracks.
	place := map[int]int{}
	for n, s := range p.Streams {
		place[s.Index] = n
	}
	var bits uint64
	for _, k := range p.Packets {
		n, ok := place[k.Stream]
		at, timed := millis(k.Time)
		if !ok || !timed || n >= 64 {
			continue
		}
		if d, ok := millis(k.Duration); ok && d > 0 {
			at += d
		}
		if at >= untilMs {
			bits |= 1 << uint(n)
		}
	}
	return bits, nil
}

// keyGapWindowMs is how much of the start of a film is looked at for how
// far apart its key frames are.
const keyGapWindowMs = 60000

// keyGap returns the longest time between two key frames among the packets
// of the first minute after startMs, counting the wait for the first one
// and the time after the last one for which no key frame was seen.
func keyGap(startMs int64, times []int64, keys []bool) int64 {
	var gap int64
	prev, end := startMs, startMs
	for i, t := range times {
		if t < startMs || t > startMs+keyGapWindowMs {
			continue
		}
		end = max(end, t)
		if keys[i] && t > prev {
			gap, prev = max(gap, t-prev), t
		}
	}
	return max(gap, end-prev)
}

// tailMs is how much of the end of the picture is read to find its last
// frame. Frames are not stored in the order they are shown, so the last
// one stored is not always the last one shown; it is among the last few.
const tailMs = 8000

// ProbePicture asks ffprobe for the facts about a film's picture. It looks
// at the file three times: once for what the file says about itself, once
// at its last few seconds for the last frame (and, where it matters, at its
// first minute for how far apart the key frames are), and once more at
// those last seconds for which sound tracks are still going there. No look
// reads the film through, unless the film is a few seconds long or does not
// say how long it is. A film of which the first look finds nothing said
// about its colours is asked once more for that, which reads its first few
// lines and no more, and one that may be from an American DVD for how its
// pictures come, which reads a few seconds here and there (see readDVD).
func ProbePicture(ctx context.Context, ffprobe, path string) (PictureFacts, error) {
	if ffprobe == "" {
		return PictureFacts{}, errors.New("ffprobe is not available")
	}
	look := func(tracks string, a ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, ffprobe, slices.Concat([]string{"-v", "error", "-select_streams", tracks}, a, []string{"-of", "json"}, onefile.Film(path))...)
		hideWindow(cmd)
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("ffprobe could not read the file: %w", err)
		}
		return out, nil
	}
	run := func(a ...string) ([]byte, error) { return look("v:0", a...) }
	const (
		entries = "packet=pts_time:stream=codec_name,width,height,pix_fmt,sample_aspect_ratio,field_order,color_range,color_space,color_primaries,color_transfer" +
			",r_frame_rate,avg_frame_rate,start_time,duration:stream_tags=DURATION:format=format_name,start_time,duration"
		// The notes beside the picture (how it is turned, the kind of Dolby
		// Vision, and edges that are not to be seen), and what is marked on
		// the first frame itself, which is decoded for it.
		notes = ":stream_side_data=rotation,dv_profile,dv_bl_signal_compatibility_id,crop_left,crop_right,crop_top,crop_bottom" +
			":frame=interlaced_frame,top_field_first,pix_fmt,color_range,color_space,color_primaries,color_transfer:frame_side_data=side_data_type"
	)
	out, err := run("-read_intervals", "%+#1", "-show_entries", entries+notes)
	if err != nil && ctx.Err() == nil {
		// ffprobe stops when asked for something it has no name for. Should a
		// version call one of the notes something else, every film must not
		// fail for it: ask again without. (A file that cannot be read fails
		// again, the same way.)
		out, err = run("-read_intervals", "%+#1", "-show_entries", entries)
	}
	if err != nil {
		return PictureFacts{}, err
	}
	f, pictureEnd, err := parsePicture(out)
	if err != nil {
		return f, err
	}
	if f.Transfer == "" && f.Indexed() {
		// Older versions of ffprobe report the colours that the picture
		// states, and if it states none, none, although they may be written on
		// the file: HDR would be taken for ordinary video. Told not to look at
		// the picture, they report what is written on the file.
		const own = "stream=color_range,color_space,color_primaries,color_transfer"
		if out, err := run("-nofind_stream_info", "-show_entries", own); err == nil {
			f.fileSays(out)
		} else if ctx.Err() != nil {
			return f, ctx.Err()
		}
	}
	f.notesSay(out)
	// Where the picture ends: where its own track says, if that is inside
	// the file, and otherwise where the file does.
	end := f.EndMs
	if pictureEnd > f.StartMs && (end == 0 || pictureEnd < end) {
		end = pictureEnd
	}
	// Look at the last few seconds before that, and on to the end of the
	// file in case the picture runs on. In a file that lists its key frames
	// that always finds the last frame: ffprobe starts at the last key frame
	// before the place it is sent to. In other files it starts at the place
	// itself, and finds nothing if the picture ended earlier (the track's
	// own account of its length was wrong, or it gave none and the sound
	// runs on after the picture). Then it is sent further back, twice at
	// most; each look reads more of the file, and is rarely needed.
	head := ""
	if !f.Indexed() {
		head = "%+" + strconv.Itoa(keyGapWindowMs/1000) + ","
	}
	to := int64(0) // where the look ends; 0 for the end of the file
	for _, back := range []int64{tailMs, 60000, 600000} {
		from := end - back
		// A short film, or one that does not say how long it is, is read
		// through.
		whole := end == 0 || from <= f.ContainerStartMs
		a := []string{"-show_entries", "packet=pts_time,flags"}
		if !whole {
			interval := head + clock(from)
			if to > 0 {
				interval += "%" + clock(to)
			}
			a = append(a, "-read_intervals", interval)
		}
		out, err := run(a...)
		if err != nil {
			// What the file says about itself is known; without its last
			// frame the picture is taken to run to the end of the file.
			return f, ctx.Err()
		}
		times, keys, err := parsePackets(out)
		if err != nil {
			return f, nil
		}
		if head != "" {
			f.KeyGapMs, head = keyGap(f.StartMs, times, keys), ""
		}
		for _, t := range times {
			// The first minute may be in the answer as well: its frames do
			// not say where the picture ends.
			if (whole || f.Indexed() || t >= from) && t > f.LastMs {
				f.LastMs = t
			}
		}
		if f.LastMs > 0 || whole {
			break
		}
		to = from
	}
	if f.matroska() && f.ContainerStartMs > 0 && f.EndMs > 0 && f.LastMs >= f.EndMs {
		// The picture goes on after what was taken for the end of the file,
		// counted from zero: whatever wrote this file did note its length.
		f.EndMs += f.ContainerStartMs
	}
	if f.readDVD(run); ctx.Err() != nil {
		return f, ctx.Err()
	}
	// Which sound tracks are still going when the picture ends: the ones
	// with sound in the last few seconds before its last frame, or after it.
	// Only those seconds are read. Where the picture's end is not known at
	// all (the file does not say how long it is, and its last frame was not
	// found), no track is said to last.
	last := f.LastMs
	if last <= 0 {
		last = f.EndMs // the last frame was not found: the picture is taken to run to the end
	}
	if last > 0 {
		interval := "%" + clock(last+1000)
		if from := last - soundLastsMs - 1000; from > f.ContainerStartMs {
			interval = clock(from) + interval
		}
		out, err := look("a", "-show_entries", "packet=stream_index,pts_time,duration_time:stream=index", "-read_intervals", interval)
		if err == nil {
			f.SoundLasts, _ = parseSound(out, last-soundLastsMs)
		} else if ctx.Err() != nil {
			return f, ctx.Err()
		}
	}
	return f, nil
}

// clock writes a time in milliseconds as seconds, the way ffmpeg and
// ffprobe read one.
func clock(ms int64) string {
	sign := ""
	if ms < 0 {
		sign, ms = "-", -ms
	}
	return fmt.Sprintf("%s%d.%03d", sign, ms/1000, ms%1000)
}
