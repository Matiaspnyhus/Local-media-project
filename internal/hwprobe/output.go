package hwprobe

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// This file reads what ffmpeg and ffprobe write: films in pieces, lists of
// frames, and comparisons.

// arriving is a converted film as it comes in. It is a row of boxes, each with
// its length and its name in front. Everything before the first box called
// "moof" is the header; every "moof" with the "mdat" after it is one fragment,
// which the program sends as one chunk.
type arriving struct {
	data   []byte
	pos    int // where the next box begins
	header int // how long the header is; -1 until it is whole
	open   int // where a fragment begins whose second box is not there yet; -1 for none
	broken bool
	parts  []fragment
}

type fragment struct {
	from, to int
	at       time.Duration // when it was whole
}

func newArriving() *arriving { return &arriving{header: -1, open: -1} }

// add takes the next piece.
func (a *arriving) add(at time.Duration, b []byte) {
	a.data = append(a.data, b...)
	for !a.broken && len(a.data)-a.pos >= 8 {
		size, name := int64(binary.BigEndian.Uint32(a.data[a.pos:])), string(a.data[a.pos+4:a.pos+8])
		switch {
		case size == 1: // too large for four bytes: eight more follow
			if len(a.data)-a.pos < 16 {
				return
			}
			size = int64(binary.BigEndian.Uint64(a.data[a.pos+8:]))
			if size < 16 {
				a.broken = true
				return
			}
		case size == 0: // it goes on to the end, which finish knows
			return
		case size < 8:
			a.broken = true
			return
		}
		if size > int64(len(a.data)-a.pos) {
			return
		}
		a.box(name, a.pos+int(size), at)
	}
}

// box takes note of a box that has come in whole.
func (a *arriving) box(name string, end int, at time.Duration) {
	switch name {
	case "moof":
		if a.header < 0 {
			a.header = a.pos
		}
		a.open = a.pos
	case "mdat":
		if a.open >= 0 {
			a.parts = append(a.parts, fragment{a.open, end, at})
			a.open = -1
		}
	}
	a.pos = end
}

// finish is called when no more will come.
func (a *arriving) finish(at time.Duration) {
	if rest := a.data[a.pos:]; !a.broken && len(rest) >= 8 && binary.BigEndian.Uint32(rest) == 0 {
		a.box(string(rest[4:8]), len(a.data), at)
	}
}

// headerSum is a short name for the header's bytes: two headers with the same
// one are the same.
func (a *arriving) headerSum() string {
	if a.header < 0 {
		return ""
	}
	sum := sha256.Sum256(a.data[:a.header])
	return hex.EncodeToString(sum[:])[:16]
}

// liner cuts what comes in pieces into lines. Windows ends them with one
// character more, which goes.
type liner struct{ rest []byte }

func (l *liner) add(b []byte, each func(line string)) {
	l.rest = append(l.rest, b...)
	for {
		line, after, whole := bytes.Cut(l.rest, []byte("\n"))
		if !whole {
			return
		}
		each(strings.TrimRight(string(line), "\r"))
		l.rest = after
	}
}

// frameLine reads a line that stands for one frame that was encoded:
//
//	0,         24,         24,        1,     3731, 0x1ef83d17, F=0x0, ...
//
// which is the track, when the frame is decoded and shown (counted in frames,
// for these films), how long, how large, and a checksum. A field "F=" follows
// for a frame that is not a key frame.
func frameLine(line string) (at int64, key, ok bool) {
	f := strings.Split(line, ",")
	if strings.HasPrefix(line, "#") || len(f) < 6 {
		return 0, false, false
	}
	at, err := strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
	if err != nil {
		return 0, false, false
	}
	key = true
	for _, x := range f[6:] {
		if v, has := strings.CutPrefix(strings.TrimSpace(x), "F=0x"); has {
			n, _ := strconv.ParseUint(v, 16, 64)
			key = n&1 != 0
		}
	}
	return at, key, true
}

// filmMs is the time of frame n of a film, in milliseconds.
func filmMs(n int64) int64 {
	return int64(math.Round(float64(n) * 1000 * rateDen / rateNum))
}

// packet is one frame of a converted film, as ffprobe lists them.
type packet struct {
	pts, dts string // when it is shown and decoded, letter for letter
	ms       int64  // when it is shown, on the test film's own clock
	size     int64
	key      bool
}

// readPackets reads ffprobe's list. Older versions leave a comma at the end of a
// line.
func readPackets(out []byte) (all []packet, ok bool) {
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		f := strings.Split(line, ",")
		if len(f) < 4 {
			return nil, false
		}
		ms, err := seconds(f[0])
		size, err2 := strconv.ParseInt(f[2], 10, 64)
		if err != nil || err2 != nil {
			return nil, false
		}
		all = append(all, packet{pts: f[0], dts: f[1], ms: ms - outputOffsetMs, size: size, key: strings.HasPrefix(f[3], "K")})
	}
	return all, len(all) > 0
}

// readMarks reads what ffprobe found a converted film to say of itself. What is
// not one of its own short words is not handed on.
func readMarks(out []byte) *Marks {
	type look struct {
		Format    string `json:"pix_fmt"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
		Shape     string `json:"sample_aspect_ratio"`
		Range     string `json:"color_range"`
		Space     string `json:"color_space"`
		Transfer  string `json:"color_transfer"`
		Primaries string `json:"color_primaries"`
	}
	var said struct {
		Frames  []look
		Streams []struct {
			look
			Profile   string `json:"profile"`
			Level     int    `json:"level"`
			Reordered int    `json:"has_b_frames"`
		}
	}
	if json.Unmarshal(out, &said) != nil || len(said.Frames) == 0 || len(said.Streams) == 0 {
		return nil
	}
	word := func(s string) string {
		if s != "" && !plainWord.MatchString(s) {
			return "other"
		}
		return s
	}
	of := func(l look) Look {
		return Look{word(l.Format), l.Width, l.Height, word(l.Shape), word(l.Range), word(l.Space), word(l.Transfer), word(l.Primaries)}
	}
	file := said.Streams[0]
	return &Marks{Profile: word(file.Profile), Level: file.Level, Reordered: file.Reordered, File: of(file.look), Frame: of(said.Frames[0])}
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9:./ -]{1,30}$`)

// readTimes reads the shorter list that is made of the test films themselves.
func readTimes(out []byte) (all []int64, ok bool) {
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r,")
		if line == "" {
			continue
		}
		ms, err := seconds(line)
		if err != nil {
			return nil, false
		}
		all = append(all, ms)
	}
	return all, len(all) > 0
}

// seconds reads a time in seconds and gives it in milliseconds.
func seconds(s string) (int64, error) {
	v, err := strconv.ParseFloat(s, 64)
	return int64(math.Round(v * 1000)), err
}

// likeness is how close one frame is to another, in decibels: the higher, the
// closer. Two encodes of one film come to 40 and more; 100 stands for "the same".
type likeness struct{ all, y, u, v float64 }

// likenessLine reads a line of a comparison:
//
//	n:3 mse_avg:0.52 ... psnr_avg:50.95 psnr_y:50.10 psnr_u:53.21 psnr_v:53.02
func likenessLine(line string) (l likeness, ok bool) {
	for _, f := range strings.Fields(line) {
		name, value, _ := strings.Cut(f, ":")
		var to *float64
		switch name {
		case "psnr_avg":
			to, ok = &l.all, true
		case "psnr_y":
			to = &l.y
		case "psnr_u":
			to = &l.u
		case "psnr_v":
			to = &l.v
		default:
			continue
		}
		v, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(v) {
			return likeness{}, false
		}
		*to = min(v, 100) // "inf" is two pictures without any difference
	}
	return l, ok
}
