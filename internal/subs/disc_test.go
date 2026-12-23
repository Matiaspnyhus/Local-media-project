package subs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The pieces of a disc's captions, as a film has them: a kind, a length and
// the rest. These are made by hand, so that they can be made wrong.

func discPiece(kind byte, content ...byte) string {
	return string(append([]byte{kind, byte(len(content) >> 8), byte(len(content))}, content...))
}

// discShows begins a set for a picture of 720 by 576 that shows so many
// things.
func discShows(things int) string {
	about := []byte{0x02, 0xD0, 0x02, 0x40, 0x10, 0, 0, 0x80, 0, 0, byte(things)}
	for i := 0; i < things; i++ {
		about = append(about, 0, byte(i), 0, 0, 0, 100, 0, 200)
	}
	return discPiece(discShow, about...)
}

var (
	aWindow  = discPiece(discWindow, 1, 0, 0, 100, 0, 200, 0, 50, 0, 50)
	aPalette = discPiece(discPalette, 0, 0, 1, 200, 128, 128, 255)
	aPicture = discPiece(discPicture, 0, 0, 0, 0xC0, 0, 0, 8, 0, 4, 0, 1, 1, 0, 0)
	theEnd   = discPiece(discClose)
	aCaption = discShows(1) + aWindow + aPalette + aPicture + theEnd
	nothing  = discShows(0) + aWindow + theEnd
)

// told says what is in a ".sup" file: for each set its time in thousandths
// of a second, and its pieces ("show 1" for one that shows one thing). It
// also returns the facts the file gives by itself.
func told(t *testing.T, path string) (sets []string, by PictureFacts) {
	t.Helper()
	names := map[byte]string{discPalette: "colours", discPicture: "picture", discWindow: "window", discClose: "end"}
	for b := mustRead(t, path); len(b) > 0; {
		if len(b) < 13 || string(b[:2]) != "PG" || len(b) < 13+int(binary.BigEndian.Uint16(b[11:13])) {
			t.Fatalf("%d bytes at the end of the file are no piece: % x", len(b), b)
		}
		shown, decoded := binary.BigEndian.Uint32(b[2:6]), binary.BigEndian.Uint32(b[6:10])
		if shown != decoded || shown%90 != 0 {
			t.Errorf("a piece with the times %d and %d", shown, decoded)
		}
		name := names[b[10]]
		if b[10] == discShow {
			sets = append(sets, fmt.Sprint(shown/90))
			name = fmt.Sprintf("show %d", b[23])
		}
		sets[len(sets)-1] += " " + name
		b = b[13+int(binary.BigEndian.Uint16(b[11:13])):]
	}
	by, err := ReadPicture(path)
	if err != nil {
		t.Errorf("ReadPicture: %v", err)
	}
	return sets, by
}

// What becomes of each set of a disc's track. ffmpeg stopped writing the
// track at the first piece that was not in order; now such a set costs one
// caption at most. (Its decoder shows nothing for a set that is not closed,
// so leaving that one out loses nothing that could be seen.)
func TestWritingADiscTrack(t *testing.T) {
	const caption = " show 1 window colours picture end"
	short := discPiece(discPicture, 1, 2, 3, 4)[:5] // says it is four bytes long, and has two
	for name, c := range map[string]struct {
		captions []textCaption
		want     []string
		lost     int
	}{
		"two captions, each taken away again": {[]textCaption{{1000, 0, aCaption}, {3000, 0, nothing}, {5000, 0, aCaption}, {6000, 0, nothing}},
			[]string{"1000" + caption, "3000 show 0 window end", "5000" + caption, "6000 show 0 window end"}, 0},
		"a piece at a time, as a disc has them": {[]textCaption{{1000, 0, discShows(1)}, {900, 0, aWindow}, {910, 0, aPalette}, {950, 0, aPicture}, {950, 0, theEnd}, {3000, 0, discShows(0)}, {2990, 0, theEnd}},
			[]string{"1000" + caption, "3000 show 0 end"}, 0},
		"sets that show nothing come first": {[]textCaption{{0, 0, nothing}, {500, 0, nothing}, {1000, 0, aCaption}}, []string{"1000" + caption}, 0},
		// (One of those has colours in it, which a caption after it may use.)
		"one of them brings something along": {[]textCaption{{0, 0, nothing}, {500, 0, discShows(0) + aPalette + theEnd}, {1000, 0, discShows(1) + aPicture + theEnd}},
			[]string{"500 show 0 colours end", "1000 show 1 picture end"}, 0},
		"two sets in one":                  {[]textCaption{{1000, 0, aCaption + nothing}}, []string{"1000" + caption, "1000 show 0 window end"}, 0},
		"something after the end of a set": {[]textCaption{{1000, 0, aCaption + aPalette}, {2000, 0, nothing}}, []string{"1000" + caption, "2000 show 0 window end"}, 0},

		"a piece that is not whole": {[]textCaption{{1000, 0, aCaption}, {3000, 0, nothing}, {5000, 0, discShows(1) + aWindow + short}, {6000, 0, nothing}, {7000, 0, aCaption}},
			[]string{"1000" + caption, "3000 show 0 window end", "6000 show 0 window end", "7000" + caption}, 1},
		// The caption that is showing goes when the damaged one would have
		// come, and not a moment later or earlier.
		"a piece that is not whole, over a caption": {[]textCaption{{1000, 0, aCaption}, {3000, 0, discShows(1) + aWindow + short}, {9000, 0, aCaption}},
			[]string{"1000" + caption, "3000 show 0 end", "9000" + caption}, 1},
		"what takes a caption away is not whole": {[]textCaption{{1000, 0, aCaption}, {3000, 0, discShows(0) + short}, {9000, 0, aCaption}},
			[]string{"1000" + caption, "3000 show 0 end", "9000" + caption}, 0},
		"a set that is never closed": {[]textCaption{{1000, 0, aCaption}, {3000, 0, discShows(1) + aPicture}, {5000, 0, aCaption}},
			[]string{"1000" + caption, "3000 show 0 end", "5000" + caption}, 1},
		"the last set is not closed": {[]textCaption{{1000, 0, aCaption}, {3000, 0, nothing}, {5000, 0, discShows(1) + aPicture}},
			[]string{"1000" + caption, "3000 show 0 window end"}, 1},
		"the first set is not whole":         {[]textCaption{{1000, 0, discShows(1) + short}, {5000, 0, aCaption}}, []string{"5000" + caption}, 1},
		"the beginning of a set":             {[]textCaption{{1000, 0, aCaption}, {2000, 0, aCaption[:9]}, {5000, 0, aCaption}}, []string{"1000" + caption, "2000 show 0 end", "5000" + caption}, 1},
		"a piece of no kind there is":        {[]textCaption{{1000, 0, aCaption}, {2000, 0, discShows(1) + discPiece(0x20, 1) + theEnd}}, []string{"1000" + caption, "2000 show 0 end"}, 1},
		"something else altogether":          {[]textCaption{{1000, 0, aCaption}, {2000, 0, "words, not pictures"}}, []string{"1000" + caption, "2000 show 0 end"}, 1},
		"three things at once":               {[]textCaption{{1000, 0, aCaption}, {2000, 0, discShows(3) + aPicture + theEnd}}, []string{"1000" + caption, "2000 show 0 end"}, 1},
		"a set that says too little":         {[]textCaption{{1000, 0, aCaption}, {2000, 0, discPiece(discShow, 2, 0xD0, 2, 0x40, 0x10, 0, 0, 0x80, 0, 0, 1) + theEnd}}, []string{"1000" + caption, "2000 show 0 end"}, 1},
		"a set for a picture of no size":     {[]textCaption{{1000, 0, discPiece(discShow, 0, 0, 0, 0, 0x10, 0, 0, 0x80, 0, 0, 0) + theEnd}, {2000, 0, aCaption}}, []string{"2000" + caption}, 0},
		"nothing in it":                      {[]textCaption{{1000, 0, aCaption}, {2000, 0, ""}}, []string{"1000" + caption}, 0},
		"a recording that begins halfway":    {[]textCaption{{100, 0, aPicture + theEnd}, {2000, 0, nothing}, {5000, 0, aCaption}}, []string{"5000" + caption}, 1},
		"the same, a piece at a time":        {[]textCaption{{100, 0, aPalette}, {100, 0, aPicture}, {100, 0, theEnd}, {5000, 0, aCaption}}, []string{"5000" + caption}, 1},
		"the end of a set and no more":       {[]textCaption{{100, 0, theEnd}, {5000, 0, aCaption}}, []string{"5000" + caption}, 0},
		"later than such a file can say":     {[]textCaption{{1000, 0, aCaption}, {47721859, 0, aCaption}, {48000000, 0, nothing}}, []string{"1000" + caption}, 1},
		"the latest it can say":              {[]textCaption{{47721858, 0, aCaption}}, []string{"47721858" + caption}, 0},
		"no captions at all":                 {nil, nil, 0},
		"nothing but sets that show nothing": {[]textCaption{{1000, 0, nothing}, {2000, 0, nothing}}, nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			to := filepath.Join(t.TempDir(), "p0.sup")
			made, err := writeDisc(written(t, "p0.mks", copyMKS("S_HDMV/PGS", "", c.captions...)), to)
			if err != nil {
				t.Fatal(err)
			}
			sets, by := told(t, to)
			if !reflect.DeepEqual(sets, c.want) || made.lost != c.lost {
				t.Errorf("%d lost, want %d:\n %q\nwant\n %q", made.lost, c.lost, sets, c.want)
			}
			// What is said about it is what the file says itself, and the
			// time is that of its first piece, which jumps are counted from.
			want := PictureFacts{FirstMs: -1}
			if len(c.want) > 0 {
				want = PictureFacts{Width: 720, Height: 576}
				fmt.Sscan(c.want[0], &want.FirstMs)
			}
			if st, err := os.Stat(to); err != nil || made.size != st.Size() || made.PictureFacts != want || by != want {
				t.Errorf("said of it: %+v; by the file itself: %+v; want %+v (%v)", made, by, want, err)
			}
		})
	}
	to := filepath.Join(t.TempDir(), "p0.sup")
	if _, err := writeDisc(written(t, "p0.mks", copyMKS("S_VOBSUB", "")), to); !errors.Is(err, errNotUsable) {
		t.Errorf("a DVD's track taken for a disc's: %v", err)
	}
	if _, err := writeDisc(filepath.Join(t.TempDir(), "never written"), to); !errors.Is(err, errNotWhole) {
		t.Errorf("a copy that is not there: %v", err)
	}
	// Cut anywhere, ffmpeg's copy is not taken for a shorter track.
	whole := copyMKS("S_HDMV/PGS", "", textCaption{1000, 0, aCaption}, textCaption{2000, 0, nothing}, textCaption{3000, 0, aCaption})
	for cut := 0; cut < len(whole); cut++ {
		if _, err := writeDisc(written(t, "p0.mks", whole[:cut]), to); !errors.Is(err, errNotWhole) {
			t.Fatalf("cut after %d of %d bytes: %v", cut, len(whole), err)
		}
	}
}

// A track in which nothing is wrong comes out byte for byte as ffmpeg
// writes it when it is asked for the ".sup" file itself.
func TestADiscTrackIsWhatFFmpegWrites(t *testing.T) {
	tl := tools(t)
	for film, n := range map[string]string{"five": "2", "late": "0"} {
		path := madeFilm(t, tl, film)
		dir, _, _ := extracted(t, tl, path)
		by := filepath.Join(t.TempDir(), "by-ffmpeg.sup")
		made(t, tl, "-copyts", "-i", path, "-map", "0:s:"+n, "-c", "copy", "-f", "sup", by)
		if got, want := mustRead(t, filepath.Join(dir, "p"+n+".sup")), mustRead(t, by); string(got) != string(want) {
			t.Errorf("%s: %d bytes, and ffmpeg writes %d", film, len(got), len(want))
			at := 0
			for at < len(got) && at < len(want) && got[at] == want[at] {
				at++
			}
			t.Logf("the first difference is at byte %d", at)
		}
	}
}
