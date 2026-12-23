package hls

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Trouble is why a film cannot go on, for two readers. Say is for the
// viewer: what happened and what to do next, in plain words, with the
// film's name and never a folder. Error is for the log and for whoever
// looks into it; it names no folder either.
type Trouble struct {
	Say string
	Err error
}

func (t *Trouble) Error() string { return t.Err.Error() }
func (t *Trouble) Unwrap() error { return t.Err }

// errBrokeOff means that what the converter sent ended in the middle of a
// chunk: it died, or was ended by something else on the PC.
var errBrokeOff = errors.New("what the converter sent broke off in the middle of a chunk")

// errEnded means that something else on the PC ended the converter before
// anything of a chunk had come.
var errEnded = errors.New("something else on the PC ended it")

// errUnread means that the converter could not read on in the film.
var errUnread = errors.New("the film could not be read any further")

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

// wantsRoom reports whether a run was ended because a chunk could not be put
// on the disk.
func (t *Trouble) wantsRoom() bool {
	var lost *notWritten
	return errors.As(t.Err, &lost)
}

// unwritten makes a notWritten of what the system said.
func unwritten(what string, err error) error { return &notWritten{what, reason(err)} }

// reason is what the system said was wrong with a file, without the file it
// said it about: where on this PC the chunks are kept, or the program is,
// is nobody's business, and the chunks' folder has the session's token for
// a name.
func reason(err error) error {
	var path *os.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		return path.Err
	case errors.As(err, &link):
		return link.Err
	}
	return err
}

// title is what a film is called when its viewer is told about it. This
// package knows only the name of its file.
func (spec Spec) title() string {
	name := filepath.Base(spec.Path)
	return `"` + strings.TrimSuffix(name, filepath.Ext(name)) + `"`
}

// trouble makes a Trouble of why a run of this film ended before its time.
// ended says how ffmpeg itself ended, and said what it had to say; each is
// "" when there is nothing.
func (spec Spec) trouble(why error, ended, said string) *Trouble {
	film := spec.title()
	t := &Trouble{}
	var lost *notWritten
	switch {
	case errors.As(why, &lost) && diskFull(lost.err):
		t.Say = "The PC cannot go on with " + film + " because its disk is full. Make some room on that disk, then press play again."
	case errors.As(why, &lost):
		t.Say = "The PC cannot go on with " + film + ": what it prepared could not be saved on its disk. Restart Local Media on the PC, then press play again."
	case errors.Is(why, ErrLeftLattice), errors.Is(why, errOddOutput):
		t.Say = "The PC cannot convert " + film + " properly at this point. Skip ahead a little, or press play again."
	default:
		t.Say = "The PC could not prepare " + film + " from this point on. The file may be damaged here, or the disk it is on is not connected. Skip ahead a little, or press play again."
	}
	rest := ""
	for _, more := range []string{ended, said} {
		if more != "" {
			rest += ": " + more
		}
	}
	if why == nil {
		t.Err = errors.New("the converter stopped" + rest)
	} else {
		t.Err = fmt.Errorf("the converter stopped: %w%s", why, rest)
	}
	return t
}

// notStarted is the Trouble when ffmpeg could not even be started.
func (spec Spec) notStarted(why error) *Trouble {
	var lost *notWritten
	if errors.As(why, &lost) {
		return spec.trouble(why, "", "")
	}
	return &Trouble{
		Say: "The PC could not start the converter that " + spec.title() + " needs on this device. A virus scanner may have removed it. Install Local Media again on the PC, then press play again.",
		Err: fmt.Errorf("the converter could not be started: %w", why),
	}
}

// nothingCame is the Trouble when the converter did nothing at all for so
// long that it was given up. again says that it was the one more try.
func (spec Spec) nothingCame(silence time.Duration, again bool) *Trouble {
	return &Trouble{
		Say: "Nothing is coming from the disk that " + spec.title() + " is on. It may be asleep, very busy or not connected. Check that disk, then press play again.",
		Err: fmt.Errorf("%s did nothing at all for %v while somebody waited for it", spec.converter(again), silence),
	}
}

// nothingCameOfIt is the Trouble when it was at work for so long, and had
// nothing to show for it.
func (spec Spec) nothingCameOfIt(silence time.Duration, again bool) *Trouble {
	return &Trouble{
		Say: "The PC has been working on " + spec.title() + " for a while, and nothing has come of it. The file may be damaged at this point. Skip ahead a little, or press play again.",
		Err: fmt.Errorf("%s was at work for %v while somebody waited for it, and sent nothing", spec.converter(again), silence),
	}
}

// notTaken is the Trouble when the converter has sent something, and the
// disk it is to be put on does not take it.
func (spec Spec) notTaken(silence time.Duration) *Trouble {
	return &Trouble{
		Say: "The PC cannot go on with " + spec.title() + ": its own disk does not take what it prepared. That disk may be very busy or failing. Restart the PC, then press play again.",
		Err: fmt.Errorf("the disk for what the converter of %s sent did not answer for %v", filepath.Base(spec.Path), silence),
	}
}

// ended is the Trouble when something else on the PC has ended the converter.
func (spec Spec) ended(how string) *Trouble {
	return &Trouble{
		Say: "Something on the PC stopped the converter while it was preparing " + spec.title() + ". That may have been a virus scanner, or the PC may be short of memory. Close what you do not need there, then press play again.",
		Err: fmt.Errorf("the converter stopped: %w: %s", errEnded, how),
	}
}

// converter is what the log calls the converter of this film.
func (spec Spec) converter(again bool) string {
	name := "the converter of " + filepath.Base(spec.Path)
	if again {
		name += ", started once more,"
	}
	return name
}

// tooSlow is the Trouble when the converter gets on, but not fast enough
// for whoever waits.
func (spec Spec) tooSlow(waited time.Duration) *Trouble {
	return &Trouble{
		Say: "The PC needs too long to prepare this part of " + spec.title() + ". It may be busy with something else, or the disk the film is on may be slow. Give it a moment, then press play again.",
		Err: fmt.Errorf("%s did not get a part done within %v", spec.converter(false), waited),
	}
}

// tooMuch is the Trouble when the converter has filled as much of the PC's
// memory as it may, and sent nothing.
func (spec Spec) tooMuch(memory int64) *Trouble {
	return &Trouble{
		Say: "The PC cannot go on with " + spec.title() + " from this point: it would have to hold too much of it in its memory at once. Skip ahead a little, or press play again.",
		Err: fmt.Errorf("%s took up %d MB of memory and sent nothing", spec.converter(false), memory>>20),
	}
}

// lost is the Trouble when the chunks are gone from the disk as soon as
// they are made.
func (spec Spec) lost() *Trouble {
	return &Trouble{
		Say: "What the PC prepares of " + spec.title() + " is removed from its disk as soon as it is made. A cleaning program or a virus scanner may be doing that. Close it, then press play again.",
		Err: errors.New("the converter's files are removed from the disk as fast as it makes them"),
	}
}

// passing is what differs from one time to the next in what is the same
// trouble: where in memory the part of ffmpeg is that has something to say
// ("[h264 @ 0x55d0a1b2c3d4]", on Windows without the 0x), and which chunk it
// was about.
var passing = regexp.MustCompile(` @ (0x)?[0-9a-fA-F]+|\bchunk \d+`)

// news has the log told of an error, if it is a trouble. The caller holds
// the lock.
func (s *session) news(err error) {
	var t *Trouble
	if errors.As(err, &t) {
		s.note(passing.ReplaceAllString(t.Error(), ""), t.Error())
	}
}

// note keeps a line for the log, unless there has been the same about this
// film before: a player that gets no answer asks again, and again. what says
// which lines are the same. The caller holds the lock, and sees to it that
// the line is written (see flush).
func (s *session) note(what, line string) {
	if s.said[what] {
		return
	}
	if s.said == nil {
		s.said = map[string]bool{}
	}
	s.said[what] = true
	s.notes = append(s.notes, line)
}

// flush writes what a session has for the log. The caller holds the lock;
// it is let go of meanwhile, if there is anything to write.
func (m *Manager) flush(s *session) {
	for len(s.notes) > 0 {
		notes := s.notes
		s.notes = nil
		m.unlocked(func() {
			for _, line := range notes {
				m.Log("%s", line)
			}
		})
	}
}
