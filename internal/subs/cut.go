package subs

import (
	"encoding/binary"
	"io"
	"os"
	"time"
)

// stopsEarly says why a film's file cannot be all of the film, in a few
// words, or returns "" if nothing shows that. It is for a copy or a
// download that was broken off, or is still arriving.
//
// Such a film is read all the same, as far as it goes: it can be watched as
// far as it goes, and wants its subtitles then. But the result has to say so
// (Result.EndMissing), and ffmpeg cannot be relied on to notice. It ends as
// if all were well, with a remark about it for some files and none for
// others. So the file itself is looked at, before it is read. (Only if its
// end cannot be read at all, noEnd, is that the drive's fault and not the
// film's, and it is not begun with.)
//
// Not everything can be seen here. A TV recording (".ts", ".m2ts") or a
// DVD's file (".vob") is a row of small pieces that says nowhere how many
// there should be: one that simply ends too soon looks like a shorter one.
// And ffmpeg reads past a hole in the middle of a film, without the
// captions that were in it. Of most films it says so (and then so does
// Result.FileDamaged), of a DVD's file never, and of a TV recording only if
// it trips over what is in the hole, a long run of zeros for example. What
// is taken out of such a file is right as far as the file goes; when the
// file changes, so does what is known of it, and it is read again.
func stopsEarly(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "" // ffprobe will say what is wrong with it
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return unfinished(f, st.Size())
}

const (
	endsTooSoon = "its file ends before the film does"
	noEnd       = "the last part of its file cannot be read"
	endsEmpty   = "the last part of its file is empty"
	breaksOff   = "its file breaks off part-way"
)

// unfinished looks at a film's file that is length bytes long.
//
// The two kinds of file most films are kept in say of themselves how long
// they are, at their beginning, and that is compared with how long the file
// really is. But many programs that copy or download make the file as long
// as it is going to be first, and then fill it. Until they are done, the
// end of it is all zeros.
func unfinished(r io.ReaderAt, length int64) string {
	empty, there := emptyEnd(r, length)
	about := lengthOf(r, length, empty)
	switch {
	case !there:
		return noEnd
	case about.more:
		return endsTooSoon
	case about.broken:
		return breaksOff
	case empty > 0 && !(about.known && about.whole <= length-empty):
		return endsEmpty
	}
	return ""
}

// claims is what a file says about how much it holds.
type claims struct {
	more   bool // more than there is
	broken bool // it goes on, and cannot be made out, before all has been read
	// whole is how much of the file is the film, if that is known: nothing
	// is missed by not being able to make out what comes after.
	known bool
	whole int64
}

// emptyEnd is how much of the end of a file is known to be zeros: 0, or as
// much as it looks at. That is a million bytes, half a second to a few
// seconds of film, which do not come to be all zeros in any film; and less
// in a small file. (Files are now and then filled up with a few thousand
// zeros to a round number.) there is false if the end cannot be read at
// all, although the file is said to be that long.
func emptyEnd(r io.ReaderAt, length int64) (empty int64, there bool) {
	n := min(1<<20, length/16)
	if n < 4096 {
		return 0, true
	}
	b := make([]byte, n)
	if got, _ := r.ReadAt(b, length-n); int64(got) < n {
		return 0, false
	}
	for _, c := range b {
		if c != 0 {
			return 0, true
		}
	}
	return n, true
}

// lengthOf reads what a file says about how much it holds. empty is how
// much of its end is zeros.
func lengthOf(r io.ReaderAt, length, empty int64) claims {
	var head [8]byte
	if n, _ := r.ReadAt(head[:], 0); n < len(head) {
		return claims{}
	}
	if binary.BigEndian.Uint32(head[:4]) == idEBML {
		return lengthOfMKV(r, length, empty)
	}
	switch string(head[4:8]) {
	case "ftyp", "styp", "moov", "mdat", "free", "skip", "wide", "pnot":
		return lengthOfMP4(r, length)
	}
	return claims{}
}

// lengthOfMKV is for MKV and WebM: after a short heading, one element holds
// the whole film and says its size (unless the film was written by a program
// that could not go back to fill it in, as when recording).
func lengthOfMKV(r io.ReaderAt, length, empty int64) claims {
	id, size, data, err := ebmlHeader(r, 0)
	if err != nil || id != idEBML || size == unknownSize {
		return claims{}
	}
	id, size, data, err = ebmlHeader(r, data+size)
	if err != nil || id != idSegment || size == unknownSize {
		return claims{}
	}
	if size > length-data {
		return claims{more: true}
	}
	end := data + size
	if end <= length-empty {
		return claims{known: true, whole: end}
	}
	// The film ends in zeros. That is in order if they stand where the file
	// says there is nothing: programs that change such files leave empty
	// places in them ("void"). Everything in the film is gone through to
	// find out, which takes a while, and is only done for a file like this.
	whole := data
	began := time.Now()
	for off := data; off < end; {
		id, size, body, err := ebmlHeader(r, off)
		if err != nil || size == unknownSize || size > end-body || time.Since(began) > 10*time.Second {
			return claims{}
		}
		off = body + size
		if id != idVoid {
			whole = off
		}
	}
	return claims{known: true, whole: whole}
}

const idVoid = 0xEC

// lengthOfMP4 is for MP4 and QuickTime: a row of boxes, each beginning with
// its size and a name of four letters.
//
// A film that was cut into pieces to be sent has two boxes for every few
// seconds, and can only be read from one to the next. If the row breaks
// off, whatever comes after is never found, and ffmpeg does not mention it.
// (Any other film has one box that says where everything is, so nothing is
// missed by not knowing what the last few bytes of a file are.)
//
// Only a box of a kind that belongs in that row is believed when it says
// that it is larger than what is left of the file. What looks like a box of
// another kind is something a program put after the film, such as a tag, and
// the film is not to be refused for ever over that.
func lengthOfMP4(r io.ReaderAt, length int64) claims {
	is := claims{known: true}
	pieces := false
	began := time.Now()
	// A million boxes are far more than any film has.
	for off, n := int64(0), 0; off < length && n < 1<<20; n++ {
		if n%256 == 255 && time.Since(began) > 20*time.Second {
			return claims{} // a slow drive: it is not worth waiting for
		}
		var b [16]byte
		got, _ := r.ReadAt(b[:], off)
		if got < 8 {
			break // a few stray bytes at the end
		}
		size, name := int64(binary.BigEndian.Uint32(b[:4])), string(b[4:8])
		for _, c := range b[4:8] {
			if c < 0x20 || c > 0x7E {
				name = "" // not a box
			}
		}
		switch {
		case size == 0 && name != "":
			size = length - off // the last box, which runs to wherever the file ends
		case size == 1:
			// A box too large for four bytes gives its size in the eight
			// that follow its name.
			if size = int64(binary.BigEndian.Uint64(b[8:16])); got < 16 || size < 16 {
				name = ""
			}
		}
		if size > length-off && boxKinds[name] {
			is.more = true
			break
		}
		if name == "" || size < 8 || size > length-off {
			// More than a few stray bytes.
			is.broken = pieces && length-off > max(1<<16, length/20)
			break
		}
		off += size
		switch name {
		case "moof":
			pieces = true
		case "free", "skip", "wide":
			continue // an empty place
		}
		is.whole = off
	}
	return is
}

// boxKinds are the names of the boxes that a film's file is a row of.
var boxKinds = map[string]bool{"ftyp": true, "styp": true, "moov": true, "mdat": true, "moof": true, "mfra": true, "sidx": true,
	"ssix": true, "prft": true, "emsg": true, "pdin": true, "free": true, "skip": true, "wide": true, "uuid": true, "udta": true,
	"meta": true, "pnot": true}
