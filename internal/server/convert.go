package server

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/playback"
)

// This file is where the decision to convert a film's picture (package
// playback) meets the converter that does it (package hls): what this PC's
// converter can do, the facts about a film's picture that a conversion
// starts from, and the settings one play is converted at.

// conversion is what the server keeps in memory for converting pictures.
type conversion struct {
	// What the converter on this PC was built to do. ffmpeg is asked in the
	// background (see askConverter), and nothing holds mu while it runs.
	mu      sync.Mutex
	known   bool          // ffmpeg has answered, and can is its answer
	can     hls.Abilities // nothing, until then
	asking  chan struct{} // closed when the ask under way ends; nil when none is
	askedAt time.Time     // when that ask began
	retryAt time.Time     // after a failed ask: not before this

	// Facts about films' pictures, kept while the program runs, the looks
	// at films that are under way, and the ones that failed a while ago.
	factMu    sync.Mutex
	facts     map[string]keptFacts   // by file
	looks     map[string]*factsLook  // by file and stamp
	lookFails map[string]lookFailure // by file
	factSlots chan struct{}
}

type keptFacts struct {
	stamp string
	facts hls.PictureFacts
}

// factsLook is one look at a film's picture. Every Play of the film while
// it runs waits for the same one.
type factsLook struct {
	done  chan struct{} // closed when facts and err are set
	facts hls.PictureFacts
	err   error
}

// lookFailure remembers that a look failed for a file as it was then.
type lookFailure struct {
	stamp string
	at    time.Time
	err   error
}

const (
	// maxFactLooks is how many films are looked at at once. A look is a few
	// short reads, so this is hardly ever reached.
	maxFactLooks = 2
	// lookRetryAfter is how long a failed look at a file is remembered:
	// long enough that pressing Play again and again does not keep the PC
	// reading a file it can make nothing of. It is far shorter than for a
	// failed search for cuts (cutRetryAfter), because here the film does
	// not play meanwhile, and it may only have been the disk that had a bad
	// moment.
	lookRetryAfter = time.Minute
	// maxKeptFacts bounds the memory the kept facts take.
	maxKeptFacts = 5000
	// abilityRetry is how long after ffmpeg could not be asked what it can
	// do it is asked again.
	abilityRetry = time.Minute
)

// How long things may take. (Variables so that tests need not wait as
// long, nor depend on how fast they run.)
var (
	// abilityAskLimit is how long ffmpeg is given to say what it can do.
	abilityAskLimit = 30 * time.Second
	// abilityWait is how long any request waits for that. It is counted
	// from when ffmpeg was asked, so that ten requests in a row do not wait
	// ten times.
	abilityWait = 2 * time.Second
	// playWait is how long a Play waits for that and for the look at the
	// film's picture, together.
	playWait = 20 * time.Second
	// factLookLimit is how long one look may take. It takes a moment,
	// except on a disk that has to wake up first. It is longer than anyone
	// waits for it: what it finds is there for the next Play.
	factLookLimit = 45 * time.Second
)

func newConversion() *conversion {
	return &conversion{facts: map[string]keptFacts{}, looks: map[string]*factsLook{}, lookFails: map[string]lookFailure{},
		factSlots: make(chan struct{}, maxFactLooks)}
}

// abilities says what this PC's converter can do. Until ffmpeg has said so
// itself that is nothing, and state tells why.
//
// ffmpeg is asked in the background, when the program starts (see
// askConverterSoon). No request ever runs it, or waits behind a lock while
// it runs: the program is large, and on a PC that is busy it can take its
// time, or hang. A request that comes while it is being asked waits a
// little for the answer (abilityWait) and is then answered from what is
// known. Should asking fail, nothing can be converted for now, and the
// first request a minute later has it asked again: a PC that was busy
// starting up must not lose conversion until the program is next started.
func (s *Server) abilities() (can hls.Abilities, state playback.ConverterState) {
	if s.ffmpeg == "" {
		return hls.Abilities{}, playback.ConverterLacks
	}
	c := s.helpers.convert
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.known && c.asking == nil && !time.Now().Before(c.retryAt) {
		s.askConverter()
	}
	if asking, wait := c.asking, time.Until(c.askedAt.Add(abilityWait)); asking != nil && wait > 0 {
		c.mu.Unlock()
		ctx, cancel := context.WithTimeout(s.ctx, wait)
		select {
		case <-asking:
		case <-ctx.Done():
		}
		cancel()
		c.mu.Lock()
	}
	switch {
	case c.known && c.can.CanConvert():
		return c.can, ""
	case c.known:
		return c.can, playback.ConverterLacks
	case c.asking != nil:
		return hls.Abilities{}, playback.ConverterAsked
	}
	return hls.Abilities{}, playback.ConverterSilent
}

// converterAnswers waits for the ask that is under way to end, for as long
// as the request it is for (see playWait), and says whether it did. A list
// is not held up that long, but whoever pressed Play would rather wait than
// be told that this PC does not know yet.
func (s *Server) converterAnswers(ctx context.Context) bool {
	c := s.helpers.convert
	c.mu.Lock()
	asking := c.asking
	c.mu.Unlock()
	if asking == nil {
		return true
	}
	select {
	case <-asking:
		return true
	case <-ctx.Done():
	case <-s.ctx.Done():
	}
	return false
}

// askConverter has ffmpeg asked what it can do (it is started twice, for a
// moment each) and the answer kept. It returns at once. The caller holds
// the lock on what it changes.
func (s *Server) askConverter() {
	if s.ctx.Err() != nil {
		return // the program is closing
	}
	c := s.helpers.convert
	done := make(chan struct{})
	c.asking, c.askedAt = done, time.Now()
	ffmpeg := s.ffmpeg
	s.background.Add(1)
	go func() {
		defer s.background.Done()
		ctx, cancel := context.WithTimeout(s.ctx, abilityAskLimit)
		can, err := hls.ReadAbilities(ctx, ffmpeg)
		cancel()
		if err != nil && s.ctx.Err() == nil {
			s.log.Printf("the converter could not be asked what it can do, so pictures are not converted for now: %s", s.pathless(err.Error()))
		}
		c.mu.Lock()
		if err == nil {
			c.known, c.can = true, can
		} else {
			c.retryAt = time.Now().Add(abilityRetry)
		}
		c.asking = nil
		c.mu.Unlock()
		close(done)
	}()
}

// askConverterSoon asks the converter what it can do when the program
// starts, so that the answer is usually there before anyone needs it.
func (s *Server) askConverterSoon() {
	c := s.helpers.convert
	c.mu.Lock()
	defer c.mu.Unlock()
	s.askConverter()
}

// limits says what this PC can do for one play: whether it can repackage
// and convert at all (and if not, why not), and how many pictures it is
// converting already for other viewers. u is the viewer the play is for;
// nil where the question is what a film would need on an idle PC, as the
// lists ask.
//
// How fast this PC converts has not been measured yet, so the decision
// starts from the safe settings (see playback.Limits.Speed).
func (s *Server) limits(u *User) playback.Limits {
	if s.hls == nil {
		return playback.Limits{NoConverter: true}
	}
	can, state := s.abilities()
	l := withConverter(playback.Limits{}, can, state)
	if u != nil {
		l.Busy = s.hls.Converting(u.SessionID)
	}
	return l
}

// withConverter fills in what a converter that can do this much is good for
// in a decision, state being why it can do nothing where it cannot.
//
// Turning HDR into normal colour is not built yet, so no ability to do it is
// claimed, and the decision says plainly that an HDR film cannot be
// converted here.
func withConverter(l playback.Limits, can hls.Abilities, state playback.ConverterState) playback.Limits {
	l.Convert, l.Converter = can.CanConvert(), state
	return l
}

// ableConverter can do everything a converter may be asked for. What would
// be decided with it is the most that ffmpeg's answer can change while it
// has not come (see version.undecided).
var ableConverter = hls.Abilities{X264: true, Basics: true, NVENC: true, QSV: true, AMF: true,
	Tonemapx: true, Zscale: true, Tonemap: true, Bwdif: true, Subtitles: true, Overlay: true}

// planOf decides how one copy of a film reaches a device: by the rules of
// package playback, and by whether the copy says how long it is (see
// withLength). The lists (judge) and Play both ask here, as they both ask
// preferred.
//
// A copy that does not say how long it is cannot be sent in chunks, and a
// converted picture is sent in chunks. So advice to convert it (a device
// that does not play 4K smoothly, a wish for a lighter picture) is dropped,
// as advice always is where it cannot be followed, and a copy that plays as
// it is goes on doing so.
func planOf(m playback.Media, durationMs int64, c *playback.Caps, w playback.Want, l playback.Limits) playback.Plan {
	p := playback.DecideFor(m, c, w, l)
	if durationMs <= 0 && p.Method == playback.Convert {
		l.Convert = false
		if q := playback.DecideFor(m, c, w, l); q.Playable != playback.No {
			p = q
		}
	}
	return withLength(p, durationMs)
}

// pictureFacts returns the facts about a film's picture that converting it
// starts from (see hls.PictureFacts), looking at the file the first time
// and keeping the answer for as long as the file stays the same. size and
// mtime are the file's own, as they are when it is asked for: a file that
// was replaced since the library last looked it over is looked at afresh.
//
// A look that failed is remembered for a while, as a failed search for cuts
// is: pressing Play again must not start the same doomed look, with every
// other film waiting behind it. One that was only cut short by the clock is
// not, since the disk may be awake by the next press.
func (s *Server) pictureFacts(ctx context.Context, fileID, path string, size, mtime int64) (hls.PictureFacts, error) {
	if s.ffprobe == "" {
		return hls.PictureFacts{}, errors.New("the file inspector is not installed")
	}
	stamp := fmt.Sprintf("%d-%d", size, mtime)
	c := s.helpers.convert
	c.factMu.Lock()
	if k, ok := c.facts[fileID]; ok && k.stamp == stamp {
		c.factMu.Unlock()
		return k.facts, nil
	}
	if f, ok := c.lookFails[fileID]; ok && f.stamp == stamp && time.Since(f.at) < lookRetryAfter {
		c.factMu.Unlock()
		return hls.PictureFacts{}, f.err // it failed a moment ago; it would fail again
	}
	key := fileID + " " + stamp
	look := c.looks[key]
	if look == nil {
		if s.ctx.Err() != nil {
			c.factMu.Unlock()
			return hls.PictureFacts{}, s.ctx.Err()
		}
		look = &factsLook{done: make(chan struct{})}
		c.looks[key] = look
		s.background.Add(1)
		go s.lookAtPicture(look, key, fileID, stamp, path)
	}
	c.factMu.Unlock()
	// The look belongs to no one request: a viewer who gives up leaves it
	// running for the next.
	select {
	case <-look.done:
		return look.facts, look.err
	case <-ctx.Done():
		return hls.PictureFacts{}, ctx.Err()
	}
}

// lookAtPicture runs one look, when its turn comes, and keeps what it finds.
func (s *Server) lookAtPicture(look *factsLook, key, fileID, stamp, path string) {
	defer s.background.Done()
	c := s.helpers.convert
	select {
	case c.factSlots <- struct{}{}:
		ctx, cancel := context.WithTimeout(s.ctx, factLookLimit)
		look.facts, look.err = hls.ProbePicture(ctx, s.ffprobe, path)
		if look.err != nil && ctx.Err() != nil {
			// It was cut short, by the clock or by the program closing.
			// Whatever ffprobe said last, that is not about the file.
			look.err = ctx.Err()
		}
		cancel()
		<-c.factSlots
	case <-s.ctx.Done():
		look.err = s.ctx.Err()
	}
	c.factMu.Lock()
	delete(c.looks, key)
	switch {
	case look.err == nil:
		if len(c.facts) >= maxKeptFacts {
			c.facts = map[string]keptFacts{} // each is found again when next needed
		}
		c.facts[fileID] = keptFacts{stamp: stamp, facts: look.facts}
		delete(c.lookFails, fileID)
	case !errors.Is(look.err, context.DeadlineExceeded) && !errors.Is(look.err, context.Canceled):
		// Old entries go when a new one comes.
		for id, f := range c.lookFails {
			if time.Since(f.at) >= lookRetryAfter {
				delete(c.lookFails, id)
			}
		}
		c.lookFails[fileID] = lookFailure{stamp: stamp, at: time.Now(), err: look.err}
	}
	c.factMu.Unlock()
	close(look.done)
}

// sizeFor is how large a film's picture is made at a setting whose frame is
// lines high. A picture that is no larger than that frame by the decision's
// own rule keeps its size, since that is what the viewer has been told:
// 1920x1088, say, which is how some files store 1080p, and which fitted by
// its height came out as 1906x1080. Only a larger picture has to be fitted,
// and how that is done is the converter's to say.
func sizeFor(f hls.PictureFacts, lines int) (w, h int) {
	// First as large as it is shown: the right way up, with square pixels.
	if w, h = f.Size(1 << 20); playback.Fits(w, h, lines) {
		return w, h
	}
	return f.Size(lines)
}

// shownAs is how large the picture is that a device gets when this one is
// converted as v says: the lines of the smallest frame that holds it, which
// is what people call its size (480p, 720p, 1080p), and its pixels. Both are
// 0 where the library does not know how large the film's own picture is.
//
// The frames are those pictures are converted to, and those the old small
// copies come in. A European DVD has 576 lines: called a 720p picture, it
// was taken for as good as a 4K copy that arrives at 1280x720.
func shownAs(t playback.Track, v playback.Video) (frame, pixels int) {
	if t.Width <= 0 || t.Height <= 0 {
		return 0, 0
	}
	w, h := t.Width*v.Height/t.Height, v.Height
	for _, frame = range []int{240, 288, 360, 480, 576, 720, 1080} {
		if playback.Fits(w, h, frame) {
			break
		}
	}
	return frame, w * h
}

// convertSpec works out how one film's picture is converted for one play:
// where it is cut, and the size and quality of the rung the decision
// picked.
func convertSpec(f hls.PictureFacts, v playback.Video) (hls.Grid, *hls.Convert, error) {
	if v.Rung < 1 || v.Rung > playback.NumRungs {
		return hls.Grid{}, nil, fmt.Errorf("the decision names setting %d, and there are %d", v.Rung, playback.NumRungs)
	}
	rung := playback.Ladder()[v.Rung-1]
	if rung.HalveFast && f.RateNum > 30*f.RateDen {
		// Every second picture is left out: the converted picture runs at
		// half the film's rate, and is cut by that rate's clock.
		if f.RateNum%2 == 0 {
			f.RateNum /= 2 // 50 becomes 25, 60000/1001 becomes 30000/1001
		} else {
			f.RateDen *= 2
		}
	}
	g, c := f.Lattice()
	if !g.Valid() {
		return hls.Grid{}, nil, errors.New("the film does not say enough about its picture's timing to be cut into chunks")
	}
	c.W, c.H = sizeFor(f, rung.Height)
	if c.W < 2 || c.H < 2 {
		return hls.Grid{}, nil, fmt.Errorf("the film gives its picture's size as %d by %d", f.Width, f.Height)
	}
	switch rung.Preset {
	case "veryfast":
		c.Preset = hls.VeryFast
	case "superfast":
		c.Preset = hls.SuperFast
	case "ultrafast":
		c.Preset = hls.UltraFast
	default:
		return hls.Grid{}, nil, fmt.Errorf("the decision names an effort %q that the converter does not know", rung.Preset)
	}
	c.MaxRateK = rung.MaxRate / 1000
	return g, &c, nil
}

// pictureOf fills in what the library knows about a film's picture beyond
// its format: how large it is, how many pictures a second it shows, and
// how it stores brightness and colour.
func pictureOf(t *playback.Track, width, height int, frameRate, colorTransfer, sideData string) {
	t.Width, t.Height = width, height
	t.FrameRate = frameRateOf(frameRate)
	t.Transfer = transferOf(colorTransfer)
	t.DoVi = doviOf(sideData)
}

// How a picture stores brightness, from the name ffprobe gives it.
func transferOf(colorTransfer string) string {
	switch colorTransfer {
	case "smpte2084":
		return playback.PQ
	case "arib-std-b67":
		return playback.HLG
	}
	return playback.SDR
}

// doviOf reads a picture's Dolby Vision profile from what the inspector
// noted about the track ("dovi:5"), 0 for none.
func doviOf(sideData string) int {
	for _, note := range strings.Split(sideData, ",") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(note), "dovi:"); ok {
			if n, err := strconv.Atoi(rest); err == nil && n > 0 && n < 100 {
				return n
			}
		}
	}
	return 0
}

// frameRateOf reads a frame rate as ffprobe writes it ("24000/1001", "25"),
// 0 where there is none.
func frameRateOf(text string) float64 {
	num, den, isRatio := strings.Cut(text, "/")
	a, err := strconv.ParseFloat(num, 64)
	if err != nil || a <= 0 {
		return 0
	}
	if !isRatio {
		return a
	}
	b, err := strconv.ParseFloat(den, 64)
	if err != nil || b <= 0 {
		return 0
	}
	return a / b
}

// planView is a decision as the page gets it: the decision itself, except
// that whether the film has sound is left open (null) for a file that has
// not been inspected, where the decision's "yes" is only a guess.
type planView struct {
	playback.Plan
	HasAudio *bool `json:"hasAudio"`
}

func viewOf(p playback.Plan, probed bool) planView {
	v := planView{Plan: p}
	if v.Reasons == nil {
		v.Reasons = []string{}
	}
	if v.Lost == nil {
		v.Lost = []string{}
	}
	if probed {
		v.HasAudio = &p.HasAudio
	}
	return v
}

// unplayable turns a decision into "this cannot be played here" for a
// reason found only when the film was about to be opened. What the
// decision said so far about why the original is not simply sent stays,
// with the new reason after it.
func unplayable(p playback.Plan, reason string) playback.Plan {
	return playback.Plan{Playable: playback.No, Method: playback.None, HasAudio: p.HasAudio, AudioTrack: p.AudioTrack,
		Reasons: append(append([]string{}, p.Reasons...), reason), Subtitles: playback.SubsNone, Lost: []string{}}
}
