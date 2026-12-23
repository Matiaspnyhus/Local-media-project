package subs

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

// ffmpeg does one thing for this package: it copies each track out of the
// film, caption by caption, as the film holds it. What is in the captions is
// dealt with here, in Go.
//
// It could also write most of the files this package is after, and once did.
// But it does that work strictly, and for a whole track, or a whole film, at
// a time:
//
//   - It takes text to be in today's encoding (UTF-8) and drops, with no more
//     than a remark, each caption that is not; when too many are not it gives
//     up on the whole film.
//   - It writes a disc's picture track only as far as the first caption that
//     is not whole, and then gives up on the whole film too.
//   - It writes a styled track in whatever encoding the film has it, and will
//     afterwards not draw with such a file at all: one line in an old
//     encoding, and no picture comes out. And it puts the lines of a script
//     in order in a way whose cost grows with the square of their number: a
//     script of 80,000 lines that are not in order of time, as heavily
//     decorated ones are, took it 40 seconds instead of one.
//
// So a caption that is damaged, or in an old encoding, is met here, one at a
// time, where it can be repaired or left out by itself and counted. It also
// means that both converters this program is used with give the same files.
//
// A copy is a small Matroska file. The one kind of track Matroska does not
// take is the text track of MP4 files; that is copied out as two plain
// files (see readRaw).

// caption is one caption as the film holds it.
type caption struct {
	// startMs is when it is shown, and lengthMs for how long: 0 if the film
	// does not say.
	startMs, lengthMs int64
	// data is the caption itself: words, or a description of a picture. It
	// is good only until the next caption is read.
	data []byte
	// at is where in the copy data begins.
	at int64
}

// facts is what is known about a track's file once it has been written, or
// looked at.
type facts struct {
	PictureFacts
	size int64
	// lost is how many of the track's captions are not in the file because
	// they were not whole.
	lost int
}

// errNotUsable means a track is not what it calls itself, or holds more than
// any such track does.
var errNotUsable = errors.New("this is not a track of the kind it says it is")

// readCopy reads a Matroska file that holds one subtitle track, as ffmpeg
// copies one out: its captions in groups ("clusters"), each caption with its
// time, counted from its cluster's, and how long it stays. take is given
// each of them in the order they are stored. An error from take ends the
// reading.
//
// The file must be whole: ffmpeg fills in how long it is as the last thing
// it does, so a file without that, or with another length, was never
// finished.
func readCopy(r io.ReaderAt, length int64, take func(caption) error) (mksAbout, error) {
	about := mksAbout{scale: 1000000}
	id, size, data, err := ebmlHeader(r, 0)
	if err != nil || id != idEBML || size == unknownSize {
		return about, errNotWhole
	}
	id, size, data, err = ebmlHeader(r, data+size)
	if err != nil || id != idSegment || size == unknownSize || size != length-data {
		return about, errNotWhole
	}
	for off := data; off < length; {
		id, size, body, err := ebmlHeader(r, off)
		if err != nil || size == unknownSize || size > length-body {
			return about, errNotWhole
		}
		off = body + size
		if id != idInfo && id != idTracks && id != idCluster {
			continue
		}
		b := make([]byte, size)
		if _, err := r.ReadAt(b, body); err != nil {
			return about, errNotWhole
		}
		if id != idCluster {
			about.read(b)
			continue
		}
		if err := readCluster(b, body, about.scale, take); err != nil {
			return about, err
		}
	}
	return about, nil
}

// readCluster passes on the captions of one cluster, whose content is b and
// lies at base in the file.
func readCluster(b []byte, base, scale int64, take func(caption) error) error {
	var clusterTime int64
	var failed error
	whole := true
	ms := func(ticks int64) int64 { return ticks * scale / 1000000 }
	// give takes a caption's block apart and passes the caption on. The
	// block lies at from in the cluster.
	give := func(block []byte, from, lengthTicks int64) {
		rel, words, ok := blockParts(block)
		if !ok {
			whole = false
			return
		}
		at := base + from + int64(len(block)-len(words))
		failed = take(caption{startMs: ms(clusterTime + rel), lengthMs: ms(lengthTicks), data: words, at: at})
	}
	inOrder := ebmlChildrenAt(b, func(id uint32, v []byte, at int64) {
		if failed != nil || !whole {
			return
		}
		switch id {
		case idClusterTime:
			clusterTime = int64(ebmlUint(v))
		case idSimpleBlock:
			// A caption that does not say how long it stays.
			give(v, at, 0)
		case idBlockGroup:
			// One that does is wrapped in a group, with the length beside it.
			var block []byte
			var blockAt, ticks int64
			if !ebmlChildrenAt(v, func(id uint32, v []byte, inner int64) {
				switch id {
				case idBlock:
					block, blockAt = v, at+inner
				case idBlockLength:
					ticks = int64(ebmlUint(v))
				}
			}) || block == nil {
				whole = false
				return
			}
			give(block, blockAt, ticks)
		}
	})
	switch {
	case failed != nil:
		return failed
	case !whole || !inOrder:
		return errNotWhole
	}
	return nil
}

// readRaw reads the captions of a track that was copied out as two plain
// files, which is what is done with the text tracks of MP4 files. raw holds
// the captions one after the other with nothing between them. list has a
// line for each, with when it is shown, for how long and how many bytes it
// takes (and before those a few lines about the track, among them how long a
// tick of its clock is). take is given each caption in turn; one whose time
// the list does not give has a negative one.
//
// If the two do not agree on how much there is, or the list stops in the
// middle of a line, one of them was cut short.
func readRaw(raw io.Reader, rawSize int64, list io.Reader, take func(caption) error) error {
	in := bufio.NewReader(list)
	num, den := int64(1), int64(1000)
	var at int64
	for {
		line, err := in.ReadString('\n')
		if err == io.EOF && line == "" {
			break
		}
		if err != nil {
			return errNotWhole
		}
		if about, ok := strings.CutPrefix(line, "#tb 0:"); ok {
			a, b, _ := strings.Cut(strings.TrimSpace(about), "/")
			n, err1 := strconv.ParseInt(a, 10, 64)
			d, err2 := strconv.ParseInt(b, 10, 64)
			if err1 != nil || err2 != nil || n <= 0 || d <= 0 {
				return errNotWhole
			}
			num, den = n, d
			continue
		}
		if line[0] == '#' {
			continue
		}
		// Which track, when it is decoded, when it is shown, how long, how
		// many bytes, and a checksum.
		fields := strings.Split(line, ",")
		if len(fields) < 6 {
			return errNotWhole
		}
		field := func(i int) (int64, error) { return strconv.ParseInt(strings.TrimSpace(fields[i]), 10, 64) }
		ms := func(ticks int64) int64 { return int64(float64(ticks)*float64(num)*1000/float64(den) + 0.5) }
		size, err := field(4)
		if err != nil || size < 0 || size > rawSize-at {
			return errNotWhole
		}
		c := caption{startMs: -1, at: at, data: make([]byte, size)}
		if _, err := io.ReadFull(raw, c.data); err != nil {
			return errNotWhole
		}
		at += size
		if ticks, err := field(2); err == nil && ticks >= 0 {
			c.startMs = ms(ticks)
		}
		if ticks, err := field(3); err == nil && ticks > 0 {
			c.lengthMs = ms(ticks)
		}
		if err := take(c); err != nil {
			return err
		}
	}
	if at != rawSize {
		return errNotWhole
	}
	return nil
}

// fileMaker writes one of the package's files. The file is made sure to be
// on the disk and not just on its way there before it counts as written, so
// that a full disk is found out now.
type fileMaker struct {
	*bufio.Writer
	file *os.File
}

func makeFile(path string) (*fileMaker, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	return &fileMaker{Writer: bufio.NewWriterSize(f, 256<<10), file: f}, nil
}

// finish ends the file and returns its size. With an error given, or if
// anything went wrong on the way, the file is closed and that is returned.
func (m *fileMaker) finish(err error) (int64, error) {
	if err == nil {
		err = m.Flush()
	}
	if err == nil {
		err = m.file.Sync()
	}
	var size int64
	if err == nil {
		var st os.FileInfo
		if st, err = m.file.Stat(); err == nil {
			size = st.Size()
		}
	}
	if cerr := m.file.Close(); err == nil {
		err = cerr
	}
	return size, err
}

// openCopy opens a file for one of the readers here and says how long it is.
func openCopy(path string) (*os.File, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}
