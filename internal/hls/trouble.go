package hls

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Trouble is why a film cannot go on, for two readers. Say is for the
// viewer: what happened and what to do next, in plain words, with the
// film's name and never a folder. Error is for the log and for whoever
// looks into it; it names no folder either.
type Trouble struct {
	Say string
	err error
}

func (t *Trouble) Error() string { return t.err.Error() }
func (t *Trouble) Unwrap() error { return t.err }

// errBrokeOff means that what the converter sent ended in the middle of a
// chunk: it died, or was ended by something else on the PC.
var errBrokeOff = errors.New("what the converter sent broke off in the middle of a chunk")

// errOddOutput means that what the converter sent is not what it is told to
// send.
var errOddOutput = errors.New("the converter's output is not in the expected form")

// notWritten is why a run is ended whose chunk could not be put on the disk.
type notWritten struct {
	what string // the chunk, or whatever else it was
	err  error
}

func (e *notWritten) Error() string { return e.what + " could not be written: " + e.err.Error() }
func (e *notWritten) Unwrap() error { return e.err }

// unwritten makes a notWritten of what the system said, without the file it
// said it about: where on this PC the chunks are kept is nobody's business,
// and the folder has the session's token for a name.
func unwritten(what string, err error) error {
	var path *os.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		err = path.Err
	case errors.As(err, &link):
		err = link.Err
	}
	return &notWritten{what, err}
}

// title is what a film is called when its viewer is told about it. This
// package knows only the name of its file.
func (spec Spec) title() string {
	name := filepath.Base(spec.Path)
	return `"` + strings.TrimSuffix(name, filepath.Ext(name)) + `"`
}

// trouble makes a Trouble of why a run of this film ended before its time.
// ended says how ffmpeg itself ended and said what it had to say, both ""
// when there is nothing.
func (spec Spec) trouble(why error, ended, said string) *Trouble {
	var lost *notWritten
	t := &Trouble{}
	switch {
	case errors.As(why, &lost) && diskFull(lost.err):
		t.Say = "The PC cannot go on with " + spec.title() + ", because its disk is full. Make some room on that disk, then press play again."
	case errors.As(why, &lost):
		t.Say = "The PC cannot go on with " + spec.title() + ": what it prepared could not be saved on its disk. Restart Local Media on the PC, then press play again."
	case errors.Is(why, ErrLeftLattice), errors.Is(why, errOddOutput):
		t.Say = "The PC cannot convert " + spec.title() + " properly at this point. Skip ahead a little, or press play again."
	default:
		t.Say = "The PC could not prepare " + spec.title() + " from this point on. Its file may be damaged here, or the disk it is on is not connected. Skip ahead a little, or press play again."
	}
	text := "the converter stopped"
	for _, more := range []string{ended, said} {
		if more != "" {
			text += ": " + more
		}
	}
	if why != nil {
		// %w, so that whoever asks can still tell what it was.
		t.err = fmt.Errorf("the converter stopped: %w%s", why, strings.TrimPrefix(text, "the converter stopped"))
	} else {
		t.err = errors.New(text)
	}
	return t
}

// inMemory is how ffmpeg names a part of itself that has something to say:
// by where it is in memory, which differs from run to run.
var inMemory = regexp.MustCompile(`0x[0-9a-f]+`)

// news reports whether a trouble is one this session has not had before, so
// that the log says it once however often it happens: a player that gets no
// answer asks again, and again. The caller holds the lock.
func (s *session) news(t *Trouble) bool {
	text := inMemory.ReplaceAllString(t.Error(), "")
	if s.said[text] {
		return false
	}
	if s.said == nil {
		s.said = map[string]bool{}
	}
	s.said[text] = true
	return true
}
