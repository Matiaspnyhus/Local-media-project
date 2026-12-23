package subs

import (
	"encoding/binary"
	"io"
)

// A disc's picture track (PGS) is kept as a ".sup" file, the form such
// tracks have by themselves: a row of pieces, each with its time in front
// (see readSUP). A caption is a set of pieces: first one that says what is
// shown and where, then what it is made of, and last one that closes the
// set. It stays until the next set, so there is a set that shows nothing
// after most captions, to take them away.
//
// ffmpeg gives up on the whole track at the first piece that is not whole.
// Written here, only the caption with that piece is left out. It would have
// taken the place of whatever was showing, so if something was, a set that
// shows nothing is put in its place: a caption that has been answered long
// ago does not stay in the picture until the next one that is in order.

// The kinds of piece.
const (
	discPalette = 0x14
	discPicture = 0x15
	discShow    = 0x16 // begins a set: what is shown, and where
	discWindow  = 0x17
	discClose   = 0x80 // ends it
)

// maxDiscMs is the latest time a ".sup" file has room for: it counts
// 90,000ths of a second in four bytes, which is thirteen hours and a bit.
const maxDiscMs = 0xFFFFFFFF / 90

// writeDisc writes the ".sup" file for a disc's picture track from ffmpeg's
// copy of it.
func writeDisc(from, to string) (facts, error) {
	in, length, err := openCopy(from)
	if err != nil {
		return noFacts, err
	}
	defer in.Close()
	out, err := makeFile(to)
	if err != nil {
		return noFacts, err
	}
	d := discTrack{out: out, facts: noFacts}
	about, err := readCopy(in, length, func(_ *mksAbout, c caption) error { return d.add(c) })
	if err == nil && about.codec != "S_HDMV/PGS" {
		err = errNotUsable
	}
	if err == nil {
		err = d.end()
	}
	d.facts.size, err = out.finish(err)
	if err != nil {
		return noFacts, err
	}
	return d.facts, nil
}

// discTrack puts the sets of a disc's picture track together from its
// pieces and writes those that are whole. A caption of a film's track is
// mostly one set. In a file as discs have them (".m2ts") it is one piece.
type discTrack struct {
	out io.Writer
	facts
	set     discSet
	open    bool // a set is being put together
	showing bool // the last set that was written shows something
}

// discSet is a set that is being put together.
type discSet struct {
	pieces []byte
	atMs   int64 // when it is shown
	shows  bool  // it shows something, as far as is known
	// spoiled says a piece of it is not whole, or is of no kind there is.
	spoiled bool
	// headless says its first piece is missing: it is the rest of a caption
	// that was showing before the recording began.
	headless bool
}

// add takes in one caption as the film holds it.
func (d *discTrack) add(c caption) error {
	for b := c.data; len(b) > 0; {
		size := len(b) + 1
		if len(b) >= 3 {
			size = 3 + int(binary.BigEndian.Uint16(b[1:3]))
		}
		whole := size <= len(b)
		if b[0] == discShow || !d.open {
			if b[0] != discShow && len(b) < len(c.data) {
				return nil // something after a set that was closed
			}
			if err := d.end(); err != nil {
				return err
			}
			known := b[0] == discPalette || b[0] == discPicture || b[0] == discWindow || b[0] == discClose
			d.open = true
			d.set = discSet{pieces: d.set.pieces[:0], atMs: max(c.startMs, 0), headless: known && whole, shows: !known || !whole}
		}
		if !whole {
			d.set.spoiled = true
			return nil // nothing that follows it can be made out
		}
		piece := b[:size]
		b = b[size:]
		switch piece[0] {
		case discShow:
			// The size of the picture, its rate, a number for the set, three
			// marks, and how many things are shown (two at most), each with
			// eight bytes or more about it.
			if len(piece) >= 14 {
				d.set.shows = piece[13] > 0
			}
			if len(piece) < 14 || piece[13] > 2 || len(piece) < 14+8*int(piece[13]) || piece[3]|piece[4] == 0 || piece[5]|piece[6] == 0 {
				d.set.spoiled = true
			}
		case discPicture:
			d.set.shows = d.set.shows || d.set.headless
		case discPalette, discWindow, discClose:
		default:
			d.set.spoiled = true
		}
		d.set.pieces = append(d.set.pieces, piece...)
		if piece[0] == discClose {
			d.open = false
			if err := d.write(); err != nil {
				return err
			}
		}
	}
	return nil
}

// end deals with a set that was not closed: the next one has begun, or the
// track is over. Such a set is never shown.
func (d *discTrack) end() error {
	if !d.open {
		return nil
	}
	d.open, d.set.spoiled = false, true
	return d.write()
}

// write writes the set, or what takes its place.
func (d *discTrack) write() error {
	s := &d.set
	if s.headless || s.spoiled || s.atMs > maxDiscMs {
		if s.shows {
			d.lost++
		}
		if s.headless || !d.showing || s.atMs > maxDiscMs {
			return nil
		}
		// One for a picture as large as the others, that shows nothing.
		s.pieces = append(s.pieces[:0], discShow, 0, 11, byte(d.Width>>8), byte(d.Width), byte(d.Height>>8), byte(d.Height), 0x10, 0, 0, 0, 0, 0, 0, discClose, 0, 0)
		s.shows = false
	}
	if d.FirstMs < 0 {
		// The tracks of discs begin by showing nothing. That is left out,
		// unless it brings along something for later: ffmpeg counts a jump
		// into the file from its first piece (see Track.JumpBaseMs), and so
		// that is the first caption.
		if !s.shows && s.bringsNothing() {
			return nil
		}
		d.FirstMs = s.atMs
		d.Width, d.Height = int(binary.BigEndian.Uint16(s.pieces[3:5])), int(binary.BigEndian.Uint16(s.pieces[5:7]))
	}
	d.showing = s.shows
	// Each piece with the letters, when it is shown, and when it is to be
	// decoded: the same, as ffmpeg writes it.
	head := [10]byte{'P', 'G'}
	binary.BigEndian.PutUint32(head[2:6], uint32(s.atMs*90))
	binary.BigEndian.PutUint32(head[6:10], uint32(s.atMs*90))
	return s.each(func(piece []byte) error {
		if _, err := d.out.Write(head[:]); err != nil {
			return err
		}
		_, err := d.out.Write(piece)
		return err
	})
}

// each goes through the pieces of a set, which are all whole.
func (s *discSet) each(fn func(piece []byte) error) error {
	for b := s.pieces; len(b) > 0; {
		size := 3 + int(binary.BigEndian.Uint16(b[1:3]))
		if err := fn(b[:size]); err != nil {
			return err
		}
		b = b[size:]
	}
	return nil
}

// bringsNothing says the set has no colours and no picture in it, which one
// that shows nothing can have for the sets after it.
func (s *discSet) bringsNothing() bool {
	nothing := true
	s.each(func(piece []byte) error {
		nothing = nothing && piece[0] != discPalette && piece[0] != discPicture
		return nil
	})
	return nothing
}
