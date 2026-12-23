package hwprobe

import "math"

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
	// worst frame, and certainly different below the second pair. (In decibels.
	// Two encodes of one film come to 40 and more. A picture that is one frame
	// late comes to 26 to 30 on average, but to under 10 in its worst frame.)
	// Between the two a person has to look.
	sameAverage, sameLowest   = 30, 25
	wrongAverage, wrongLowest = 20, 15
	// joinLowest is the least for any frame of the two seconds around a cut
	// where one run takes over from another.
	joinLowest = 25

	// A card decodes a format when so many of a sample's 48 frames came out, and
	// so close on average to what the processor makes of it.
	decodedFrames, decodedAverage = 40, 25

	// rateOver is how far the average may be above the ceiling the encoder was
	// given. The processor's own comes to 1.08.
	rateOver = 1.25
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

// arrival is one frame of a speed run: which one, and when its line came in.
type arrival struct {
	frame int64
	atMs  float64
}

func round2(v float64) *float64 {
	v = math.Round(v*100) / 100
	return &v
}
