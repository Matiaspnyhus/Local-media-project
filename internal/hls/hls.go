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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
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
	// Ahead is how many chunks past the last one asked for ffmpeg may get
	// before it is made to wait, and Behind how many already-watched chunks
	// are kept. Together they bound the disk space one viewer uses.
	Ahead, Behind int
	// ConvertAhead and ConvertBehind are the same two bounds for a film
	// whose picture is converted, in seconds of film: its chunks are
	// shorter, and how long they are differs from film to film. They are
	// tighter, because every second made ahead of the viewer costs the PC
	// real work that is wasted if the viewer jumps or stops.
	ConvertAhead, ConvertBehind int
	// ReadRate is how many times faster than playback a film is read ahead
	// of its viewer, and Burst how many seconds of it are read at full speed
	// first. This package sees to it, not ffmpeg, and what the viewer is
	// waiting for is not held back by it (see hold).
	ReadRate, Burst int
	Log             func(format string, args ...any)

	mu       sync.Mutex
	sessions map[string]*session
	turns    uint64 // counts uses of sessions, see session.turn
	// live holds every run whose ffmpeg has been started and is not yet
	// gone, whatever became of its session, so that closing the manager
	// can be sure to leave nothing running.
	live    map[*run]struct{}
	closed  bool
	stop    chan struct{}
	closing sync.Once
	done    sync.WaitGroup
	// Only tests set these three. clock is what time is measured by; a test
	// can put in one that it moves itself. inGap is called by halt at the
	// moment it has let go of the lock to wait for ffmpeg to stop, and
	// inChunk by slice at the moment a chunk has begun to arrive, before
	// more of it is read: they let a test make something else happen at
	// exactly that moment.
	clock   func() time.Time
	inGap   func()
	inChunk func(r *run, n int)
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
	spec    Spec
	dir     string
	gen     int // each ffmpeg run writes into its own folder
	run     *run
	lastReq time.Time
	// turn says in what order sessions were last used: a higher number is
	// more recent. The clock cannot say: on Windows it moves in steps of
	// several milliseconds, and sessions used within one step would tie.
	turn    uint64
	lastSeg int
	starts  int
	halting chan struct{} // not nil while a stop is in progress; closed when it is done
	gone    bool          // closed for good
	// quietFrom is the earliest chunk at which ffmpeg, started with the
	// sound, found no sound left in the film (0 if that has not happened).
	// Runs started there or later carry the picture alone. header is the
	// header of the first run that carried the sound, which is the one a
	// player must be given whatever is running: see wait.
	quietFrom int
	header    []byte
	// edit is what the first run's header gave as the tick of the picture's
	// clock that is shown first; edited says that there has been a first
	// run. Later runs are made to agree with it: see slice.
	edit   int64
	edited bool
	// pace is how fast the picture is being converted (see Manager.Pace).
	pace pacer
	// said holds what the log has been told about this film (see news).
	said map[string]bool
}

// A converted picture's bounds are kept in seconds, and here turned into
// numbers of chunks for the session's own step. For an untouched picture
// the numbers are the manager's, as they always were.

// ahead is how many chunks past the last one asked for ffmpeg may get
// before it is made to wait.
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
	cmd     *exec.Cmd
	dir     string
	began   time.Time     // when ffmpeg was started
	held    bool          // its reader is waiting for the viewer: see hold
	first   int           // the chunk this run was started for
	low     int           // the lowest chunk still on disk
	next    int           // chunks low..next-1 are complete
	header  bool          // the header is complete
	quiet   bool          // the film has sound but this run leaves it out
	ended   bool          // ffmpeg reached the end of the film
	stop    chan struct{} // closed to make the reader give up
	stopped sync.Once
	exited  chan struct{} // closed when ffmpeg is gone and its output read
	stderr  *tail
	wait    func() // waits for ffmpeg to be gone, once its output has been read
	trailer bool   // ffmpeg has written what it ends every output with; only its reader looks at this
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

// kill tells the run to end: the reader to give up and ffmpeg to die. It
// does not wait for either; exited says when both have happened.
func (r *run) kill() {
	r.stopped.Do(func() { close(r.stop) })
	r.cmd.Process.Kill()
}

// content waits for ffmpeg to be gone, once all it sent has been read, and
// says whether its exit status is that of a job done.
func (r *run) content() bool {
	r.wait()
	state := r.cmd.ProcessState
	return state != nil && state.Success()
}

// complete reports whether ffmpeg has sent all it was going to: it is
// content, or it says that something was wrong, as it may at the end of a
// damaged film, but has ended its output properly. It does that too when
// something on the PC asks it to end, wherever in the film it is by then:
// 255 says that it was asked.
func (r *run) complete() bool {
	return r.content() || r.trailer && r.cmd.ProcessState.ExitCode() != 255
}

func (r *run) file(n int) string {
	if n < 0 {
		return filepath.Join(r.dir, "init.mp4")
	}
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
		Ahead: 50, Behind: 20, ConvertAhead: 120, ConvertBehind: 60, ReadRate: 8, Burst: 60,
		Log: func(string, ...any) {}, sessions: map[string]*session{}, live: map[*run]struct{}{}, stop: make(chan struct{}), clock: time.Now}
	m.done.Add(1)
	go m.janitor()
	return m, nil
}

// Close stops every conversion and removes every chunk. When it returns no
// ffmpeg started by this manager is running, and none will be started.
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
			<-r.exited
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
	s.lastReq = time.Now()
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
	s := &session{spec: spec, dir: filepath.Join(m.root, token)}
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
	longest := 0.0
	for k := range g.Cuts {
		longest = max(longest, g.seconds(k))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-INDEPENDENT-SEGMENTS\n", int(longest+0.999))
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

func (m *Manager) wait(ctx context.Context, token string, n int) ([]byte, error) {
	deadline := time.Now().Add(30 * time.Second)
	launched := false
	again := false      // this request has started a run that broke off once more
	var unreadable *run // the run whose file for this request could not be read
	for {
		m.mu.Lock()
		s := m.sessions[token]
		if s == nil {
			m.mu.Unlock()
			return nil, ErrNoSession
		}
		m.touch(s)
		if n >= len(s.spec.Grid.Cuts) {
			m.mu.Unlock()
			return nil, ErrPastEnd
		}
		if n >= 0 {
			s.lastSeg = n
		}
		if stopping := s.halting; stopping != nil {
			// Its ffmpeg is being stopped at this moment, for another
			// request or because nobody was watching. Look again when that
			// is done; what this request needs depends on what comes next.
			m.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-stopping:
			}
			continue
		}
		r := s.run
		alive := r != nil && r.alive()
		if n < 0 && r != nil && r.quiet && s.header != nil {
			// What is running leaves the sound out, and its header says the
			// film has none. A player goes by the header it is given, so it
			// gets the one an earlier run made, with the sound in it.
			b := s.header
			m.mu.Unlock()
			return b, nil
		}
		lost := false
		if r != nil && (n < 0 && r.header && !r.quiet || n >= r.low && n < r.next) {
			if r != unreadable {
				p := r.file(n)
				m.mu.Unlock()
				// Read outside the lock. If the file is not there, go round
				// again: a restart may have removed it in the meantime, and
				// then there is a new run to look at.
				if b, err := os.ReadFile(p); err == nil {
					return b, nil
				}
				unreadable = r
				continue
			}
			// The same run still says it has the file, and the disk says
			// otherwise. Something outside this program removed it (a second
			// copy of the program clearing the folder as it starts, a
			// cleaning tool), and waiting will not bring it back.
			lost = true
		}
		// ffmpeg sends nothing until it has the first piece of every track.
		// Started with the sound at a point where the sound track has
		// already ended (in many films it stops a little before the picture
		// does), it reads to the end of the film and has sent nothing: it
		// ends having made no chunk, or says it cannot write the header.
		dry := r != nil && !alive && !r.quiet && s.spec.AudioTrack >= 0 && r.first > 0 && r.next == r.first &&
			n >= r.first && n < r.first+m.reach(s) &&
			(r.ended || strings.Contains(r.stderr.String(), "Cannot write moov atom before"))
		startAt := -1
		switch {
		case lost:
			// Make it again from here; the run's other files are likely
			// gone as well.
			startAt = n
			if n < 0 {
				startAt = r.first
			}
		case dry:
			// Start again here with the picture alone, which is what a
			// viewer who plays through to this point gets too, and remember
			// it for the next jump. This request may start ffmpeg twice.
			if s.quietFrom == 0 || r.first < s.quietFrom {
				s.quietFrom = r.first
			}
			startAt, launched = n, false
		case launched && !again && r != nil && !alive && r.first == n && r.why != nil && errors.Is(r.why, errBrokeOff):
			// The run this request started had begun to send the chunk, and
			// died: not the film's fault, most likely, but something on the
			// PC. Try once more before anybody is told.
			startAt, launched, again = n, false, true
		case n < 0:
			// The header was asked for and nothing is running: start at the
			// top, or where the stopped run began. The same when what is
			// running leaves the sound out and no run has yet made a header
			// with the sound in it.
			if r == nil || r.quiet {
				startAt = 0
			} else if !alive && !r.header {
				startAt = r.first
			}
		case r == nil || n < r.low || n >= r.next+m.reach(s) || !alive && !r.ended:
			// Not started, behind this run, too far ahead of it, or the run
			// was stopped: start ffmpeg at this chunk.
			startAt = n
		case !alive && n >= r.next:
			// The run finished and this chunk never appeared: the film is
			// shorter than its stated length.
			m.mu.Unlock()
			return nil, ErrPastEnd
		}
		if startAt >= 0 {
			if launched {
				// This request already started ffmpeg once. Either it failed,
				// or another request has since moved it.
				var err error = ErrSuperseded
				switch {
				case lost:
					err = s.spec.lost()
				case r != nil && !alive && r.first == startAt && r.why != nil:
					err = r.why
				}
				return nil, m.fail(s, err)
			}
			if err := ctx.Err(); err != nil {
				// Whoever asked has stopped waiting (a player that jumps
				// about drops one request for the next), so the converter
				// is left where it is for the request that is wanted.
				m.mu.Unlock()
				return nil, err
			}
			launched = true
			if err := m.launch(ctx, s, startAt); err != nil {
				return nil, m.fail(s, err)
			}
		}
		var exited chan struct{}
		if s.run != nil {
			exited = s.run.exited
		}
		m.mu.Unlock()
		if time.Now().After(deadline) {
			return nil, errors.New("the converter did not produce this part in time")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-exited:
			time.Sleep(20 * time.Millisecond)
		case <-time.After(30 * time.Millisecond):
		}
	}
}

// fail returns the error a request is answered with, once the log has been
// told of it. The caller holds the lock, and does so no longer afterwards.
func (m *Manager) fail(s *session, err error) error {
	news := s.news(err)
	m.mu.Unlock()
	if news {
		m.Log("%s", err)
	}
	return err
}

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
	a = append(a, "-i", spec.Path, "-map", "0:v:0", "-c:v", "copy")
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

// launch starts a fresh run at startSeg for the request ctx belongs to. The
// caller holds the lock; it is released while the old run stops.
func (m *Manager) launch(ctx context.Context, s *session, startSeg int) error {
	if c := s.spec.Convert; c != nil {
		if err := c.fits(s.spec.Grid); err != nil {
			return s.spec.notStarted(err)
		}
	}
	m.halt(s)
	// The lock was let go of. From here to the end it is held, so what is
	// true now stays true until the new run is in place.
	if s.gone {
		return ErrNoSession // closed meanwhile: nothing may be started for it
	}
	if err := ctx.Err(); err != nil {
		return err // given up meanwhile: the next request starts what it needs
	}
	os.RemoveAll(s.dir) // one run's chunks are never mixed with another's
	s.gen++
	spec := s.spec
	quiet := spec.AudioTrack >= 0 && s.quietFrom > 0 && startSeg >= s.quietFrom
	if quiet {
		spec.AudioTrack = -1 // no sound is left from here on: see wait
	}
	r := &run{dir: filepath.Join(s.dir, "run-"+strconv.Itoa(s.gen)), began: m.clock(), first: startSeg, low: startSeg, next: startSeg, quiet: quiet,
		stop: make(chan struct{}), exited: make(chan struct{}), stderr: &tail{}}
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return s.spec.notStarted(unwritten("its folder", err))
	}
	cmd := exec.Command(m.ffmpeg, args(spec, startSeg)...)
	hideWindow(cmd)
	cmd.Stderr = r.stderr
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return s.spec.notStarted(fmt.Errorf("%s: %w", filepath.Base(m.ffmpeg), reason(err)))
	}
	r.cmd = cmd
	r.wait = sync.OnceFunc(func() { cmd.Wait() })
	s.run = r
	s.starts++
	s.pace.restart()
	m.live[r] = struct{}{}
	go m.pump(s, r, out)
	return nil
}

// pump reads one run's output to its end and cuts it into chunks.
func (m *Manager) pump(s *session, r *run, out io.Reader) {
	err := m.slice(s, r, out)
	if err != nil {
		r.cmd.Process.Kill()
		io.Copy(io.Discard, out)
	}
	content, news := r.content(), false
	m.mu.Lock()
	r.ended = err == nil && content
	select {
	case <-r.stop: // stopped on purpose: nothing to report
	default:
		if !r.ended {
			ended := ""
			if err == nil || errors.Is(err, errBrokeOff) {
				ended = r.cmd.ProcessState.String() // ffmpeg's own doing, or somebody else's
			}
			r.why = s.spec.trouble(err, ended, s.spec.said(r.stderr))
			news = s.news(r.why)
		}
	}
	delete(m.live, r)
	m.mu.Unlock()
	if news {
		m.Log("%s", r.why)
	}
	close(r.exited)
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
//
// The chunk that is open when ffmpeg's output ends is whole only if ffmpeg
// got to the end of the film. If it died on the way, the chunk is as good
// as not begun: a player would take half of it for all of it.
func (m *Manager) slice(s *session, r *run, out io.Reader) error {
	br := bufio.NewReaderSize(out, 256<<10)
	grid := s.spec.Grid
	converted := s.spec.Convert != nil
	var header []byte
	var video videoTrack
	var move int64 // added to the time each fragment's picture is stamped with: see below
	var f *os.File
	cur, skip := -1, false
	half := false // an index has come, and its data has not
	name := func() string { return "chunk " + strconv.Itoa(cur) }
	finish := func() error {
		if f == nil {
			return nil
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
		for r.low < s.lastSeg-m.behind(s) && r.low < cur {
			os.Remove(r.file(r.low))
			r.low++
		}
		if converted {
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
				video = findVideo(body)
				// A player keeps the header it was given first and reads
				// every later chunk by it. One number in the header can
				// differ from run to run: the tick of the picture's clock
				// that is shown first (see videoTrack.edit), which depends on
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
			if typ == "moov" {
				err := os.WriteFile(r.file(-1)+".tmp", header, 0o600)
				if err == nil {
					err = os.Rename(r.file(-1)+".tmp", r.file(-1))
				}
				if err != nil {
					return unwritten("the header", err)
				}
				m.mu.Lock()
				r.header = true
				if !r.quiet && s.header == nil {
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
			seg := max(cur, r.first)
			if converted {
				ms, stamp, ok := fragmentStart(body, video)
				if !ok {
					return errOddOutput
				}
				if move != 0 {
					setNumber(stamp, number(stamp)+move)
				}
				var lead bool
				if seg, lead, err = latticeChunk(grid, r.first, cur, ms-float64(grid.shift())); err != nil {
					return err
				}
				if lead {
					skip = true // the lead-in before the chunk that was asked for
					continue
				}
				skip = false
			} else {
				if ms, stamp, ok := fragmentStart(body, video); ok {
					seg = grid.index(ms - float64(grid.shift()))
					if move != 0 {
						setNumber(stamp, number(stamp)+move)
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
			if converted && f != nil && cur < len(grid.Cuts)-1 {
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
// second of the clock. The chunk the viewer asked for last and the one
// after it are never left for later. The caller holds the lock.
func (m *Manager) early(s *session, r *run, seg int) bool {
	if seg <= s.lastSeg+1 {
		return false
	}
	if seg > s.lastSeg+m.ahead(s) {
		return true
	}
	made := time.Duration(s.spec.Grid.Cuts[seg]-s.spec.Grid.Cuts[r.first]) * time.Millisecond
	return m.ReadRate > 0 && made > time.Duration(m.Burst)*time.Second+time.Duration(m.ReadRate)*m.clock().Sub(r.began)
}

// halt stops the session's ffmpeg, if any, and waits for it to be gone.
// The caller holds the lock; it is released while waiting. When halt
// returns the lock is held again, the session has no run, and no other
// stop is in progress for it.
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
	done := make(chan struct{})
	s.halting = done
	r.kill()
	inGap := m.inGap
	m.mu.Unlock()
	if inGap != nil {
		inGap()
	}
	<-r.exited
	m.mu.Lock()
	s.halting = nil
	close(done)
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
		now := time.Now()
		for token, s := range m.sessions {
			idle := now.Sub(s.lastReq)
			switch {
			case idle > m.Forget:
				m.end(token, s)
			case idle > m.IdleStop && s.run != nil:
				// Nobody is watching: stop, and give the disk space back. A
				// request that arrives while ffmpeg stops waits for that, so
				// what it then starts is not swept away here.
				m.halt(s)
				if !s.gone {
					os.RemoveAll(s.dir)
				}
			}
		}
		m.mu.Unlock()
	}
}

// tail keeps the last part of what ffmpeg wrote to its error output.
type tail struct {
	mu  sync.Mutex
	b   []byte
	cut bool // the beginning has been dropped
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b, t.cut = t.b[len(t.b)-4096:], true
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := t.b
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
