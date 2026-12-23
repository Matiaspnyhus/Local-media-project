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
//     it, or is of no use at all.
//   - Some sound comes first. Then what it sends begins with one piece that
//     holds all of the picture up to there. What belongs to the chunk it was
//     started for cannot be cut out of that. (It need not be sound of this
//     place. Whoever wrote the file may have kept the last bit back until
//     there was more, or until the very end.)
//   - It has sent nothing yet, but has read more, or converted more, than
//     the chunk it was started for can need. That is not waited with any
//     longer.
//
// Unless it is known where the sound is back, the quiet run that takes its
// place listens: it is told to say when there is sound (see listening), and
// once there is some, a run with the sound takes over again.

// A lull is a stretch without sound, in chunks: from the first of them up
// to, but not including, to. open says that nobody has seen it end there: it
// may go on. partly says that the sound stops in the first of them, which
// has some at its start.
type lull struct {
	from, to     int
	open, partly bool
}

// lull returns the stretch without sound that chunk n is in, or nil. One
// that nobody has seen end is taken to go on, up to the next place where a
// run has found some sound: a run there is quiet too, and listens.
func (s *session) lull(n int) *lull {
	var before *lull // the last one that begins no later
	for i, l := range s.lulls {
		if l.from <= n && (before == nil || l.from > before.from) {
			before = &s.lulls[i]
		}
	}
	if before == nil || n < before.to {
		return before
	}
	if !before.open || slices.ContainsFunc(s.loud, func(at int) bool { return at >= before.to && at <= n }) {
		return nil
	}
	return before
}

// hush notes a stretch without sound. Together with those that are known
// and touch it, it is one.
func (s *session) hush(l lull) {
	s.lulls = slices.DeleteFunc(s.lulls, func(o lull) bool {
		if o.to < l.from || o.from > l.to {
			return false
		}
		if o.from <= l.from {
			l.from, l.partly = o.from, o.partly || l.partly && o.from == l.from
		}
		if o.to > l.to {
			l.to, l.open = o.to, o.open
		}
		return true
	})
	s.lulls = append(s.lulls, l)
}

// sounds notes that there is sound at chunk n: no stretch without any goes
// on up to there.
func (s *session) sounds(n int) {
	for i := range s.lulls {
		if l := &s.lulls[i]; l.from <= n {
			l.to = min(l.to, n)
		}
	}
	s.lulls = slices.DeleteFunc(s.lulls, func(l lull) bool { return l.from >= l.to })
	if !slices.Contains(s.loud, n) {
		s.loud = append(s.loud, n)
	}
}

// silentFrom is what is known of a stretch without sound when a run has come
// upon it at chunk n and has not seen its end. The quiet run that comes next
// finds out about the rest, and also whether it is true: see back.
func silentFrom(n int) lull { return lull{from: n, to: n + 1, open: true} }

// dry notes that a run which was to send the sound has found a stretch
// without any, and has a quiet one take its place. The caller holds the lock.
func (m *Manager) dry(s *session, r *run, l lull) {
	if s.run == r && r.going() {
		s.hush(l)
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
// sound. So it is the chunk somebody waits for, if there is sound there, or
// else one near the start of the film, or else its middle, whichever is the
// first that is not known to be without. If they all are, the film is taken
// to have none. The caller holds the lock.
func (m *Manager) opening(s *session) int {
	at := 0
	if s.run != nil && s.run.silent {
		at = s.run.first // for the one more try that is due there: see next
	}
	at = m.wanted(s, at)
	if s.mute || s.lull(at) == nil {
		return at
	}
	start := 0
	if at > 0 && s.spec.Convert != nil && len(s.spec.Grid.Cuts) > 1 {
		// Nobody waits for what this run makes, only for its header. That
		// comes with the first piece of the picture, and before chunk 1 a
		// converted one has a very short one (see convertArgs).
		start = 1
	}
	for _, at := range []int{start, len(s.spec.Grid.Cuts) / 2} {
		if l := s.lull(at); l == nil || at >= l.to {
			return at
		}
	}
	s.mute = true
	s.note("mute", "no sound was found in "+filepath.Base(s.spec.Path)+": it is played without")
	return at
}

// A span is from when to when something in a fragment lasts, in
// milliseconds of the film.
type span struct{ from, to float64 }

// heldUp reports whether a run with the sound had to wait for it for so
// long that its first fragment is of no use: the picture in it goes on past
// where it should have ended. That is asked once for each run, with how much
// that fragment holds of the picture and of the sound; lead says that it is
// of the time before the chunk the run was started for, and is not kept (see
// slice). That chunk, and those up to the one in which the sound begins, are
// then for a quiet run to make.
func (m *Manager) heldUp(s *session, r *run, picture, sound span, lead bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cuts := s.spec.Grid.Cuts
	stray := sound.to <= picture.from // the last bit of what came before
	next := r.first                   // the cut it should have ended at
	if !lead {
		next++
	}
	most := next
	if s.spec.Convert == nil && (s.spec.Grid.From == "uniform" || !lead && !stray) {
		// In a film whose key frames could not be found they may be far
		// apart. And if all of the fragment is kept, a few chunks in one piece
		// are put up with: the sound that begins in it would be lost otherwise.
		most = min(next+4, len(cuts)-1)
	}
	long := next < len(cuts) && picture.to > float64(cuts[most])+spillMs
	switch {
	case long && stray:
		m.dry(s, r, silentFrom(r.first))
	case long && sound.from >= float64(cuts[next]):
		m.dry(s, r, lull{from: r.first, to: s.spec.Grid.index(sound.from) + 1})
	default:
		s.sounds(r.first)
		return false
	}
	return true
}

// spillMs is how much of the chunk a run was started for may be lost with
// what comes before it.
const spillMs = 1000

// back reports whether chunk seg is not for this quiet run to make, because
// there is sound in it. The caller holds the lock.
func (m *Manager) back(s *session, r *run, seg int) bool {
	if at := r.heard.Load(); r.until == 0 && at > 0 {
		switch {
		case at >= r.from+soundSlackMs:
			r.until = max(s.spec.Grid.index(float64(at))+1, seg)
			s.hush(lull{from: r.first, to: r.until})
		case s.patient && !r.guess:
			// There is sound here, and not even a run that was given all the
			// time and memory there is to give could send it. It is left out
			// from here on: the film is not to go back and forth for ever.
			r.until = len(s.spec.Grid.Cuts)
			s.hush(lull{from: r.first, to: r.until})
		default:
			// There was sound at this place all along. If that had been found
			// not to be so, it is only stored far behind the picture that goes
			// with it, or cannot be converted; or the disk failed for a moment,
			// and ffmpeg took that for the end of the film. From now on a run
			// with the sound is given more time; and what was found by those
			// that were not is to be found out again.
			if !r.guess {
				s.patient = true
				s.lulls = slices.DeleteFunc(s.lulls, func(l lull) bool { return l.open })
			}
			r.until = seg
			s.sounds(r.first)
		}
	}
	if r.until == 0 || seg < r.until {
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
// so does the index of a long film.
//
// A converted picture takes up next to none by the time it waits to be sent,
// but time: there it is so many milliseconds of film that are made beyond
// the chunk. The first of it is sent when the picture has got to where the
// chunk begins, if there is any sound, so that soundLateMs is about four
// seconds later. Later on it is soundGoneMs. ffmpeg goes on without the sound
// of its own accord when it is ten seconds behind, and nothing is lost by it;
// but not beside a sound track that lasts as long as the picture (see
// convertArgs), and that may pause for minutes. When the sound is known to be
// late (see back), it is soundNeverMs.
const (
	highestRate  = 25 << 20 // bytes of film a second
	soundLateMs  = 1000
	soundGoneMs  = 12_000
	soundNeverMs = 60_000
)

// unheard ends a run with the sound that waits for sound which does not
// come: there is none here, or none for a long while. The caller holds the
// lock.
func (w *watcher) unheard(memory int64) {
	m, s, r := w.m, w.s, w.r
	cuts := s.spec.Grid.Cuts
	begun := r.took.Load() > 0
	if !r.sound || r.held || begun && w.at.Sub(w.sent) < time.Second {
		return
	}
	late := int64(soundLateMs)
	if begun {
		late = soundGoneMs
	}
	most := m.Memory/4 + int64(highestRate*(s.spec.Grid.seconds(r.first)+s.spec.Grid.longest()))
	if s.patient {
		late, most = soundNeverMs, m.Memory
	}
	most = min(most, m.Memory)
	switch {
	case s.spec.Convert != nil:
		if r.next+1 >= len(cuts) || w.made <= cuts[r.next+1]+late {
			return
		}
	case begun:
		return
	case r.stuck.Load() || memory > most:
	case memory > most/3 && w.at.Sub(r.began) > 15*time.Second:
		// A slow disk: it would take longer than anybody waits to get there.
	default:
		return
	}
	l := silentFrom(r.next)
	l.partly = begun
	m.dry(s, r, l)
	at := cuts[r.next] / 1000
	s.note("unheard", fmt.Sprintf("no sound came of %s from %d:%02d:%02d on: the picture is sent without it until some does", filepath.Base(s.spec.Path), at/3600, at/60%60, at%60))
}
