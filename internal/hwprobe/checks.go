package hwprobe

import (
	"cmp"
	"math"
)

// What a converted film has to be like, and what the numbers in a report mean.
// All of these limits are a start: the first report from a real card will say
// more about them than anybody here can (docs/design/M4-hardware.md, 3.7 and 7).
const (
	// keySlackMs is how far a key frame may lie from its cut. The program itself
	// allows as much.
	keySlackMs = 2
	// leadMostMs is how early the first frame of a jump may come.
	leadMostMs = 1000

	// Two pictures are the same when they are this close on average and in the
	// worst frame, and certainly different below the second pair. (In decibels.)
	// Between the two a person has to look. The average is that of the part of the
	// picture that is furthest off (see worstPlane), the worst frame that of the
	// whole picture.
	//
	// What these films came to at full size: a fair second encode with little more
	// than half the bits 41, 39 and 38 in the three parts; colours that are a fifth
	// too weak 46, 27 and 26. A picture that is one frame late comes to 26 to 30 on
	// average, but to under 10 in its worst frame. Not found this way are colours
	// that are off by very little: a cast of 4 in 255, or 2 % more brightness.
	sameAverage, sameLowest   = 33, 25
	wrongAverage, wrongLowest = 20, 15
	// joinLowest is the least for any frame of the two seconds around a cut
	// where one run takes over from another.
	joinLowest = 25

	// A card decodes a format when so many of a sample's 48 frames came out, and
	// so close on average to what the processor makes of it.
	decodedFrames, decodedAverage = 40, 25

	// rateOver is how far the average may be above the ceiling the encoder was
	// given. The processor's own comes to 1.08 over a whole film. A jump is short,
	// and an encoder may begin with a full buffer: there it comes to 1.19.
	rateOver, rateOverJump = 1.25, 1.4

	// A viewer who starts a film or jumps in it should not have to wait for the
	// first piece much longer than the processor alone takes: not longer than so
	// many milliseconds, unless the processor needs about as long.
	promptMs, promptTimes = 5000, 3
)

// fastEnough is how many times playing speed a path has to reach with a film:
// twice what a play needs, which is 1.5 for an ordinary film and 1.2 for HDR,
// because the PC does other things as well.
func fastEnough(film string) float64 {
	if film == "hdr" {
		return 2 * 1.2
	}
	return 2 * 1.5
}

// keyFrameCheck holds a converted film's key frames to the cuts. There has to be
// one at every cut and none anywhere else: the program cuts at every key frame,
// so one too many makes a chunk nobody has listed. lead is nil for a whole film.
// For a jump it says whether the run began as it should, with a key frame a
// little before the chunk it was made for.
func keyFrameCheck(f *film, jump bool, all []packet) (keys, missing, extra []int64, lead *bool) {
	want := f.cuts
	for _, p := range all {
		if p.key {
			keys = append(keys, p.ms)
		}
	}
	rest := keys
	if jump {
		cut := f.cuts[f.jump]
		want = f.cuts[f.jump:]
		right := len(all) > 0 && all[0].key && all[0].ms >= cut-leadMostMs && all[0].ms < cut-keySlackMs
		lead = &right
		if right {
			rest = keys[1:]
		}
	}
	near := func(ms int64, list []int64) bool {
		for _, x := range list {
			if ms-x <= keySlackMs && x-ms <= keySlackMs {
				return true
			}
		}
		return false
	}
	for _, cut := range want {
		if !near(cut, rest) {
			missing = append(missing, cut)
		}
	}
	for _, k := range rest {
		if !near(k, want) {
			extra = append(extra, k)
		}
	}
	return keys, missing, extra, lead
}

// prompt says whether the first piece of a run a viewer could be sent came soon
// enough, held against the processor's.
func prompt(e, with *Entry) bool {
	if e.FirstChunkMs == nil || with.FirstChunkMs == nil {
		return true // the other checks see that a run made no pieces
	}
	processor := *with.FirstChunkMs
	return *e.FirstChunkMs <= max(promptMs, promptTimes*processor)
}

// sameAs holds what a converted film says of itself to what the processor's says.
// A device goes by it: it may refuse a film that calls itself something it does
// not know, or show the right picture in the wrong colours or the wrong shape.
// silent means that something is not said, in one of the two places, that the
// processor's film says there, or that nobody could read any of it. That is not
// wrong, and yet players differ in what they make of it.
//
// The level is judged by itself, and that there are frames out of order is seen in
// the frames.
func (m *Marks) sameAs(with *Marks) (same, silent bool) {
	if m == nil || with == nil {
		return true, true
	}
	same = m.Profile == with.Profile
	for _, l := range [][2]Look{{m.File, with.File}, {m.Frame, with.Frame}} {
		a, b := l[0], l[1]
		// Dots that nothing is said about are square.
		a.Shape, b.Shape = cmp.Or(a.Shape, "1:1"), cmp.Or(b.Shape, "1:1")
		for _, said := range [][2]*string{{&a.Range, &b.Range}, {&a.Space, &b.Space}, {&a.Transfer, &b.Transfer}, {&a.Primaries, &b.Primaries}} {
			if *said[0] == "" && *said[1] != "" {
				silent, *said[0] = true, *said[1]
			}
		}
		same = same && a == b
	}
	return same, silent
}

// inOrder reports whether every frame is decoded at the moment it is shown. If
// not, frames are stored out of order, and then the header depends on where a
// run began.
func inOrder(all []packet) bool {
	for _, p := range all {
		if p.pts != p.dts {
			return false
		}
	}
	return true
}

// sameTimes holds the times of the frames to those of the processor's run,
// letter for letter. When they differ it also says where they first do.
func sameTimes(all, with []packet) (same bool, firstMs int64) {
	for i := range max(len(all), len(with)) {
		switch {
		case i >= len(all):
			return false, with[i].ms
		case i >= len(with), all[i].pts != with[i].pts:
			return false, all[i].ms
		}
	}
	return true, 0
}

// leadFrames is how many frames a jump has in front of its first chunk.
func leadFrames(f *film, all []packet) (n int) {
	for _, p := range all {
		if p.ms < f.cuts[f.jump]-keySlackMs {
			n++
		}
	}
	return n
}

// between counts the frames shown from one moment up to another, on the clock
// of the converted film.
func between(all []packet, from, to int64) (n int) {
	for _, p := range all {
		if at := p.ms + outputOffsetMs; at >= from && at < to {
			n++
		}
	}
	return n
}

// bitRates is how much the picture takes, in thousands of bits a second: over
// the whole of it, and in its fullest second.
func bitRates(all []packet) (average, highest int) {
	var sum int64
	for i, p := range all {
		sum += p.size
		var second int64
		for _, q := range all[i:] {
			if q.ms-p.ms >= 1000 {
				break
			}
			second += q.size
		}
		highest = max(highest, int(second*8/1000))
	}
	if ms := filmMs(int64(len(all))); ms > 0 {
		average = int(math.Round(float64(sum*8) / float64(ms)))
	}
	return average, highest
}

// speedOver is how fast frames came in between two moments, in times playing
// speed: the film time between the first and the last frame that arrived then,
// divided by the time that passed between their arrivals. It is nil when too few
// came to say.
func speedOver(arrived []arrival, from, to int64) *float64 {
	var first, last *arrival
	for i := range arrived {
		if a := &arrived[i]; a.atMs >= float64(from) && a.atMs <= float64(to) {
			// Lines that come in together were made before that moment, so the
			// last of them is where the counting starts.
			if first == nil || a.atMs == first.atMs {
				first = a
			}
			last = a
		}
	}
	if first == nil || last.atMs <= first.atMs {
		return nil
	}
	return round2(float64(last.frame-first.frame) * 1000 * rateDen / rateNum / (last.atMs - first.atMs))
}

// speedIn is the speed of a run between two moments of it. When the run stood
// still just then, because something else had the card or the PC to itself, it is
// slow, and not unmeasured: then all that came of it counts.
func speedIn(arrived []arrival, from, to int64) *float64 {
	v := speedOver(arrived, from, to)
	if v == nil && len(arrived) > 0 {
		v = speedOver(arrived, int64(arrived[0].atMs), int64(math.Ceil(arrived[len(arrived)-1].atMs)))
	}
	return v
}

// arrival is one frame of a speed run: which one, when its line came in, and
// whether it is a key frame.
type arrival struct {
	frame int64
	atMs  float64
	key   bool
}

// mostKeys is how many misplaced key frames of a speed run are listed.
const mostKeys = 20

// speedKeys holds the key frames of a speed run to where they were asked for: at
// the first frame of every third second and nowhere else. The films the other
// runs convert are short. Only here would it be seen that a card adds a key frame
// of its own after a while.
func speedKeys(all []arrival) (missing, extra []int64) {
	asked := func(k int64) int64 { return (k*keyEvery*rateNum + rateDen - 1) / rateDen }
	k := int64(0)
	for _, a := range all {
		for ; asked(k) < a.frame; k++ {
			missing = append(missing, filmMs(asked(k)))
		}
		switch {
		case asked(k) == a.frame:
			if k++; !a.key {
				missing = append(missing, filmMs(a.frame))
			}
		case a.key:
			extra = append(extra, filmMs(a.frame))
		}
	}
	return missing[:min(len(missing), mostKeys)], extra[:min(len(extra), mostKeys)]
}

func round2(v float64) *float64 {
	v = math.Round(v*100) / 100
	return &v
}
