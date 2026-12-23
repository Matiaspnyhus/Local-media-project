// Package hls repackages a file into short chunks as it is watched, and
// when asked converts its sound, or its picture and its sound, on the way.
// It runs ffmpeg, a separate program, and never more of it than the viewer
// needs:
//
//   - The viewer's player is given the whole film's list of chunks at once,
//     so it can show the full timeline and jump anywhere.
//   - ffmpeg is started at the chunk the player asks for and runs a little
//     ahead of it. A jump to somewhere it has not reached restarts it there.
//     How far ahead, and how fast, is decided here, by when its output is
//     taken from it (see hold); a chunk somebody waits for is never held.
//     ffmpeg itself is never told to limit its speed.
//   - ffmpeg writes one continuous stream. This package cuts it into the
//     chunks the list promised, at times it decided beforehand (see Grid),
//     so a chunk holds the same part of the film however ffmpeg got there.
//   - When nobody has asked for anything for a while, ffmpeg is stopped and
//     its chunks deleted. Asking again starts it again.
//
// A picture that is passed on untouched can only be cut at its own key
// frames, so those are found first (see FindCuts). A picture that is
// converted is cut wherever the converter is told to put a key frame: on an
// even row of cuts worked out by arithmetic (see Lattice and Convert).
//
// Every ffmpeg command line is built here from typed values. Nothing a
// client sends is ever part of one.
package hls

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
)

// SegmentSeconds is how long each chunk is meant to be. Chunks are cut at
// the picture's own key frames, so real ones run a little over or under.
const SegmentSeconds = 6

// clockShiftMs is added to every time ffmpeg writes. Sound often starts a
// few hundredths of a second "before zero", which the chunk format cannot
// express; shifting everything by one second keeps those times positive.
// Players only look at the differences, so nobody sees it. A film that
// keeps frames from before its start is shifted by their length as well
// (see Grid.LeadMs and Grid.shift).
const clockShiftMs = 1000

// maxPerOwner is how many films one sign-in may hold open at once.
const maxPerOwner = 6

// Spec says what to produce. It is filled in by the server from its own
// database; none of it comes from a client.
type Spec struct {
	Path       string // the file, as the server itself found it
	Grid       Grid   // where the chunks are cut
	VideoCodec string // as ffprobe names it; "hevc" needs a tag Apple devices insist on
	AudioTrack int    // which sound track, counted from 0; -1 for none
	AudioCopy  bool   // pass the sound through untouched, or convert it to stereo AAC
	AudioCodec string // the chosen sound track's codec, as ffprobe names it; matters when it is passed through
	Owner      string // the sign-in this session belongs to
	// Convert, when not nil, has the picture converted as well, and says
	// how. Grid is then the lattice that came with it (see Lattice), and
	// VideoCodec does not matter.
	Convert *Convert
}

// own returns a copy of spec that shares nothing with it. A session goes by
// its spec for as long as it is open, and whoever opened it keeps theirs.
func (spec Spec) own() Spec {
	spec.Grid.Cuts = slices.Clone(spec.Grid.Cuts)
	if spec.Convert != nil {
		c := *spec.Convert
		c.Targets = slices.Clone(c.Targets)
		spec.Convert = &c
	}
	return spec
}

// Manager owns every running conversion.
type Manager struct {
	ffmpeg string
	root   string
	// IdleStop is how long after the last request ffmpeg is stopped.
	// Forget is how long after it a session is forgotten altogether.
	IdleStop, Forget time.Duration
	// Ahead is how many chunks past the viewer ffmpeg may get before it is
	// made to wait, and Behind how many already-watched chunks are kept.
	// Together they bound the disk space one viewer uses. (After a jump it
	// can be twice as much for a moment: see session.kept.)
	Ahead, Behind int
	// ConvertAhead and ConvertBehind are the same two bounds for a film
	// whose picture is converted, in seconds of film: its chunks are
	// shorter, and how long they are differs from film to film. They are
	// tighter, because every second made ahead of the viewer costs the PC
	// real work that is wasted if the viewer jumps or stops.
	ConvertAhead, ConvertBehind int
	// Silence is how long a converter may do nothing at all while somebody
	// waits for what it is to send. Then it is ended and started once more,
	// and if that is silent too, whoever waits is told (see watcher.silence).
	Silence time.Duration
	// Memory is how much of the PC's memory, in bytes, a converter may fill
	// with a film whose picture it passes on, from one piece it sends to the
	// next (see watcher.memory and watcher.unheard).
	Memory int64
	// ReadRate is how many times faster than playback a film is read ahead
	// of its viewer, and Burst how many seconds of it are read at full speed
	// first. This package sees to it, not ffmpeg, and what the viewer is
	// waiting for is not held back by it (see hold).
	ReadRate, Burst int
	Log             func(format string, args ...any)

	mu       sync.Mutex
	sessions map[string]*session
	turns    uint64 // counts uses of sessions, see session.turn
	// live holds every run whose ffmpeg has been started and which is not
	// over yet (its ffmpeg is still there, or what that sent is still being
	// taken), whatever became of its session, so that closing the manager
	// can be sure to leave nothing running.
	live    map[*run]struct{}
	closed  bool
	stop    chan struct{}
	closing sync.Once
	done    sync.WaitGroup
	// Only tests set these five. clock is what time is measured by; a test
	// can put in one that it moves itself, and have every converter looked
	// after (see watch) more often than is done for real. grace is how long a
	// converter is given to end. inGap is called by halt at the moment it has
	// let go of the lock to wait for ffmpeg to stop, and inChunk by slice at
	// the moment a chunk has begun to arrive, before more of it is read: they
	// let a test make something else happen at exactly that moment.
	clock     func() time.Time
	lookEvery time.Duration
	grace     grace
	inGap     func()
	inChunk   func(r *run, n int)
}

// A session's ffmpeg takes a few thousandths of a second to stop, and the
// lock is let go of meanwhile (see halt). Two rules keep that gap safe:
//
//   - Only one stop is in progress for a session at a time, and nothing is
//     started for it until that stop is done. halting says so.
//   - A session that has been closed is marked gone before its ffmpeg is
//     stopped, and nothing is ever started for a session that is gone. A
//     request that was in the gap when the session was closed finds the
//     mark when it gets the lock back.
type session struct {
	spec Spec
	dir  string
	gen  int // each ffmpeg run writes into its own folder
	run  *run
	// kept is the run before this one, if the viewer was watching what it
	// had made and has been given nothing by a later one yet. It is over,
	// but its chunks are still there: a jump may be given up as quickly as
	// it was asked for, and then the viewer goes on where they were.
	kept *run
	// asks holds every request that is being waited with.
	asks    map[*ask]struct{}
	lastReq time.Time
	// turn says in what order sessions were last used: a higher number is
	// more recent. The clock cannot say: on Windows it moves in steps of
	// several milliseconds, and sessions used within one step would tie.
	turn    uint64
	starts  int
	halting chan struct{} // not nil while a stop is in progress; closed when it is done
	gone    bool          // closed for good
	// lulls holds the stretches of the film that are known to have no sound.
	// Runs started there carry the picture alone. loud holds the chunks at
	// which a run has found some. mute says that every run does without: no
	// sound was asked for, or none could be found. patient says that the
	// film has sound which is slow to come. All of this is in sound.go.
	lulls         []lull
	loud          []int
	mute, patient bool
	// header is the header of the first run that carried the sound. It is
	// the one a player is given, whatever is running: a player goes by the
	// header it has, and that of a run without the sound says that the film
	// has none.
	header []byte
	// edit is what the first run's header gave as the tick of the picture's
	// clock that is shown first; edited says that there has been a first
	// run. Later runs are made to agree with it: see slice.
	edit   int64
	edited bool
	// pace is how fast the picture is being converted (see Manager.Pace).
	pace pacer
	// said holds what the log has been told about this film, and notes what
	// it is still to be told (see note).
	said  map[string]bool
	notes []string
}

// An ask is one request for as long as it is being waited with. Its player
// may give it up at any moment, for another place in the film or because it
// has waited long enough. From then on it counts for nothing: what was once
// asked for does not say where the viewer is.
type ask struct {
	ctx   context.Context
	n     int  // the chunk asked for, or -1 for the header
	run   *run // the run that was last started for it, if any
	again bool // that one broke off, and one more try has been made
}

func (a *ask) live() bool { return a.ctx.Err() == nil }

// A converted picture's bounds are kept in seconds, and here turned into
// numbers of chunks for the session's own step. For an untouched picture
// the numbers are the manager's, as they always were.

// ahead is how many chunks past the viewer ffmpeg may get before it is made
// to wait.
func (m *Manager) ahead(s *session) int {
	if c := s.spec.Convert; c != nil {
		return max(1, m.ConvertAhead/int(max(c.step(), 1)))
	}
	return m.Ahead
}

// behind is how many chunks the viewer has already had are kept.
func (m *Manager) behind(s *session) int {
	if c := s.spec.Convert; c != nil {
		return max(1, m.ConvertBehind/int(max(c.step(), 1)))
	}
	return m.Behind
}

// run is one ffmpeg process and the chunks cut from its output.
type run struct {
	*process
	dir     string
	began   time.Time     // when ffmpeg was started
	held    bool          // its reader is waiting for the viewer: see hold
	first   int           // the chunk this run was started for
	low     int           // the lowest chunk still on disk
	next    int           // chunks low..next-1 are complete
	last    int           // the chunk its viewer was last given; first-1 if none yet
	swept   bool          // its chunks are no longer on the disk, though nothing here removed them
	sound   bool          // this run carries the film's sound
	quiet   bool          // the film has sound but this run leaves it out
	guess   bool          // because there was none before this place when last anybody listened
	until   int           // the chunk another run takes over at, because there is sound in it; 0 if none is known of
	opened  bool          // the first fragment has come
	ended   bool          // ffmpeg reached the end of the film
	stop    chan struct{} // closed to make the reader give up
	stopped sync.Once
	by      time.Time     // once stop is closed: nobody waits for the run any longer than this
	exited  chan struct{} // closed when ffmpeg is gone and its output read, or both were given up on
	stderr  *tail
	left    func() *os.ProcessState // waits for ffmpeg to leave, once its output has been read: see process.leave
	trailer bool                    // ffmpeg has written what it ends every output with; only its reader looks at this
	looks   int                     // how often it has been looked after: see watch
	made    atomic.Int64            // up to where in the film, in milliseconds, ffmpeg says it has converted the picture
	stuck   atomic.Bool             // ffmpeg says that it throws away what it has made, for want of the sound that goes with it
	unread  atomic.Bool             // ffmpeg says that it could not read on in the film
	// listens is set while a quiet run listens for the sound (see
	// listening), and heard is when, in milliseconds of the film, there first
	// was some after from, where its first chunk begins (or its second, if the
	// sound stops in the first); 0 if there was none.
	// tick is how long the ticks are that it counts in, as a fraction of a
	// second.
	listens bool
	heard   atomic.Int64
	from    int64
	tick    [2]int64
	// silent says that the run was ended because it sent nothing while
	// somebody waited, and told is when. The next one started for the same
	// place is the one more try there is, which second says.
	silent, second bool
	told           time.Time
	// vain says that there is no use in one more try: it was hard at work all
	// the time, or the disk the chunks are put on does not take them.
	vain bool
	// leftOver says that it was not over when it should have been (see
	// over), and is to clear up after itself when it is. stays has the log
	// say so once. vacant says that its ffmpeg is no longer there.
	leftOver, vacant bool
	stays            sync.Once
	// why is set when the run did not get to the end of the film: ffmpeg
	// failed, or was ended here because of what it sent (see ErrLeftLattice)
	// or because that could not be kept.
	why *Trouble
}

func (r *run) alive() bool {
	select {
	case <-r.exited:
		return false
	default:
		return true
	}
}

// wanted reports whether the run has not been told to end.
func (r *run) wanted() bool {
	select {
	case <-r.stop:
		return false
	default:
		return true
	}
}

// going reports whether anything more is to be expected of the run: it has
// neither ended nor been told to.
func (r *run) going() bool { return r.wanted() && r.alive() }

// kill tells the run to end: the reader to give up and ffmpeg to die. It
// does not wait for either; exited says when both have happened.
func (r *run) kill() {
	r.stopped.Do(func() {
		r.by = time.Now().Add(r.grace.all)
		close(r.stop)
	})
	r.end()
}

// over waits for a run that has been told to end to be over, and reports
// whether it is. If not even that ends it, it is left to itself: the system
// cannot end a program, nor anything that reads or writes, that waits for a
// disk before the disk answers, and nobody is to wait along with it.
func (m *Manager) over(r *run) bool {
	select {
	case <-r.exited:
		return true
	case <-time.After(time.Until(r.by)):
	}
	if !r.alive() {
		return true
	}
	m.staying(r)
	return false
}

// staying has the log say, once for each run, that not even the system can
// end it.
func (m *Manager) staying(r *run) {
	r.stays.Do(func() {
		m.Log("a converter that was told to end is still there: it may be waiting for a disk that does not answer")
	})
}

// complete reports whether ffmpeg has sent all it was going to, once all it
// sent has been read. Either it ended as after a job done; or it says that
// something was wrong, as it may at the end of a damaged film, but has
// ended its output properly. It does that too when something on the PC asks
// it to end, wherever in the film it is by then: 255 says that it was asked.
//
// And if it could not read on, because the disk with the film has gone away
// or has a bad spot, it ends as after a job done in every way, and says so
// only in words (see report).
func (r *run) complete() bool {
	state := r.left()
	return !r.unread.Load() && (state != nil && state.Success() || r.trailer && (state == nil || state.ExitCode() != 255))
}

func (r *run) file(n int) string {
	return filepath.Join(r.dir, "seg-"+strconv.Itoa(n)+".m4s")
}

// New prepares a manager that keeps its chunks under root. Whatever an
// earlier run of the program left there is removed.
func New(ffmpeg, root string) (*Manager, error) {
	if ffmpeg == "" {
		return nil, errors.New("ffmpeg is not available")
	}
	if err := os.RemoveAll(root); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{ffmpeg: ffmpeg, root: root, IdleStop: 75 * time.Second, Forget: 12 * time.Hour,
		Ahead: 50, Behind: 20, ConvertAhead: 120, ConvertBehind: 60, ReadRate: 8, Burst: 60, Silence: 30 * time.Second, Memory: 1 << 30,
		Log: func(string, ...any) {}, sessions: map[string]*session{}, live: map[*run]struct{}{}, stop: make(chan struct{}), clock: time.Now, lookEvery: 100 * time.Millisecond, grace: usualGrace}
	m.done.Add(1)
	go m.janitor()
	return m, nil
}

// Close stops every conversion and removes every chunk. When it returns no
// ffmpeg started by this manager is running, and none will be started. (Only
// one that not even the system can end may still be there: see over.)
func (m *Manager) Close() {
	m.closing.Do(func() {
		close(m.stop)
		m.done.Wait()
		m.mu.Lock()
		m.closed = true
		for token, s := range m.sessions {
			s.gone = true
			delete(m.sessions, token)
		}
		// Every run, not only those the sessions hold: whatever is running
		// is stopped, however it came to be.
		var running []*run
		for r := range m.live {
			r.kill()
			running = append(running, r)
		}
		m.mu.Unlock()
		for _, r := range running {
			m.over(r)
		}
		os.RemoveAll(m.root)
	})
}

// end closes a session for good: no request can reach it any more, its
// ffmpeg is stopped and its chunks are removed. The caller holds the lock;
// it is released while ffmpeg stops.
func (m *Manager) end(token string, s *session) {
	s.gone = true
	delete(m.sessions, token)
	m.halt(s)
	os.RemoveAll(s.dir)
}

// touch notes that a session was used just now. The caller holds the lock.
func (m *Manager) touch(s *session) {
	s.lastReq = m.clock()
	m.turns++
	s.turn = m.turns
}

// Open registers a session and returns its token: a random value that is
// the only way to reach the session's chunks.
func (m *Manager) Open(spec Spec) string {
	if !spec.Grid.Valid() && spec.Convert == nil {
		// Nothing to cut by, or cuts so far apart that a chunk could never
		// be made in time: cut evenly instead, on the same clock. (Not for
		// a converted picture, whose cuts are the ones the converter is
		// told about: with a list that cannot be used it is not started.)
		lead := spec.Grid.LeadMs
		spec.Grid = uniform(spec.Grid.StartMs, spec.Grid.EndMs-spec.Grid.StartMs)
		if lead > 0 && lead <= maxChunkMs {
			spec.Grid.LeadMs = lead
		}
	}
	spec = spec.own()
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	m.mu.Lock()
	defer m.mu.Unlock()
	// One sign-in watches one film at a time, give or take a tab or two.
	// Beyond a handful, the one left alone longest is closed.
	for !m.closed {
		var oldest string
		n := 0
		for t, s := range m.sessions {
			if s.spec.Owner == spec.Owner {
				n++
				if oldest == "" || s.turn < m.sessions[oldest].turn {
					oldest = t
				}
			}
		}
		if n < maxPerOwner {
			break
		}
		m.end(oldest, m.sessions[oldest])
	}
	if m.closed {
		// Too late: the token is as good as any other unknown one.
		return token
	}
	s := &session{spec: spec, dir: filepath.Join(m.root, token), asks: map[*ask]struct{}{}, mute: spec.AudioTrack < 0}
	m.touch(s)
	m.sessions[token] = s
	return token
}

// Owner returns who a session belongs to, or "" if there is none.
func (m *Manager) Owner(token string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[token]; s != nil {
		return s.spec.Owner
	}
	return ""
}

// Pace reports how fast a film's picture is being converted: how many
// seconds of film each second of the clock gives, over the last few chunks
// made (three at most), and how many chunks that is. Under 1 the PC is not
// keeping up with a viewer who simply watches. Time the converter spent
// waiting because it was far enough ahead of its viewer is not counted,
// nor is the time a run takes to get going after a jump.
//
// chunks is 0, and the pace means nothing, when there is nothing to go by:
// no such session, a picture that is not converted, or fewer than two
// chunks made in a row.
func (m *Manager) Pace(token string) (pace float64, chunks int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[token]; s != nil && s.spec.Convert != nil {
		return s.pace.pace()
	}
	return 0, 0
}

// Running reports how many ffmpeg processes are alive.
func (m *Manager) Running() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, s := range m.sessions {
		if s.run != nil && s.run.alive() {
			n++
		}
	}
	return n
}

// Sessions reports how many films are open for conversion, whether or not
// ffmpeg is running for them at this moment.
func (m *Manager) Sessions() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// Drop ends a session at once: used when its owner signs out.
func (m *Manager) Drop(owner string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.spec.Owner == owner && s.run != nil {
			s.run.kill() // all at once, so that they are waited for together
		}
	}
	// The lock is let go of while each one's ffmpeg stops, and a session of
	// this owner's may be opened meanwhile, so look until none is left.
	for again := true; again; {
		again = false
		for token, s := range m.sessions {
			if s.spec.Owner == owner {
				m.end(token, s)
				again = true
				break
			}
		}
	}
}

// Stop ends one session at once: used when its viewer closes the player.
func (m *Manager) Stop(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[token]; s != nil {
		m.end(token, s)
	}
}

// ErrNoSession means the token is unknown or has been forgotten.
var ErrNoSession = errors.New("no such session")

// ErrPastEnd means a chunk beyond the end of the film was asked for.
var ErrPastEnd = errors.New("past the end")

// ErrSuperseded means that while this request waited, a newer one moved the
// converter somewhere else in the film. The player has moved on too.
var ErrSuperseded = errors.New("a newer request moved the converter elsewhere")

// Playlist returns the list of every chunk of the film.
func (m *Manager) Playlist(token string) ([]byte, error) {
	m.mu.Lock()
	s := m.sessions[token]
	if s != nil {
		m.touch(s)
	}
	m.mu.Unlock()
	if s == nil {
		return nil, ErrNoSession
	}
	g := s.spec.Grid
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-INDEPENDENT-SEGMENTS\n", int(g.longest()+0.999))
	if g.LeadMs > 0 {
		// The film proper begins after the frames it keeps from before its
		// start: a player is asked to begin there and not to show them.
		fmt.Fprintf(&b, "#EXT-X-START:TIME-OFFSET=%.3f,PRECISE=YES\n", float64(g.LeadMs)/1000)
	}
	b.WriteString("#EXT-X-MAP:URI=\"init.mp4\"\n")
	for k := range g.Cuts {
		fmt.Fprintf(&b, "#EXTINF:%.3f,\nseg-%d.m4s\n", g.seconds(k), k)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return []byte(b.String()), nil
}

// Init returns the header every chunk needs.
func (m *Manager) Init(ctx context.Context, token string) ([]byte, error) {
	return m.wait(ctx, token, -1)
}

// Segment returns chunk n, starting or restarting ffmpeg if that is what
// it takes, and waiting until the chunk is complete.
func (m *Manager) Segment(ctx context.Context, token string, n int) ([]byte, error) {
	if n < 0 {
		return nil, ErrPastEnd
	}
	return m.wait(ctx, token, n)
}

// reach is how many chunks past the one being written it is quicker to
// wait for than to restart ffmpeg at: about two seconds' worth of its work.
// A picture that is converted is made far more slowly than one that is
// only read, so there it is two chunks, however fast the film is read.
func (m *Manager) reach(s *session) int {
	if s.spec.Convert != nil {
		return 2
	}
	return max(1, 2*m.ReadRate/SegmentSeconds)
}

// patience is how long a request is waited with. A converter that has
// nothing to show for itself is given up before that (see watcher.silence).
const patience = 70 * time.Second

// sameAnswer is how long whoever asks for a place in the film at which
// nothing came, however often it was tried, is told so at once. The app's
// player asks again by itself for half a minute after an error, and only
// then tells its viewer, who has waited long enough. Later it may be worth
// trying again.
const sameAnswer = 40 * time.Second

// wait answers a request for chunk n, or for the header if n is -1.
func (m *Manager) wait(ctx context.Context, token string, n int) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[token]
	if s == nil {
		return nil, ErrNoSession
	}
	return m.answer(s, &ask{ctx: ctx, n: n})
}

// answer waits with a request until there is an answer to it. The caller
// holds the lock; it is let go of meanwhile.
func (m *Manager) answer(s *session, a *ask) ([]byte, error) {
	ctx, n := a.ctx, a.n
	s.asks[a] = struct{}{}
	defer delete(s.asks, a)
	last := m.clock()
	deadline := last.Add(patience)
	var unreadable *run // the run whose file for this request could not be read
	for {
		if s.gone {
			return nil, ErrNoSession
		}
		m.touch(s)
		if n >= len(s.spec.Grid.Cuts) {
			return nil, ErrPastEnd
		}
		now := m.clock()
		if now.Sub(last) > napping {
			deadline = now.Add(patience) // the PC slept; the converter did too
		}
		last = now
		if n < 0 && s.header != nil {
			return s.header, nil
		}
		if r := s.holder(n); r != nil {
			var b []byte
			var err error
			m.unlocked(func() { b, err = os.ReadFile(r.file(n)) })
			if err == nil {
				m.handed(s, r, a)
				return b, nil
			}
			// If the file is not there, look again: a restart may have
			// removed it in the meantime, and then there is a new run to
			// look at. If the same run still says it has the file and the
			// disk says otherwise, something outside this program removed it
			// (a second copy of the program clearing the folder as it
			// starts, a cleaning tool), and waiting will not bring it back.
			r.swept = r == unreadable
			unreadable = r
			continue
		}
		if err := ctx.Err(); err != nil {
			// Whoever asked has stopped waiting (a player that jumps about
			// drops one request for the next), so the converter is left
			// where it is for the request that is wanted.
			return nil, err
		}
		if stopping := s.halting; stopping != nil {
			// Its ffmpeg is being stopped at this moment, for another
			// request or because nobody was watching. Look again when that
			// is done; what this request needs depends on what comes next.
			m.unlocked(func() {
				select {
				case <-ctx.Done():
				case <-stopping:
				}
			})
			continue
		}
		if n >= 0 && s.header == nil && !s.mute && s.lull(m.leads(s, n)) != nil {
			// There is no sound here, so the run that makes this chunk will
			// leave it out, and has no header that would do for the film. That
			// comes first, then, from a run that carries the sound: a player
			// needs it before it can make anything of the chunk.
			if _, err := m.answer(s, &ask{ctx: ctx, n: -1}); err != nil {
				return nil, err
			}
			continue
		}
		at, err := m.next(s, a)
		if err == nil && at >= 0 {
			err = m.launch(s, a, at)
		}
		if err == nil && now.After(deadline) {
			err = s.spec.tooSlow(patience)
		}
		if err != nil {
			s.news(err)
			m.flush(s)
			return nil, err
		}
		m.flush(s)
		r := s.run
		m.unlocked(func() {
			select {
			case <-ctx.Done():
			case <-r.stop:
			case <-r.exited:
			case <-time.After(30 * time.Millisecond):
			}
		})
	}
}

// unlocked lets go of the lock while f is at work, and locked takes it.
func (m *Manager) unlocked(f func()) {
	m.mu.Unlock()
	defer m.mu.Lock()
	f()
}

func (m *Manager) locked(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f()
}

// holder returns the run that has chunk n on the disk, or nil.
func (s *session) holder(n int) *run {
	for _, r := range []*run{s.run, s.kept} {
		if r != nil && !r.swept && n >= r.low && n < r.next {
			return r
		}
	}
	return nil
}

// handed notes that a request has been given its chunk of run r. If somebody
// is there to take it, that is where the viewer is now, and what the run
// before this one had made is no longer needed. The caller holds the lock;
// it is let go of while that is removed.
func (m *Manager) handed(s *session, r *run, a *ask) {
	if r != s.run || !a.live() {
		return
	}
	r.last = a.n
	if old := s.kept; old != nil {
		s.kept = nil
		m.unlocked(func() { os.RemoveAll(old.dir) })
	}
}

// wanted returns a chunk that somebody waits for, or else the one given.
func (m *Manager) wanted(s *session, or int) int {
	n := -1
	for a := range s.asks {
		if a.live() {
			n = max(n, a.n)
		}
	}
	if n < 0 {
		return or
	}
	return m.leads(s, n)
}

// leads returns the first of the chunks somebody waits for that lead up to
// chunk n, each within reach of the one before it; often that is n itself.
// A player may ask for several chunks in a row at once, and the later ones
// may be looked at first: they are made by one run, from the first of them.
func (m *Manager) leads(s *session, n int) int {
	for more := true; more; {
		more = false
		for b := range s.asks {
			if b.n >= 0 && b.n < n && n-b.n < m.reach(s) && b.live() {
				n, more = b.n, true
			}
		}
	}
	return n
}

// upTo returns the chunk after the last of those a run has made, or will
// make for whoever is waiting: what is asked for within reach of that is
// waited for with it too. So several chunks in a row that are asked for at
// once are made by one run, whichever of them arrives here first.
func (m *Manager) upTo(s *session, r *run) int {
	n := r.next
	for more := true; more; {
		more = false
		for b := range s.asks {
			if b.n >= n && b.n < n+m.reach(s) && b.live() {
				n, more = b.n+1, true
			}
		}
	}
	return n
}

// next says what has to happen before a request can be answered that nothing
// on the disk answers: at is the chunk ffmpeg is to be started at for it, or
// -1 if what is running will do and it only has to wait. The caller holds
// the lock.
func (m *Manager) next(s *session, a *ask) (at int, err error) {
	r := s.run
	going := r != nil && r.going() && !r.swept
	from := m.leads(s, a.n)
	switch {
	case a.n < 0 && going && !r.quiet:
		return -1, nil // every run with the sound in it begins with the header
	case a.n < 0:
		// Nothing is running that begins with it. The run that makes the
		// chunk somebody waits for will, and only if nobody waits for any
		// is one started for the header alone.
		at = m.opening(s)
	case going && a.n >= r.low && from < m.upTo(s, r)+m.reach(s) && (r.until == 0 || from < r.until):
		return -1, nil // it is being made, or soon will be
	case r != nil && !going && r.ended && a.n >= r.next && from < r.next+m.reach(s):
		// The run finished and this chunk never appeared: the film is
		// shorter than its stated length. (Or it is damaged here, and ffmpeg
		// got no further. Well beyond that it may go on, so there it is tried.)
		return 0, ErrPastEnd
	default:
		// Not started, behind this run, too far ahead of it, or the run was
		// stopped: start ffmpeg for this chunk.
		at = from
	}
	if r != nil && r.silent && r.covers(m, s, at) {
		// It fell silent at this place. There is one more try, whoever makes
		// it. If that was it, everybody who waits is told, and for a while
		// whoever asks again.
		if r.lastTry() && m.clock().Sub(r.told) < sameAnswer {
			return 0, r.why
		}
		return at, nil
	}
	// One request starts ffmpeg once. If that did not help, either the run
	// failed, or another request has since moved the converter.
	switch {
	case a.run == nil:
		return at, nil
	case r == nil:
		return at, nil // stopped for a jump that was then given up
	case r != a.run:
		return 0, ErrSuperseded
	case !a.again && (r.swept || r.why != nil && (errors.Is(r.why, errBrokeOff) || errors.Is(r.why, errEnded) || errors.Is(r.why, errUnread) || s.kept != nil && r.why.wantsRoom())):
		// It had begun to send the chunk and died, or something ended it before
		// that, or the chunk was gone as soon as it was made: not the film's
		// fault, most likely, but something on the PC. Or the disk with the film failed, which may have
		// been for a moment. Or there was no room for the chunk, and there will
		// be some when those the viewer had before are gone (see halt). Try once
		// more before anybody is told.
		a.again = true
		return at, nil
	case r.swept:
		return 0, s.spec.lost()
	case r.why != nil:
		return 0, r.why
	}
	return 0, ErrSuperseded
}

// covers reports whether chunk n is one that would be waited for with this
// run rather than have ffmpeg started at it.
func (r *run) covers(m *Manager, s *session, n int) bool {
	return n >= r.first && n < r.next+m.reach(s)
}

// lastTry reports whether the run was the one more try after a silent one,
// and came to nothing itself, or was one after which there is none. Whoever
// waits is to be told then, for a while.
func (r *run) lastTry() bool { return r.silent && (r.vain || r.second && r.next == r.first) }

// args builds the ffmpeg command line for one run.
//
// ffmpeg is not told to limit how fast it reads (-readrate), whatever it is
// to do: that is done by hold. Its own limit also held back the chunk a
// viewer was waiting for, and the one in 8.1.3 can fall below the speed of
// the film. It sleeps after nearly every packet, and when the PC wakes it
// some 40 ms late from those sleeps (0.3 seconds of film at 8 times its
// speed) it takes itself to have been held up, and starts counting afresh
// each time. It also sleeps through a stretch without frames in full.
func args(spec Spec, startSeg int) []string {
	if spec.Convert != nil {
		return convertArgs(spec, startSeg)
	}
	a := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
	if startSeg > 0 && startSeg < len(spec.Grid.Cuts) {
		// Start a little before the chunk, which lands ffmpeg one key frame
		// early: the sound around the cut is then complete, and what comes
		// before the chunk is thrown away as it is read.
		from := startSeg
		if spec.Grid.From == "read" {
			// In these files ffmpeg does not land on a key frame but wherever
			// the time falls, and starts with whatever sound it finds there.
			// One chunk earlier, it has passed a key frame before the chunk.
			from--
		}
		if at := spec.Grid.Cuts[from] - spec.Grid.StartMs - 100; at > 0 {
			a = append(a, "-ss", fmt.Sprintf("%d.%03d", at/1000, at%1000), "-noaccurate_seek")
		}
	}
	a = append(append(a, onefile.Film(spec.Path)...), "-map", "0:v:0", "-c:v", "copy")
	if spec.VideoCodec == "hevc" {
		a = append(a, "-tag:v", "hvc1")
	}
	if spec.AudioTrack >= 0 {
		a = append(a, "-map", "0:a:"+strconv.Itoa(spec.AudioTrack))
		if spec.AudioCopy {
			a = append(a, "-c:a", "copy")
			if spec.AudioCodec == "aac" {
				// AAC is stored one way in MPEG-TS and another in the chunks.
				// ffmpeg rewraps it by itself for most outputs but not for
				// this one, and stops at the first sound if not told to. For
				// AAC that is already in the right form this does nothing.
				// It must not be asked for with any other codec: ffmpeg
				// would refuse to start.
				a = append(a, "-bsf:a", "aac_adtstoasc")
			}
		} else {
			a = append(a, "-c:a", "aac", "-ac", "2", "-b:a", "192k")
		}
	}
	return append(a, outputArgs(spec.Grid)...)
}

// outputArgs is the end of every command line, which says what ffmpeg
// writes: keep the file's own times (so every run agrees on them), write a
// new fragment at every key frame, and send it all to this program.
func outputArgs(g Grid) []string {
	return []string{
		"-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1",
		"-copyts", "-avoid_negative_ts", "disabled", "-output_ts_offset", fmt.Sprintf("%d.%03d", g.shift()/1000, g.shift()%1000),
		"-max_muxing_queue_size", "2048",
		"-f", "mp4", "-movflags", "+frag_keyframe+delay_moov+default_base_moof+frag_discont", "pipe:1"}
}

// reporting adds to a command line that ffmpeg is to report, on its error
// output, each picture it has converted: "made:12.345", in seconds of the
// film. What it sends says too little about how far it is. Of a film whose
// sound has ended it may send nothing for a long time.
func reporting(a []string, spec Spec) []string {
	if spec.Convert == nil {
		return a
	}
	at := len(a) - 1 // before the last word, which is where the output goes
	return slices.Concat(a[:at], []string{"-stats_enc_post:v", "pipe:2", "-stats_enc_post_fmt:v", "made:{t}"}, a[at:])
}

// report takes in a line of ffmpeg's error output if it is a report it was
// asked for, or one that ffmpeg would otherwise make thousands of times.
func (r *run) report(line string) bool {
	if at, ok := strings.CutPrefix(line, "made:"); ok {
		if s, err := strconv.ParseFloat(at, 64); err == nil {
			r.made.Store(int64(s * 1000))
		}
		return true
	}
	if strings.Contains(line, "Too many packets buffered for output stream 0:0") {
		r.stuck.Store(true)
		return true
	}
	_, why, ok := strings.Cut(line, "Error during demuxing: ")
	if !ok { // every jump opens the film anew
		_, why, ok = strings.Cut(line, "Error opening input: ")
	}
	if ok && !strings.HasPrefix(why, "Invalid data found") {
		// The disk could not be read. (Invalid data is something else: that
		// was read, and will be the same when it is read again.)
		r.unread.Store(true)
		return false // the log is to have it as well
	}
	return r.listens && r.hear(line)
}

// launch starts a fresh run at startSeg for a request. The caller holds the
// lock; it is released while the old run stops.
func (m *Manager) launch(s *session, a *ask, startSeg int) error {
	if c := s.spec.Convert; c != nil {
		if err := c.fits(s.spec.Grid); err != nil {
			return s.spec.notStarted(err)
		}
	}
	second := s.run != nil && s.run.silent && s.run.covers(m, s, startSeg) && !s.run.lastTry()
	m.halt(s)
	// The lock was let go of. From here to the end it is held, so what is
	// true now stays true until the new run is in place.
	if s.gone {
		return ErrNoSession // closed meanwhile: nothing may be started for it
	}
	if err := a.ctx.Err(); err != nil {
		return err // given up meanwhile: the next request starts what it needs
	}
	s.gen++
	r := &run{dir: filepath.Join(s.dir, "run-"+strconv.Itoa(s.gen)), began: m.clock(), first: startSeg, low: startSeg, next: startSeg, last: startSeg - 1,
		from: s.spec.Grid.Cuts[startSeg], second: second, stop: make(chan struct{}), exited: make(chan struct{})}
	r.stderr = &tail{report: r.report}
	spec := s.spec
	switch l := s.lull(startSeg); {
	case s.mute:
		spec.AudioTrack = -1
	case l == nil || a.n < 0:
		r.sound = true // (the header has to say that there is some: see opening)
	default:
		spec.AudioTrack, r.quiet, r.guess = -1, true, startSeg >= l.to
		if r.listens = l.open; !l.open {
			r.until = l.to
		}
		if l.partly && startSeg == l.from {
			r.from = s.spec.Grid.Cuts[startSeg+1] // what is heard before that is what stops here
		}
	}
	told := reporting(args(spec, startSeg), spec)
	if r.listens {
		told = listening(told, s.spec.AudioTrack)
	}
	if err := s.room(func() error { return os.MkdirAll(r.dir, 0o700) }); err != nil {
		return s.spec.notStarted(unwritten("its folder", err))
	}
	cmd := exec.Command(m.ffmpeg, told...)
	cmd.Stderr = r.stderr
	p, err := start(cmd, m.grace, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		r.vacant = true
		m.settle(r)
	})
	if err != nil {
		return s.spec.notStarted(fmt.Errorf("%s: %w", filepath.Base(m.ffmpeg), reason(err)))
	}
	r.process = p
	r.left = sync.OnceValue(func() *os.ProcessState { return p.leave(r.stop) })
	s.run, a.run = r, r
	s.starts++
	s.pace.restart()
	m.live[r] = struct{}{}
	go m.pump(s, r)
	go m.watch(s, r)
	return nil
}

// room does something that takes room on the disk. If there is none, what is
// kept of the run before (see session.kept) is given up for it, and it is
// done once more. The caller holds the lock, and no run is going.
func (s *session) room(do func() error) error {
	err := do()
	if err != nil && s.kept != nil {
		s.kept = nil
		os.RemoveAll(s.dir)
		err = do()
	}
	return err
}

// pump reads one run's output to its end and cuts it into chunks.
func (m *Manager) pump(s *session, r *run) {
	err := m.slice(s, r, r)
	if err != nil {
		r.end() // nothing it sends from here on is of any use
	}
	r.close()
	state := r.left()
	if state == nil {
		m.staying(r)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.unread.Load() && (err == nil || errors.Is(err, errBrokeOff)) {
		err = errUnread
	}
	ended := err == nil && (state != nil && state.Success() || r.trailer && r.lingers.Load())
	if r.sound && !r.opened && (ended || err != errUnread && strings.Contains(r.stderr.String(), "Cannot write moov atom before")) {
		// It has read to the end of the film, and no sound came.
		m.dry(s, r, silentFrom(r.first))
	} else {
		r.ended = ended
	}
	if r.wanted() && !r.ended { // (one that was told to end has nothing to explain)
		how := ""
		if err == nil || err == errUnread || errors.Is(err, errBrokeOff) {
			how = "it does not leave" // ffmpeg's own doing, or somebody else's
			if state != nil {
				how = state.String()
			}
		}
		if err == nil && state != nil && endedFromOutside(runtime.GOOS, state.ExitCode()) {
			r.why = s.spec.ended(how) // asked to end, or killed
		} else {
			r.why = s.spec.trouble(err, how, s.spec.said(r.stderr))
		}
		s.news(r.why)
	}
	m.flush(s)
	close(r.exited)
	m.settle(r)
	if r.leftOver {
		os.RemoveAll(r.dir)
		os.Remove(s.dir) // if there is nothing else in it
	}
}

// endedFromOutside reports whether a converter that ended with this status was
// ended by something else on the PC. Asked to end, ffmpeg says 255. A program
// that is killed has no status of its own on Linux and a Mac, which is a
// negative number here. On Windows it has the one that its killer gave it: 1,
// if that was this program, the Task Manager or most others, and FFFFFFFF from
// PowerShell. (The ffmpeg that ships does not end with either by itself.) One
// that crashed has the number of Windows' own for that, which begins with C0.
func endedFromOutside(system string, status int) bool {
	if system == "windows" {
		return status == 255 || status == 1 || uint32(status) == 0xFFFFFFFF || int64(status)>>24 == 0xC0
	}
	return status == 255 || status < 0
}

// settle takes a run off the list of those that are not over, if it is. The
// caller holds the lock.
func (m *Manager) settle(r *run) {
	if r.vacant && !r.alive() {
		delete(m.live, r)
	}
}

var errStopped = errors.New("stopped")

// slice does the cutting. ffmpeg's output is a header followed by
// fragments, each a short index (moof) and its data (mdat), one per key
// frame. A fragment goes into the chunk that the moment its key frame is
// shown falls in.
//
// When the picture is converted, the key frames are where the converter
// was told to put them: one at each cut. A fragment is then one chunk and
// must begin exactly where the list says (see latticeChunk), and the chunk
// is finished the moment the fragment's data has been copied. That matters
// to a viewer who is waiting: ffmpeg only sends a fragment once it has
// encoded the first frame of the next, so waiting for the next fragment to
// arrive before calling this one finished would cost a whole chunk's time.
// (A converter that ends before its time, because it is asked to or cannot
// read on, ends the fragment it is at as if nothing was wrong. But then the
// picture in it does not go on up to the next cut.)
//
// The chunk that is open when ffmpeg's output ends is whole only if ffmpeg
// got to the end of the film. If it died on the way, the chunk is as good
// as not begun: a player would take half of it for all of it.
func (m *Manager) slice(s *session, r *run, out io.Reader) error {
	br := bufio.NewReaderSize(out, 256<<10)
	grid := s.spec.Grid
	converted := s.spec.Convert != nil
	var header []byte
	var video, audio track
	var move int64 // added to the time each fragment's picture is stamped with: see below
	var f *os.File
	cur, skip := -1, false
	half := false  // an index has come, and its data has not
	short := false // what has come of a converted chunk does not go up to the next cut
	name := func() string { return "chunk " + strconv.Itoa(cur) }
	over := func(seg int) (yes bool) {
		m.locked(func() { yes = m.back(s, r, seg) })
		return yes
	}
	finish := func() error {
		if f == nil {
			return nil
		}
		if r.quiet && over(cur) {
			return errStopped
		}
		err := f.Close()
		f = nil
		if err == nil {
			err = os.Rename(r.file(cur)+".tmp", r.file(cur))
		}
		if err != nil {
			return unwritten(name(), err)
		}
		m.mu.Lock()
		r.next = cur + 1
		// Chunks well behind the viewer are not kept.
		for r.low < r.last-m.behind(s) && r.low < cur {
			os.Remove(r.file(r.low))
			r.low++
		}
		if converted && s.run == r {
			// The last chunk also holds whatever sound outlasts the picture,
			// so its length says nothing about how fast the picture is made.
			var film int64
			if cur+1 < len(grid.Cuts) {
				film = grid.Cuts[cur+1] - grid.Cuts[cur]
			}
			s.pace.made(time.Duration(film)*time.Millisecond, m.clock())
		}
		m.mu.Unlock()
		return nil
	}
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	for {
		typ, raw, payload, err := boxHeader(br)
		if err == errOddOutput && typ == "moof" && r.sound && !r.opened {
			// The index is so long that ffmpeg could not write how long it
			// is: it is of all the picture up to where the sound is back, or up
			// to the end of the film. Which of the two it is, it does not say.
			m.locked(func() { m.dry(s, r, silentFrom(r.first)) })
			return errStopped
		}
		if err == io.EOF && !half {
			if f != nil && !r.complete() {
				return errBrokeOff
			}
			return finish()
		}
		if err != nil {
			return broken(err)
		}
		switch typ {
		case "ftyp", "moov":
			if payload > 16<<20 {
				return errors.New("the converter's header is implausibly large")
			}
			body := make([]byte, payload)
			if _, err := io.ReadFull(br, body); err != nil {
				return broken(err)
			}
			if typ == "moov" {
				video, audio = findVideo(body), findTrack(body, "soun")
				// A player keeps the header it was given first and reads
				// every later chunk by it. One number in the header can
				// differ from run to run: the tick of the picture's clock
				// that is shown first (see track.edit), which depends on
				// the frame a run happens to begin with. So every run is made
				// to agree with the session's first: its header is given the
				// first run's number, and the time each of its fragments is
				// stamped with is moved by the difference, which leaves every
				// frame shown exactly when it was going to be.
				m.mu.Lock()
				if !s.edited {
					s.edit, s.edited = video.edit, true
				}
				first := s.edit
				m.mu.Unlock()
				if video.editAt != nil && first != video.edit {
					setNumber(video.editAt, first)
					move = first - video.edit
				}
			}
			header = append(append(header, raw...), body...)
			if typ == "moov" && !r.sound && !r.quiet {
				m.mu.Lock()
				if s.header == nil {
					s.header = header
				}
				m.mu.Unlock()
			}
		case "moof":
			if payload > 64<<20 {
				return errOddOutput
			}
			half = true
			body := make([]byte, payload)
			if _, err := io.ReadFull(br, body); err != nil {
				return broken(err)
			}
			var sound span // of the first fragment, if the run carries the sound
			opens := r.sound && !r.opened
			if opens {
				// ffmpeg has waited with this one until it had some of the
				// sound. If there is none in it, it has read to the end of the
				// film, and there was none to be had.
				at, _, ok := fragmentStart(body, audio)
				if !ok && r.unread.Load() {
					return errUnread // or to where it could not read on
				}
				if !ok {
					m.locked(func() { m.dry(s, r, silentFrom(r.first)) })
					return errStopped
				}
				at -= float64(grid.shift())
				sound = span{at, at + fragmentLength(body, audio)}
				r.opened = true
				m.locked(func() {
					if s.header == nil {
						s.header = header
					}
				})
			}
			seg := max(cur, r.first)
			if converted {
				ms, stamp, ok := fragmentStart(body, video)
				if !ok {
					return errOddOutput
				}
				if move != 0 {
					setNumber(stamp, number(stamp)+move)
				}
				ms -= float64(grid.shift())
				var lead bool
				if seg, lead, err = latticeChunk(grid, r.first, cur, ms); err != nil {
					return err
				}
				if opens && m.heldUp(s, r, span{ms, ms + fragmentLength(body, video)}, sound, lead) {
					return errStopped
				}
				if lead {
					skip = true // the lead-in before the chunk that was asked for
					continue
				}
				skip = false
				short = seg+1 < len(grid.Cuts) && ms+fragmentLength(body, video) < float64(grid.Cuts[seg+1]-latticeSlackMs)
			} else {
				if ms, stamp, ok := fragmentStart(body, video); ok {
					ms -= float64(grid.shift())
					seg = grid.index(ms)
					if move != 0 {
						setNumber(stamp, number(stamp)+move)
					}
					if opens && m.heldUp(s, r, span{ms, ms + fragmentLength(body, video)}, sound, seg < r.first) {
						return errStopped
					}
				}
				if cur < 0 && seg < r.first {
					skip = true // the lead-in before the chunk that was asked for
					continue
				}
				skip = false
				// Chunk numbers never go back and never skip, whatever the
				// times say, so every chunk the list promises exists.
				switch {
				case cur < 0:
					seg = r.first
				case seg > cur+1:
					seg = cur + 1
				case seg < cur:
					seg = cur
				}
			}
			if seg != cur {
				if err := finish(); err != nil {
					return err
				}
				if r.quiet && over(seg) {
					return errStopped
				}
				if m.inChunk != nil {
					m.inChunk(r, seg)
				}
				if err := m.hold(s, r, seg); err != nil {
					return err
				}
				cur = seg
				if f, err = os.Create(r.file(cur) + ".tmp"); err != nil {
					return unwritten(name(), err)
				}
			}
			if _, err := f.Write(append(raw, body...)); err != nil {
				return unwritten(name(), err)
			}
		case "mdat":
			var to io.Writer = io.Discard
			if !skip && f != nil {
				to = f
			}
			if _, err = to.Write(raw); err == nil {
				_, err = io.CopyN(to, br, payload)
			}
			var path *os.PathError
			if errors.As(err, &path) && path.Op == "write" {
				return unwritten(name(), err)
			}
			if err != nil {
				return broken(err)
			}
			half = false
			if converted && f != nil && cur < len(grid.Cuts)-1 && !short {
				// One fragment is one chunk: this one is whole. (Not the
				// last chunk, which is whole when ffmpeg is done.)
				if err := finish(); err != nil {
					return err
				}
			}
		default:
			if _, err := io.CopyN(io.Discard, br, payload); err != nil {
				return broken(err)
			}
			r.trailer = r.trailer || typ == "mfra"
		}
	}
}

// broken is what an error in reading ffmpeg's output is when more of it had
// to come: when it simply ended, it broke off.
func broken(err error) error {
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return errBrokeOff
	}
	return err
}

// hold makes the reader wait before it takes chunk seg from ffmpeg, for as
// long as it is not wanted yet (see early). ffmpeg, finding nobody reading,
// waits too.
func (m *Manager) hold(s *session, r *run, seg int) error {
	var since time.Time // when the wait began, if there has been one
	for {
		m.mu.Lock()
		wait := m.early(s, r, seg)
		if wait && since.IsZero() {
			since = m.clock()
		}
		if !wait && !since.IsZero() {
			s.pace.waited(m.clock().Sub(since)) // not time the converter needed
		}
		r.held = wait
		m.mu.Unlock()
		if !wait {
			return nil
		}
		select {
		case <-r.stop:
			return errStopped
		case <-time.After(30 * time.Millisecond):
		}
	}
}

// early reports whether chunk seg is to be left for later: because it is
// far enough ahead of the viewer, or so that a film nobody may finish is
// not read, or converted, at the full speed of the PC. For that a run may
// make Burst seconds of film at once and then ReadRate seconds for each
// second of the clock.
//
// The viewer is at the chunk they were last given of this run, or at the one
// they are waiting for. That one and the one after it are never left for
// later. A run nobody has been given anything of, and nobody waits for (they
// asked for the header only, or have given up the jump it was started for),
// makes no more than its first two chunks. The caller holds the lock.
func (m *Manager) early(s *session, r *run, seg int) bool {
	at, upTo := r.last, m.upTo(s, r)
	for a := range s.asks {
		if a.n > at && a.n < upTo && a.live() {
			at = a.n
		}
	}
	switch {
	case at < r.first:
		return seg > r.first+1
	case seg <= at+1:
		return false
	case seg > at+m.ahead(s):
		return true
	}
	made := time.Duration(s.spec.Grid.Cuts[seg]-s.spec.Grid.Cuts[r.first]) * time.Millisecond
	return m.ReadRate > 0 && made > time.Duration(m.Burst)*time.Second+time.Duration(m.ReadRate)*m.clock().Sub(r.began)
}

// halt stops the session's ffmpeg, if any, and waits for it to be gone.
// The caller holds the lock; it is released while waiting. When halt
// returns the lock is held again, the session has no run, and no other
// stop is in progress for it. What the run had made is removed from the
// disk, unless the viewer was watching it: then it is kept for a while (see
// session.kept). If the disk would not take a chunk, the room is needed.
func (m *Manager) halt(s *session) {
	for s.halting != nil {
		// Someone else is stopping it: wait for them, then look again.
		stopping := s.halting
		m.mu.Unlock()
		<-stopping
		m.mu.Lock()
	}
	r := s.run
	if r == nil {
		return
	}
	s.run = nil
	if r.last >= r.first && !r.swept {
		s.kept = r
	}
	done := make(chan struct{})
	s.halting = done
	r.kill()
	inGap := m.inGap
	m.mu.Unlock()
	if inGap != nil {
		inGap()
	}
	over := m.over(r)
	m.mu.Lock()
	r.leftOver = !over && r.alive()
	s.halting = nil
	close(done)
	if r.why != nil && r.why.wantsRoom() {
		s.kept = nil
	}
	found, _ := os.ReadDir(s.dir)
	for _, f := range found {
		if dir := filepath.Join(s.dir, f.Name()); s.kept == nil || dir != s.kept.dir {
			os.RemoveAll(dir)
		}
	}
}

func (m *Manager) janitor() {
	defer m.done.Done()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
		}
		m.mu.Lock()
		for token, s := range m.sessions {
			switch idle := m.idle(s); {
			case idle > m.Forget:
				m.end(token, s)
			case idle > m.IdleStop && (s.run != nil || s.kept != nil):
				// Nobody is watching: stop, and give the disk space back. A
				// request that arrives while ffmpeg stops waits for that, so
				// what it then starts is not swept away here; or it is given
				// what is still there, and then that stays as well.
				m.halt(s)
				if !s.gone && m.idle(s) > m.IdleStop {
					s.kept = nil
					os.RemoveAll(s.dir)
				}
			}
		}
		m.mu.Unlock()
	}
}

// idle is how long nobody has wanted anything of a session. The caller
// holds the lock.
func (m *Manager) idle(s *session) time.Duration {
	for a := range s.asks {
		if a.live() {
			return 0
		}
	}
	return m.clock().Sub(s.lastReq)
}

// tail keeps the last part of what ffmpeg wrote to its error output, apart
// from the lines in which it reports what it was asked to report.
type tail struct {
	report func(line string) bool // is given every line, and says whether it was one of those; may be nil
	mu     sync.Mutex
	line   []byte // a line that has not come to its end yet
	b      []byte
	cut    bool // the beginning has been dropped
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, part := range bytes.SplitAfter(p, []byte("\n")) {
		t.line = append(t.line, part...)
		whole := bytes.HasSuffix(t.line, []byte("\n"))
		if !whole && len(t.line) <= 4096 {
			continue
		}
		if !whole || t.report == nil || !t.report(strings.TrimSpace(string(t.line))) {
			t.b = append(t.b, t.line...)
		}
		t.line = t.line[:0]
		if len(t.b) > 4096 {
			t.b, t.cut = t.b[len(t.b)-4096:], true
		}
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := append(bytes.Clone(t.b), t.line...)
	if t.cut {
		// Only whole lines: the first is likely cut off at its beginning,
		// and half a line says little (and half a path cannot be told from
		// a whole one by what removes paths, see Spec.said).
		_, rest, _ := bytes.Cut(b, []byte("\n"))
		b = rest
	}
	return strings.TrimSpace(string(b))
}

// said returns what ffmpeg wrote when a run of this film failed, with the
// folder the film is in taken out. ffmpeg names the file it was given in
// full; only the file's own name is let out of this package, into errors
// and the log, from where it may travel in a support bundle.
func (spec Spec) said(t *tail) string {
	text := strings.ReplaceAll(t.String(), spec.Path, filepath.Base(spec.Path))
	if dir := filepath.Dir(spec.Path); len(dir) > 1 {
		// And anything else it names in the same folder.
		text = strings.ReplaceAll(text, dir+string(filepath.Separator), "")
	}
	return text
}
