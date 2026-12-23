package hls

import (
	"time"
)

// Every converter is looked after for as long as it is there. It is ended
// here when it has fallen silent while somebody waits for it, and its output
// is closed here when that does not end with it.

// lookEvery is how often a converter is looked after.
const lookEvery = 100 * time.Millisecond

// napping is how much time has to pass between two looks for this program
// itself to have been stopped meanwhile: the PC was asleep, or had no time
// for it. Nothing can be said about a converter then, which was stopped too.
const napping = 5 * time.Second

// watcher is what is known about one run from look to look.
type watcher struct {
	m    *Manager
	s    *session
	r    *run
	took int64     // how much of the output had been taken at the last look
	over time.Time // since when nothing more is to be expected of the output, and it has not ended
	at   time.Time // the last look, by the manager's clock
	// got is when there was last a sign that the converter gets on: it sent
	// something, or said how far it is, or read on in the film. alive is
	// when there was last any sign of life at all, which may also be that
	// it is at work, and was is what it had used of the PC then.
	got, alive time.Time
	was        usage
	read, made int64
	asked      time.Time // when the system was last asked what it uses
}

func (m *Manager) watch(s *session, r *run) {
	w := watcher{m: m, s: s, r: r}
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.exited:
			return
		case <-tick.C:
			w.ending()
			w.silence()
			w.took = r.took.Load()
		}
	}
}

// ending closes the output of a converter that has been told to end, or is
// gone, if it does not end by itself. (What has been sent before a converter
// left is still taken, however long that is waited with.)
func (w *watcher) ending() {
	told := !w.r.wanted()
	switch {
	case !told && !w.r.isGone(), !told && (!w.r.waits.Load() || w.r.took.Load() != w.took):
		w.over = time.Time{}
	case w.over.IsZero():
		w.over = time.Now()
	case time.Since(w.over) >= parting:
		w.r.close()
	}
}

// silence ends a converter that sends nothing while somebody waits for what
// it is to send. What counts as silence is chosen with care, because ending
// one that only needs its time makes everything worse:
//
//   - A disk that was asleep takes up to half a minute to answer. Until then
//     ffmpeg does nothing at all. It is given Silence, and is then started
//     again, which by itself does not wake the disk any sooner, but finds it
//     awake.
//   - A slow PC may need a minute for a few seconds of a film in 4K. But it
//     is at work meanwhile, and so it is while it goes through a stretch in
//     which the picture stands still. As long as it reads on in the film, or
//     says that it has made another picture, it gets on; and if all that can
//     be seen is that it keeps the processor busy, it is given three times
//     as long.
//   - When it is held back here because it is far enough ahead (see hold),
//     it is not its fault that nothing comes.
func (w *watcher) silence() {
	m, s, r := w.m, w.s, w.r
	if !r.going() || r.isGone() {
		return
	}
	var now usage
	known := false
	if r.waits.Load() && time.Since(w.asked) >= usageEvery {
		var err error
		now, err = used(r.cmd.Process.Pid)
		known, w.asked = err == nil, time.Now()
		if err != nil {
			now, known = w.was, true
			now.processor += time.Second // nobody can say that it is not at work
		}
	}
	took, made := r.took.Load(), r.made.Load()

	m.mu.Lock()
	defer m.mu.Unlock()
	at := m.clock()
	if took != w.took || made != w.made || r.held || w.at.IsZero() || at.Sub(w.at) > napping {
		w.got, w.alive = at, at
	}
	w.at, w.made = at, made
	if known {
		if now.read != w.read {
			w.got, w.alive = at, at
		}
		if now.processor-w.was.processor >= 100*time.Millisecond || max(now.memory-w.was.memory, w.was.memory-now.memory) >= 8<<20 {
			w.alive = at
		}
		if w.alive.Equal(at) {
			w.was = now
		}
		w.read = now.read
	}
	r.looks++
	if !m.awaited(s, r) {
		return
	}
	idle, busy := at.Sub(w.alive), at.Sub(w.got)
	if idle < m.Silence && busy < 3*m.Silence {
		return
	}
	r.silent, r.told = true, at
	r.why = s.spec.nothingCame(m.Silence)
	if idle < m.Silence {
		r.why = s.spec.nothingCameOfIt(3 * m.Silence)
	}
	r.kill()
	if s.news(r.why) {
		why := r.why
		m.unlocked(func() { m.Log("%s", why) })
	}
}

// awaited reports whether somebody is waiting for what a run is to send.
// The caller holds the lock.
func (m *Manager) awaited(s *session, r *run) bool {
	if s.run != r {
		return false
	}
	for a := range s.asks {
		if a.live() && s.holder(a.n) == nil && (a.n >= 0 || s.header == nil) {
			return true
		}
	}
	return false
}
