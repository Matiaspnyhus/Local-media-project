package hls

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Stretches of a film that have no sound.
//
// In many films the sound ends a little before the picture does, in some
// long before; and a film put together from several may have a stretch
// without any in its middle, or at its start. ffmpeg, told to send picture
// and sound and started at such a place, sends nothing before it has the
// first piece of both. It reads on, and keeps all it reads in memory, until
// the sound is back or the film is over. So there a viewer is given the
// picture alone, by a run that leaves the sound out (a quiet one).
//
// Nobody can say beforehand where these stretches are. They are found by
// what a run with the sound does that is started in one:
//
//   - It gets to the end of the film. Then what it sends has no sound in
//     it, or is of no use at all: there is no sound from here on.
//   - The sound comes back first. Then what it sends begins with one piece
//     that holds all of the picture up to there. What belongs to the chunk it
//     was started for cannot be cut out of that.
//   - It has sent nothing yet, but has read more, or converted more, than
//     the chunk it was started for can need. That is not waited with any
//     longer. The quiet run that takes its place listens: it is told to say
//     when there is sound (see listening), and once there is some, a run with
//     the sound takes over again.

// A lull is a stretch without sound, in chunks: from the first of them up
// to, but not including, to. open says that it may well go on after that:
// nobody has seen it end.
type lull struct {
	from, to int
	open     bool
}

// lull returns the stretch without sound that chunk n is known to be in, or
// nil.
func (s *session) lull(n int) *lull {
	for i, l := range s.lulls {
		if n >= l.from && n < l.to {
			return &s.lulls[i]
		}
	}
	return nil
}

// hush notes a stretch without sound. It may be more of one that is known.
func (s *session) hush(l lull) {
	for i := range s.lulls {
		if o := &s.lulls[i]; l.from >= o.from && l.from <= o.to {
			if l.to >= o.to {
				o.to, o.open = l.to, l.open
			}
			return
		}
	}
	s.lulls = append(s.lulls, l)
}

// dry notes that a run which was to send the sound has found none, from its
// first chunk up to chunk to, and has a quiet one take its place. The
// caller holds the lock.
func (m *Manager) dry(s *session, r *run, to int, open bool) {
	if s.run == r && r.going() {
		s.hush(lull{r.first, to, open})
		m.relieve(s, r)
	}
}

// relieve ends a run from which another is to take over: one without the
// sound where there is none, one with it where it is back. Whoever waits may
// have that one started, even if they have had one started before. The
// caller holds the lock.
func (m *Manager) relieve(s *session, r *run) {
	r.kill()
	for a := range s.asks {
		a.run, a.again = nil, false
	}
}

// opening returns the chunk to start a run at that is wanted for its
// header. A quiet run will not do: its header says that the film has no
// sound. So it is the chunk somebody waits for, or else the start of the
// film, or else its middle, whichever is the first that is not known to be
// without sound. If they all are, the film is taken to have none. The
// caller holds the lock.
func (m *Manager) opening(s *session) int {
	at := 0
	if s.run != nil && s.run.silent {
		at = s.run.first // for the one more try that is due there: see next
	}
	at = m.wanted(s, at)
	if s.mute {
		return at
	}
	for _, at := range []int{at, 0, len(s.spec.Grid.Cuts) / 2} {
		if s.lull(at) == nil {
			return at
		}
	}
	s.mute = true
	s.note("mute", "no sound was found in "+filepath.Base(s.spec.Path)+": it is played without")
	return at
}

// heldUp reports whether a run with the sound had to wait for it for so
// long that its first fragment is of no use: it goes on past the cut before
// chunk next, and the sound begins only after that. The chunks up to the one
// it begins in are then for a quiet run to make. (A run with the sound
// started at that one would wait for it as well.)
func (m *Manager) heldUp(s *session, r *run, next int, begins float64) bool {
	grid := s.spec.Grid
	if next >= len(grid.Cuts) || begins < float64(grid.Cuts[next]) {
		return false
	}
	m.locked(func() { m.dry(s, r, grid.index(begins)+1, false) })
	return true
}

// back reports whether chunk seg is no longer for this quiet run to make,
// because the sound is back.
func (m *Manager) back(s *session, r *run, seg int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := r.heard.Load()
	switch {
	case r.until == 0 && at == 0:
		return false
	case r.until == 0 && at < r.from+soundSlackMs:
		// There was sound at this place all along. It is only stored far
		// behind the picture that goes with it, or cannot be converted. A run
		// with the sound is given all the time and memory there is to give;
		// and if that does not help, it is left out for good.
		s.lulls = slices.DeleteFunc(s.lulls, func(l lull) bool { return r.first >= l.from && r.first < l.to })
		s.patient, r.until = true, seg
	case r.until == 0:
		r.until = max(s.spec.Grid.index(float64(at))+1, seg)
		s.hush(lull{r.first, r.until, false})
	}
	if seg < r.until {
		return false
	}
	if s.run == r {
		m.relieve(s, r)
	}
	return true
}

// soundSlackMs is how much later than the picture the sound may begin and
// still be taken to have been there all along: a few times the length of the
// pieces it is stored in.
const soundSlackMs = 200

// listening adds to the command line of a quiet run that ffmpeg is to say,
// on its error output, when there is sound in the film. It copies the sound
// into a list with one line for each piece, "0, 60006, 60006, 34, 418,
// 0x532bc638", in which the second number is when it is heard, counted in
// ticks. "#tb 0: 1/1000" says before that how long a tick is.
func listening(a []string, track int) []string {
	return append(a, "-map", "0:a:"+strconv.Itoa(track), "-c:a", "copy", "-flush_packets", "1", "-f", "framecrc", "pipe:2")
}

// hear takes in a line of that list. heard is then when in the film, in
// milliseconds, there is sound for the first time since the chunk the run
// was started for.
func (r *run) hear(line string) bool {
	if tick, ok := strings.CutPrefix(line, "#tb 0: "); ok {
		fmt.Sscanf(tick, "%d/%d", &r.tick[0], &r.tick[1])
		return true
	}
	fields := strings.Split(line, ",")
	if len(fields) < 5 || fields[0] != "0" || r.tick[1] == 0 {
		return strings.HasPrefix(line, "#")
	}
	if at, err := strconv.ParseInt(strings.TrimSpace(fields[2]), 10, 64); err == nil {
		if ms := at * 1000 * r.tick[0] / r.tick[1]; ms >= r.from && r.heard.Load() == 0 {
			r.heard.Store(ms)
		}
	}
	return true
}

// Until a run has sent something, it is given as much of the PC's memory as
// the chunk it was started for may take up in a film of the highest bit
// rate there is, and a generous piece more: ffmpeg itself takes up some, and
// so does the index of a long film. A converted picture takes up next to
// none by the time it waits to be sent, but time; there it is so many
// seconds of film that are made beyond the chunk.
const (
	highestRate  = 25 << 20 // bytes of film a second
	soundLateMs  = 10_000
	soundNeverMs = 60_000 // when it is known to be late: see back
)

// unheard ends a run with the sound that waits for sound which does not
// come: there is none here, or none for a long while. memory is what it
// takes up of the PC's (0 if that is not known), made how far it has
// converted the picture, and since how long ago it was started. The caller
// holds the lock.
func (m *Manager) unheard(s *session, r *run, memory, made int64, since time.Duration) {
	if !r.sound || r.took.Load() > 0 {
		return
	}
	cuts := s.spec.Grid.Cuts
	most, late := m.Memory/4, int64(soundLateMs)
	most += int64(highestRate * (s.spec.Grid.seconds(r.first) + s.spec.Grid.longest()))
	if s.patient {
		most, late = m.Memory, soundNeverMs
	}
	most = min(most, m.Memory)
	switch {
	case r.stuck.Load():
	case s.spec.Convert != nil && r.first+1 < len(cuts) && made > cuts[r.first+1]+late:
	case s.spec.Convert == nil && memory > most:
	case s.spec.Convert == nil && memory > most/3 && since > 15*time.Second:
		// A slow disk: it would take longer than anybody waits to get there.
	default:
		return
	}
	if s.patient {
		m.dry(s, r, len(cuts), false)
	} else {
		m.dry(s, r, r.first+1, true)
	}
	at := cuts[r.first] / 1000
	s.note("unheard", fmt.Sprintf("no sound came of %s from %d:%02d:%02d on: the picture is sent without it until some does", filepath.Base(s.spec.Path), at/3600, at/60%60, at%60))
}
