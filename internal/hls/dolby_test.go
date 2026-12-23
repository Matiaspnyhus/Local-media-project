package hls

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file makes films in Dolby Vision, which no program at hand does.
//
// In profile 5 the picture is stored in colours that are Dolby's own, and
// with every frame comes a note that says how to get from there to ordinary
// ones. Everything about the notes here is the plainest there can be: the
// colours are not reshaped, and every frame has the same note. What is in
// them, and in what order, is what ffmpeg reads (libavcodec/dovi_rpudec.c).

// bitRow is a row of bits being written.
type bitRow []byte

func (r *bitRow) put(n int, v int64) {
	for n--; n >= 0; n-- {
		*r = append(*r, byte(v>>n)&1)
	}
}

// count writes a number that is usually small in as few bits as it takes,
// and either the same for one that may be below zero.
func (r *bitRow) count(v int64) {
	n := 0
	for (v+1)>>(n+1) > 0 {
		n++
	}
	r.put(n, 0)
	r.put(n+1, v+1)
}

func (r *bitRow) either(v int64) {
	if v > 0 {
		r.count(2*v - 1)
	} else {
		r.count(-2 * v)
	}
}

func (r bitRow) bytes() []byte {
	out := make([]byte, (len(r)+7)/8)
	for i, b := range r {
		out[i/8] |= b << (7 - i%8)
	}
	return out
}

// The two steps out of Dolby's colours, as they stand in every note: from
// what is stored to three signals, and from those, once they are light, to
// the light of what are nearly the eye's three receptors.
var (
	dolbySignals = [9]int64{8192, 799, 1681, 8192, -933, 1091, 8192, 267, -5545}                                                             // in 8192ths
	dolbyMixing  = [9]int64{17081, -349, -349, -349, 17081, -349, -349, -349, 17081}                                                         // in 16384ths
	fromLMS      = mat{{3.06441879, -2.16597676, 0.10155818}, {-0.65612108, 1.78554118, -0.12943749}, {0.01736321, -0.04725154, 1.03004253}} // to BT.2020
)

// dolbyNote is the note for one frame, ready to go into an HEVC stream.
func dolbyNote() []byte {
	var r bitRow
	r.put(6, 2)   // the kind of note
	r.put(11, 18) // its format
	r.put(8, 0)   // profile and level of what follows
	r.put(1, 1)   // the parts that say how the picture is stored are here
	r.put(1, 0)
	r.put(2, 0)
	r.count(23) // fractions are in 2^23rds
	r.put(2, 1)
	r.put(1, 1) // full range
	r.count(2)  // ten bits, ten bits, twelve bits
	r.count(2)
	r.count(4)
	r.put(1, 0)
	r.put(3, 0)
	r.put(1, 0)
	r.put(1, 1) // no second picture beside this one
	r.put(1, 1) // here come all the numbers
	r.put(1, 0)
	r.count(0)
	r.count(0)
	r.count(0)
	for range 3 { // each of the three is one piece, from end to end
		r.count(0)
		r.put(10, 0)
		r.put(10, 1023)
	}
	r.count(0)
	r.count(0)
	for range 3 { // which is left as it is: 0 plus 1 times itself
		r.count(0)
		r.count(0)
		r.put(1, 0)
		r.either(0)
		r.put(23, 0)
		r.either(1)
		r.put(23, 0)
	}
	r.count(0)
	r.count(0)
	r.count(1)
	for _, v := range dolbySignals {
		r.put(16, v&0xffff)
	}
	for _, v := range []int64{0, 1 << 27, 1 << 27} {
		r.put(32, v)
	}
	for _, v := range dolbyMixing {
		r.put(16, v&0xffff)
	}
	r.put(16, 65535)
	r.put(16, 0)
	r.put(16, 0)
	r.put(32, 0)
	r.put(5, 12)
	r.put(2, 2)
	r.put(2, 0)
	r.put(2, 1)
	r.put(12, 62)   // the screen it was graded on: black,
	r.put(12, 3696) // white,
	r.put(10, 42)   // and how far across it is
	r.count(0)
	body := r.bytes()
	// A sum over all of it, by which a reader tells whether it is whole.
	sum := uint32(0xffffffff)
	for _, b := range body {
		sum ^= uint32(b) << 24
		for range 8 {
			if sum&0x80000000 != 0 {
				sum = sum<<1 ^ 0x04c11db7
			} else {
				sum <<= 1
			}
		}
	}
	body = append(binary.BigEndian.AppendUint32(append([]byte{0x19}, body...), sum), 0x80)
	// Two zeros and a small number would read as the start of something
	// new, so a 3 is put between them.
	note, zeros := []byte{0x7c, 0x01}, 0
	for _, b := range body {
		if zeros >= 2 && b <= 3 {
			note, zeros = append(note, 3), 0
		}
		if note = append(note, b); b == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return note
}

// withNotes puts the note after every picture of an HEVC stream.
func withNotes(hevc []byte) (out []byte) {
	start, note := []byte{0, 0, 0, 1}, dolbyNote()
	open := false // a picture has begun, and its note is still to come
	for _, unit := range bytes.Split(hevc, []byte{0, 0, 1}) {
		unit = bytes.TrimRight(unit, "\x00")
		if len(unit) < 3 {
			continue
		}
		kind := unit[0] >> 1 & 63
		picture := kind < 32
		if open && (picture && unit[2]&0x80 != 0 || kind >= 32 && kind <= 35 || kind == 39) {
			out = append(append(out, start...), note...)
			open = false
		}
		out = append(append(out, start...), unit...)
		open = open || picture
	}
	return append(append(out, start...), note...)
}

// sayDolby writes into an MP4 file which profile of Dolby Vision its picture
// is in, and what it is to a player that knows nothing of that.
func sayDolby(t *testing.T, path string, profile, base byte) {
	t.Helper()
	mp4, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	name := "dvcC"
	if profile > 7 {
		name = "dvvC"
	}
	box := append([]byte{0, 0, 0, 32}, name...)
	box = append(append(box, 1, 0, profile<<1, 1<<3|0b101, base<<4), make([]byte, 19)...)
	// It goes at the end of the description of the picture, and every box
	// around that grows by as much. They are all in the file's index, which
	// is the last thing in it, so nothing else moves.
	from, to := 0, len(mp4)
	var around []int
	for _, want := range []string{"moov", "trak", "mdia", "minf", "stbl", "stsd", "hvc1"} {
		at := from
		for ; at+8 <= to && string(mp4[at+4:at+8]) != want; at += int(max(8, binary.BigEndian.Uint32(mp4[at:]))) {
		}
		if at+8 > to {
			t.Fatalf("no %q in the film that is to be Dolby Vision", want)
		}
		around, from, to = append(around, at), at+8, at+int(binary.BigEndian.Uint32(mp4[at:]))
		if want == "stsd" {
			from += 8 // a version and a count come before what is in it
		}
	}
	for _, at := range around {
		binary.BigEndian.PutUint32(mp4[at:], binary.BigEndian.Uint32(mp4[at:])+uint32(len(box)))
	}
	mp4 = append(mp4[:to:to], append(box, mp4[to:]...)...)
	if err := os.WriteFile(path, mp4, 0o600); err != nil {
		t.Fatal(err)
	}
}

// dolbyFilm makes a film in Dolby Vision 5 out of a picture whose numbers
// are taken for Dolby's: given as the arguments that read it into ffmpeg.
// say is whether the file says what it is; the frames' notes always do.
// sound is how many seconds of sound it has, or "".
func dolbyFilm(t *testing.T, ffmpeg, path string, say bool, sound string, in []byte, picture ...string) {
	t.Helper()
	hevc := runFfmpeg(t, ffmpeg, in, append(picture, "-pix_fmt", "yuv420p10le", "-c:v", "libx265", "-preset", "ultrafast",
		"-x265-params", "log-level=error:crf=4:keyint=60:bframes=0", "-f", "hevc", "-")...)
	raw := filepath.Join(t.TempDir(), "notes.hevc")
	if err := os.WriteFile(raw, withNotes(hevc), 0o600); err != nil {
		t.Fatal(err)
	}
	a := []string{"-r", "24", "-f", "hevc", "-i", raw}
	if sound != "" {
		a = append(a, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration="+sound, "-c:a", "aac", "-b:a", "96k")
	}
	runFfmpeg(t, ffmpeg, nil, append(a, "-c:v", "copy", "-tag:v", "hvc1", "-y", path)...)
	if say {
		sayDolby(t, path, 5, 0)
	}
}

// toDolby is what Dolby Vision 5 stores for light of so many nits, in
// BT.2020's colours: the steps in the notes, backwards.
func toDolby(nits rgb) rgb {
	var signals, mixing mat
	for i := range 9 {
		signals[i/3][i%3], mixing[i/3][i%3] = float64(dolbySignals[i])/8192, float64(dolbyMixing[i])/16384
	}
	v := signals.inverse().of(each(mixing.inverse().of(fromLMS.inverse().of(nits)), pq))
	return rgb{v[0], v[1] + 0.5, v[2] + 0.5}
}

// A film in Dolby Vision's own colours comes out in ordinary ones, by the
// notes that come with its frames; or it is said that this ffmpeg cannot do
// it. It is never converted as if it were anything else.
func TestDolbyVisionsOwnColoursAreShownAsNormalOnes(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	t.Parallel() // side by side with the others that make their own films, to save time
	to2020, back := between(xy709, xy2020), between(xy2020, xy709)
	var stored [][3]uint16
	var want []rgb
	add := func(nits rgb) {
		var code [3]uint16
		for i, v := range toDolby(nits) {
			code[i] = uint16(math.Round(1023 * min(1, max(0, v))))
		}
		stored, want = append(stored, code), append(want, normalOf(nits, back))
	}
	for _, g := range greys {
		add(rgb{g.nits, g.nits, g.nits})
	}
	for _, v := range visible[8:] {
		add(to2020(each(v, func(x float64) float64 { return 203 * toLight(x/255) })))
	}
	const w, h = 320, 180
	frame := paint(w, h, 10, stored)
	for _, says := range []bool{true, false} {
		film := filepath.Join(t.TempDir(), fmt.Sprintf("dolby-%v.mp4", says))
		dolbyFilm(t, ffmpeg, film, says, "", frame, "-f", "rawvideo", "-pix_fmt", "yuv420p10le", "-s", fmt.Sprintf("%dx%d", w, h), "-r", "24", "-i", "-", "-vf", "loop=loop=9:size=1:start=0,setparams=range=pc")
		facts, err := ProbePicture(context.Background(), ffprobe, film)
		if err != nil || facts.DoVi != 5 || facts.DoViBase != 0 || facts.Colour().Light != DolbyVision {
			t.Fatalf("the film, which says that it is Dolby Vision: %v, is taken for %+v (%v)", says, facts, err)
		}
		if !abilitiesHere(t).Tonemapx {
			if _, _, err := Prepare(facts, abilitiesHere(t), at1080); err != ErrDolbyVision {
				t.Errorf("without tonemapx, asked to convert the film: %v, want %v", err, ErrDolbyVision)
			}
			continue
		}
		spec, _ := convertSpec(t, ffprobe, film)
		spec.AudioTrack = -1
		got := shown(t, ffmpeg, ffprobe, spec, len(stored))
		n := len(greys)
		worst, at := furthest(got[:n], want[:n])
		worstColour, atColour := furthest(got[n:], want[n:])
		t.Logf("the grey furthest off is that of %.0f nits, by %.1f; the colour, %.0f shown as %.0f, by %.1f", greys[at].nits, worst, want[n+atColour], got[n+atColour], worstColour)
		// The filter works the colours out by a short cut, for speed, and
		// says so: strong ones come out a little off.
		if worst > 4 || worstColour > 25 {
			t.Errorf("a grey of %.0f nits is shown as %.1f, want %.0f give or take 4; a colour that should be shown as %.0f as %.1f, which is to be no further off than 25", greys[at].nits, got[at], want[at], want[n+atColour], got[n+atColour])
		}
		// That is the notes' doing. Without them the picture is purple and
		// green.
		a := args(spec, 0, 8, 60)
		for i := range a {
			a[i] = strings.Replace(a[i], "apply_dovi=1", "apply_dovi=0", 1)
		}
		p := joined(t, runFfmpeg(t, ffmpeg, nil, a...))
		if far, _ := furthest(patchesOf(t, ffmpeg, p, w, h, len(stored)), want); far < 100 {
			t.Errorf("the film comes out nearly right without its notes as well (%.1f off at most), so this proves nothing", far)
		}
	}
}
