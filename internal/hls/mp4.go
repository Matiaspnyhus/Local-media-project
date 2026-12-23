package hls

import (
	"bufio"
	"encoding/binary"
	"io"
)

// The little of the MP4 format this package needs: enough to tell the
// stream's header from its fragments, and to read when the picture in a
// fragment starts.

// boxHeader reads one box header. raw is the header exactly as read, and
// payload how many bytes of the box follow it. The error is io.EOF only if
// there is no further box at all, and not if one has begun.
func boxHeader(r *bufio.Reader) (typ string, raw []byte, payload int64, err error) {
	raw = make([]byte, 8, 16)
	if _, err = io.ReadFull(r, raw); err != nil {
		return
	}
	size := int64(binary.BigEndian.Uint32(raw[:4]))
	typ = string(raw[4:8])
	if size == 1 {
		raw = raw[:16]
		if _, err = io.ReadFull(r, raw[8:]); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return
		}
		size = int64(binary.BigEndian.Uint64(raw[8:]))
	}
	if size < int64(len(raw)) {
		err = errOddOutput
		return
	}
	return typ, raw, size - int64(len(raw)), nil
}

// children calls fn for each box directly inside body.
func children(body []byte, fn func(typ string, body []byte)) {
	for len(body) >= 8 {
		size := int(binary.BigEndian.Uint32(body[:4]))
		if size < 8 || size > len(body) {
			return
		}
		fn(string(body[4:8]), body[8:size])
		body = body[size:]
	}
}

// track is a track's number and its clock's ticks per second.
type track struct {
	id    uint32
	scale uint32
	// edit is the tick of the track's clock that the header says is shown
	// first (its "edit list"). A frame is stored with the time it is decoded
	// at and how long after that it is shown; taking edit away from their
	// sum gives the time it is shown at. editAt is where in the header the
	// number is written, so that it can be changed there.
	edit   int64
	editAt []byte
}

// findVideo reads the header (the body of a moov box) for the picture track.
func findVideo(moov []byte) track {
	v := findTrack(moov, "vide")
	if v.scale == 0 {
		v.id, v.scale = 1, 1000
	}
	return v
}

// findTrack reads the header for the first track of a kind: "vide" is the
// picture, "soun" the sound. Its scale is 0 if there is none.
func findTrack(moov []byte, kind string) track {
	var v track
	children(moov, func(typ string, trak []byte) {
		if typ != "trak" || v.scale != 0 {
			return
		}
		var id, scale uint32
		var edit int64
		var editAt []byte
		var handler string
		children(trak, func(typ string, b []byte) {
			switch typ {
			case "tkhd":
				if len(b) >= 24 && b[0] == 1 {
					id = binary.BigEndian.Uint32(b[20:24])
				} else if len(b) >= 16 {
					id = binary.BigEndian.Uint32(b[12:16])
				}
			case "edts":
				children(b, func(typ string, b []byte) {
					if typ == "elst" {
						edit, editAt = editStart(b)
					}
				})
			case "mdia":
				children(b, func(typ string, b []byte) {
					switch typ {
					case "mdhd":
						if len(b) >= 24 && b[0] == 1 {
							scale = binary.BigEndian.Uint32(b[20:24])
						} else if len(b) >= 16 {
							scale = binary.BigEndian.Uint32(b[12:16])
						}
					case "hdlr":
						if len(b) >= 12 {
							handler = string(b[8:12])
						}
					}
				})
			}
		})
		if handler == kind && scale > 0 {
			v = track{id: id, scale: scale, edit: edit, editAt: editAt}
		}
	})
	return v
}

// editStart reads an edit list (the body of an elst box) for the tick of
// the track's clock that is shown first, and where in the list it stands.
func editStart(b []byte) (tick int64, at []byte) {
	if len(b) < 8 {
		return 0, nil
	}
	// Each entry is a length and a starting tick, in 32 or 64 bits, and a
	// speed. A starting tick of -1 marks a pause, not a place in the track.
	size := 12
	if b[0] == 1 {
		size = 20
	}
	n := binary.BigEndian.Uint32(b[4:8])
	for e := b[8:]; n > 0 && len(e) >= size; n, e = n-1, e[size:] {
		at = e[4:8]
		if b[0] == 1 {
			at = e[8:16]
		}
		if t := number(at); t >= 0 {
			return t, at
		}
	}
	return 0, nil
}

// number reads a whole number written in 4 or 8 bytes, and setNumber
// writes one in its place.
func number(b []byte) int64 {
	if len(b) == 4 {
		return int64(int32(binary.BigEndian.Uint32(b)))
	}
	return int64(binary.BigEndian.Uint64(b))
}

func setNumber(b []byte, v int64) {
	if len(b) == 4 {
		binary.BigEndian.PutUint32(b, uint32(v))
		return
	}
	binary.BigEndian.PutUint64(b, uint64(v))
}

// fragmentStart returns when the key frame that opens a fragment (the body
// of a moof box) is shown, in milliseconds on the converter's clock. Asked
// for the sound track, it returns when the sound in the fragment begins; ok
// says whether the fragment has any of the track that was asked for.
//
// That is not the time the fragment is stamped with, which is when the key
// frame is decoded: frames are stored in the order they are decoded, and how
// long after that a key frame is shown differs from one key frame to the
// next in films whose key frames are followed by frames shown before them,
// and in films with an uneven frame rate. The cuts are times a key frame is
// shown at, so that is the time a fragment is filed by.
//
// stamp is where in the fragment the time it is stamped with is written.
func fragmentStart(moof []byte, v track) (ms float64, stamp []byte, ok bool) {
	children(moof, func(typ string, traf []byte) {
		if typ != "traf" || ok {
			return
		}
		var id uint32
		var at []byte
		var run bool
		var later int64
		children(traf, func(typ string, b []byte) {
			switch typ {
			case "tfhd":
				if len(b) >= 8 {
					id = binary.BigEndian.Uint32(b[4:8])
				}
			case "tfdt":
				if len(b) >= 12 && b[0] == 1 {
					at = b[4:12]
				} else if len(b) >= 8 {
					at = b[4:8]
				}
			case "trun":
				if !run {
					later, run = firstShownAfter(b), true
				}
			}
		})
		if at != nil && id == v.id && v.scale != 0 {
			t := number(at)
			if len(at) == 4 {
				t = int64(binary.BigEndian.Uint32(at)) // the short form has no sign
			}
			ms, stamp, ok = float64(t+later-v.edit)*1000/float64(v.scale), at, true
		}
	})
	return
}

// firstShownAfter reads a list of frames (the body of a trun box) for how
// many ticks after it is decoded the first frame is shown.
func firstShownAfter(b []byte) int64 {
	if len(b) < 8 || binary.BigEndian.Uint32(b[4:8]) == 0 {
		return 0
	}
	flags := binary.BigEndian.Uint32(b[0:4]) & 0xffffff
	if flags&0x800 == 0 {
		return 0 // every frame is shown when it is decoded
	}
	// The value wanted is the last of up to four given for the first frame,
	// which follow up to two given for the list as a whole. Flags say which
	// are present.
	at := 8
	for _, present := range []uint32{0x1, 0x4, 0x100, 0x200, 0x400} {
		if flags&present != 0 {
			at += 4
		}
	}
	if len(b) < at+4 {
		return 0
	}
	if b[0] == 0 {
		return int64(binary.BigEndian.Uint32(b[at : at+4]))
	}
	return int64(int32(binary.BigEndian.Uint32(b[at : at+4])))
}

// fragmentLength returns how long all a fragment has of a track lasts, in
// milliseconds. ffmpeg writes that down for every frame and every piece of
// sound: once for all of them if they are of one length, or for each.
func fragmentLength(moof []byte, v track) float64 {
	var ticks int64
	children(moof, func(typ string, traf []byte) {
		if typ != "traf" || v.scale == 0 {
			return
		}
		var id uint32
		var each int64
		children(traf, func(typ string, b []byte) {
			switch {
			case typ == "tfhd" && len(b) >= 8:
				id = binary.BigEndian.Uint32(b[4:8])
				flags, at := binary.BigEndian.Uint32(b[0:4]), 8
				if flags&0x1 != 0 {
					at += 8
				}
				if flags&0x2 != 0 {
					at += 4
				}
				if flags&0x8 != 0 && len(b) >= at+4 {
					each = int64(binary.BigEndian.Uint32(b[at : at+4]))
				}
			case typ == "trun" && len(b) >= 8 && id == v.id:
				ticks += allLast(b, each)
			}
		})
	})
	return float64(ticks) * 1000 / float64(max(v.scale, 1))
}

// allLast reads a list of frames (the body of a trun box) for how many
// ticks they last together. each is how long one lasts if the list does not
// say.
func allLast(b []byte, each int64) (ticks int64) {
	flags, n := binary.BigEndian.Uint32(b[0:4]), int64(binary.BigEndian.Uint32(b[4:8]))
	if flags&0x100 == 0 {
		return n * each
	}
	// After up to two values for the list as a whole come up to four for each
	// frame, of which how long it lasts is the first.
	at, size := 8, 0
	for _, present := range []uint32{0x1, 0x4} {
		if flags&present != 0 {
			at += 4
		}
	}
	for _, present := range []uint32{0x100, 0x200, 0x400, 0x800} {
		if flags&present != 0 {
			size += 4
		}
	}
	for ; n > 0 && len(b) >= at+4; n, at = n-1, at+size {
		ticks += int64(binary.BigEndian.Uint32(b[at : at+4]))
	}
	return ticks
}
