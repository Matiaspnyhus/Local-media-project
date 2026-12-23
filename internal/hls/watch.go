package hls

import (
	"time"
)

// Every converter is looked after for as long as it is there. It is ended
// here when it has fallen silent while somebody waits for it, when it waits
// for sound that does not come (see watcher.unheard), and before it fills
// the PC's memory. And its output is closed here when that does not end with
// it.

// napping is how much time has to pass between two looks for this program
// itself to have been stopped meanwhile: the PC was asleep, or had no time
// for it. Nothing can be said about a converter then, which was stopped too.
const napping = 5 * time.Second

// watcher is what is known about one run from look to look.
type watcher struct {
	m    *Manager
	s    *session
	r    *run
	took int64     // how much of the output had been taken when it was last looked at
	over time.Time // since when nothing more is to be expected of the output, and it has not ended
	at   time.Time // the last look, by the manager's clock
	// sent is when it last sent something, or was not asked to. got is when
	// there was last a sign that it gets on: that, or it said how far it is,
	// or read on in the film. alive is when there was last any sign of life at
	// all, which may also be that it is at work, and was is what it had used
	// of the PC then.
	sent, got, alive time.Time
	was              usage
	read, made       int64
	// least is the memory it took up when it had last sent something, and 0
	// if it has not sent anything yet. More says that it has sent something
	// since the system last said what it takes up: that cannot be asked at
	// every look, and what it says next is the new least.
	least int64
	more  bool
	asked time.Time // when the system was last asked what it uses
}

func (m *Manager) watch(s *session, r *run) {
	w := watcher{m: m, s: s, r: r}
	tick := time.NewTicker(m.lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.exited:
			return
		case <-tick.C:
			w.ending()
			w.took = w.look()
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
	case time.Since(w.over) >= w.r.grace.parting:
		w.r.close()
	}
}

// look finds out what a converter has done since the last look, and ends it
// if it has to be ended. It returns how much of the output had been taken
// when it looked: what comes after that is for the next look to find.
func (w *watcher) look() (took int64) {
	m, s, r := w.m, w.s, w.r
	if !r.going() || r.isGone() {
		return r.took.Load()
	}
	var now usage
	known, waits := false, r.waits.Load()
	if waits && time.Since(w.asked) >= usageEvery {
		var err error
		if now, err = used(r.cmd.Process.Pid); err != nil {
			now = w.was
			now.processor += time.Second // nobody can say that it is not at work
		}
		known, w.asked = true, time.Now()
	}
	took = r.took.Load()
	made := r.made.Load()

	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.flush(s)
	at := m.clock()
	w.more = w.more || took != w.took
	if took != w.took || r.held || w.at.IsZero() || at.Sub(w.at) > napping {
		w.sent, w.got, w.alive = at, at, at
	}
	if made != w.made {
		w.got, w.alive = at, at
	}
	w.at, w.made = at, made
	if known {
		if now.read-w.read >= 1<<10 { // (a program's threads may read a few bytes from each other)
			w.got, w.alive, w.read = at, at, now.read
		}
		if now.processor-w.was.processor >= 100*time.Millisecond || max(now.memory-w.was.memory, w.was.memory-now.memory) >= 8<<20 {
			w.alive = at
		}
		if w.alive.Equal(at) {
			w.was = now
		}
		if w.more {
			w.least, w.more = now.memory, false
		}
	}
	if known || !waits {
		r.looks++
	}
	if r.listens && r.next == r.first && m.back(s, r, r.first) {
		return took // there is sound here: the picture is not to be sent without it
	}
	if waits { // and is not still busy with what has come
		w.unheard(now.memory)
	}
	w.memory(now.memory)
	w.silence()
	return took
}

// memory ends a converter that takes up more and more of the PC's memory
// and sends nothing. ffmpeg keeps what it passes on until a piece of it is
// whole, which it is at the picture's next key frame. In a film that has
// next to none, everything that is left would be one piece. (In a picture
// that is converted they are where they were asked for. What ffmpeg needs to
// convert a large picture is a lot, but it does not grow.)
func (w *watcher) memory(now int64) {
	r := w.r
	if w.s.spec.Convert != nil || now-w.least <= w.m.Memory || !r.going() {
		return
	}
	r.why = w.s.spec.tooMuch(now)
	r.kill()
	w.s.news(r.why)
}

// silence ends a converter that sends nothing while somebody waits for what
// it is to send. What counts as silence is chosen with care, because ending
// one that only needs its time makes everything worse:
//
//   - A disk that was asleep takes up to half a minute to answer, and until
//     then ffmpeg does nothing at all. That is how long it is given
//     (Silence). The one more try after it finds the disk awake, if it was
//     only asleep, and is given half of that. Together that is a little less
//     than the 50 seconds after which the app's own player gives up, so its
//     viewer is told why.
//   - A slow PC may need a minute for a few seconds of a film in 4K. But it
//     is at work meanwhile, and so it is while it goes through a stretch in
//     which the picture stands still. As long as it reads on in the film, or
//     says that it has made another picture, it gets on; and if all that can
//     be seen is that it keeps the processor busy, it is given half as long
//     again. It is not started once more after that: it would be busy for
//     nothing again, and the player would give up before its viewer is told.
//   - When it is held back here because it is far enough ahead (see hold),
//     it is not its fault that nothing comes.
func (w *watcher) silence() {
	m, s, r := w.m, w.s, w.r
	if !r.going() || !m.awaited(s, r) {
		return
	}
	most, busy := m.Silence, m.Silence*3/2
	if r.second && r.next == r.first {
		most /= 2 // (once it has made something, it is like any other)
		busy = most
	}
	switch {
	case w.at.Sub(w.alive) >= most && !r.waits.Load():
		// It is not the converter that keeps everybody waiting, and another
		// one would not help.
		r.why, r.vain = s.spec.notTaken(most), true
	case w.at.Sub(w.alive) >= most:
		r.why = s.spec.nothingCame(most, r.second)
	case w.at.Sub(w.got) >= busy:
		r.why, r.vain = s.spec.nothingCameOfIt(busy, r.second), true
	default:
		return
	}
	r.silent, r.told = true, w.at
	r.kill()
	s.news(r.why)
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
