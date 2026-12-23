// Package hwprobe finds out what the graphics card in this PC can do for
// converting films, and writes it into a report.
//
// A graphics card can convert a film much faster than the processor. Whether it
// can be trusted to is another matter. The program cuts a converted film into
// chunks made by different runs of ffmpeg, and they only fit together if every
// run puts its key frames exactly where it is told and nowhere else, gives every
// frame the same time, and writes the same header. No maker of cards promises
// that, and nobody who works on this program has a card to try it on. So the
// owner's PC is asked: with the very commands a play would use, on short films
// the package makes itself.
//
// Run is the test. It takes about ten minutes, on a PC that can be used
// meanwhile, and changes nothing about how films are played. It decides nothing
// either: it writes down what happened. Judge puts a report into the words the
// page needs, and the people who build the next step read the report itself.
//
// Four things are certain whatever the card, its driver or ffmpeg do:
//
//   - Run comes back. Every process has a limit on when it must begin to answer,
//     one on when it must be done, and one on how long it may take to end after
//     it was killed. One that does not end even then is let go, and its card is
//     not touched again (process.go).
//   - There is a report, also when the PC goes down in the middle. It is on the
//     disk before every run that opens a card, with the name of that run in it.
//     Recover finds it when the program starts the next time (report.go).
//   - No command is made of anything but fixed words and numbers (words.go).
//   - The report does not say whose PC it came from (clean.go).
//
// The order of the runs is in order.go, and what is asked of each in checks.go.
// The whole design, with where every word of every command comes from, is
// docs/design/M4-hardware.md.
//
// What could be tried without a card was: the tests run the whole of it on a
// stand-in that turns the card's words into the processor's and can be told to
// make each of the mistakes the test is there to find. What a real card does
// with these words is not known. That is what this package is for.
package hwprobe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// Options is what a test needs to be told.
type Options struct {
	FFmpeg, FFprobe string // the two programs, as the server found them
	// WorkDir is for the test films, for which 500 MB have to be free. It is made
	// if it is missing. Dir is for the reports, in the data folder.
	WorkDir string
	Dir     string
	App     string // the program's version, for the report
	// Private are words that must not be in a report: the names of the sign-ins.
	// The names of the account and of the PC are looked for in any case.
	Private []string
	// Budget is the time after which no run is started any more; 0 means twelve
	// minutes. The checks of the last run are still made.
	Budget time.Duration
	// Progress is told of every step as it begins. It is called by the goroutine
	// that runs the test and should not take long. It may be nil.
	Progress func(Progress)
}

// Progress says how far a test has come. Steps is 0 while it is not known yet,
// which is during the first step.
type Progress struct {
	Stage       string // one of the fixed words in order.go
	Step, Steps int
}

const (
	usualBudget = 12 * time.Minute
	// roomForFilms has to be free on the disk before a test begins. The most that
	// lies in the work folder at one time is some 140 MB. (That is added up from
	// the sizes of the films. What a card writes without a ceiling is not known,
	// and 50 MB were taken for it.) The rest is for the PC, which does badly on a
	// disk that is full.
	roomForFilms = 500 << 20
	// roomForReports is the same for the disk with the reports: four of them, and
	// a fifth while it is being written.
	roomForReports = 5 * maxReport
)

var (
	// ErrNoConverter means that ffmpeg or ffprobe is missing, or that it ends
	// without saying its version. There is no report then.
	ErrNoConverter = errors.New("the converter does not start")
	// ErrSilent means that one of them is there, but did not answer in time. A
	// virus scanner that looks at it for the first time may be all that is wrong.
	ErrSilent = errors.New("the converter does not answer")
	// ErrNoRoom means that too little is free on a disk.
	ErrNoRoom = errors.New("there is not enough room on the disk")
	// ErrRunning means that a test is going on already: there is one card.
	ErrRunning = errors.New("the test is already running")
)

// Why a test is stopped: the server cancels it with one of these as the cause
// (context.WithCancelCause). A context that ends for any other reason is taken
// for the program being closed.
var (
	ErrFilmStarted = errors.New("someone started a film")
	ErrStopped     = errors.New("the owner stopped the test")
	ErrClosing     = errors.New("the program is closing")
)

// running keeps two tests from being made at once.
var running atomic.Bool

// Run makes the whole test and returns its report, also when it was cut short.
// It returns an error, and no report, only when there is nothing to report: the
// converter does not start or does not answer, a test is running already, a
// folder cannot be made, there is too little room on the disk, or the first
// report cannot be written.
//
// When ctx is cancelled the process that runs is killed, and Run comes back
// within seconds. Nobody who wants to play a film has to wait for that. But a
// program that is about to end has to: a test that ends together with the
// program looks as if it had taken the program down (see Recover).
func Run(ctx context.Context, o Options) (*Report, error) { return runTest(ctx, o, usual()) }

func runTest(ctx context.Context, o Options, b *bench) (*Report, error) {
	if !running.CompareAndSwap(false, true) {
		return nil, ErrRunning
	}
	defer running.Store(false)

	// The processes run in the work folder, so where the programs are must not
	// depend on that.
	for _, exe := range []*string{&o.FFmpeg, &o.FFprobe} {
		if *exe == "" {
			return nil, ErrNoConverter
		}
		full, err := filepath.Abs(*exe)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNoConverter, err)
		}
		*exe = full
	}
	for _, dir := range []*string{&o.WorkDir, &o.Dir} {
		full, err := filepath.Abs(*dir)
		if err == nil {
			err = os.MkdirAll(full, 0o700)
		}
		if err != nil {
			return nil, fmt.Errorf("the folder for the test of the graphics card: %w", err)
		}
		*dir = full
	}
	t := &test{ctx: ctx, o: o, b: b, budget: o.Budget, films: b.films(), has: map[string]bool{},
		cards:   map[string]*card{nvidia: {why: stopped}, intel: {why: stopped}},
		failing: map[string]int{}, ready: map[string]bool{}, made: map[string]*made{}, files: map[string]bool{}}
	if t.budget <= 0 {
		t.budget = usualBudget
	}
	t.order = b.order(t.films)
	t.watch = newWatcher(b.now)
	defer t.watch.stop()
	t.r = &Report{Version: Version, State: stateRunning, Started: b.now().UTC().Truncate(time.Second), PC: PC{System: b.system},
		Films: []Film{}, Runs: []*Entry{}, Comparisons: []*Comparison{}, NotTried: []NotTried{}, NotKnown: []string{}}
	found := within(b.limits.pc, b.names)
	if found == nil {
		// Windows did not say in time who is signed in. What the environment says
		// has to do.
		t.unknown("account-name")
		found = namesAtHand()
	}
	t.clean = newCleaner(append(found, o.Private...))
	t.r.PrivateWordsNotSearchable = t.clean.unsearchable
	t.r.App = t.clean.name(o.App)

	// Nothing is touched before it is certain that there is room, and a converter.
	for _, need := range []struct {
		dir  string
		room int64
	}{{o.WorkDir, roomForFilms}, {o.Dir, roomForReports}} {
		// (Where the system does not say how much is free, the test finds out.)
		if free, err := b.freeRoom(need.dir); err == nil && free < need.room {
			return nil, fmt.Errorf("%w: %d MB are free of the %d MB that are needed", ErrNoRoom, free>>20, need.room>>20)
		}
	}
	var err error
	if t.r.Converter.FFmpeg, err = t.version(o.FFmpeg); err != nil {
		return nil, err
	}
	if t.r.Converter.FFprobe, err = t.version(o.FFprobe); err != nil {
		return nil, err
	}
	Sweep(o.WorkDir)
	if err := Recover(o.Dir); err != nil {
		// The newest report cannot be read or not be written. If the disk is at
		// fault the next lines find that out as well.
		t.unknown("last-report")
	}
	if last, err := Latest(o.Dir); err == nil && last != nil {
		ended := last.Started.Add(time.Duration(last.TookMs) * time.Millisecond)
		t.r.SinceLastTestSec = max(0, int64(t.r.Started.Sub(ended).Seconds()))
	}
	if err := begin(o.Dir, t.r); err != nil {
		if noRoom(err) {
			err = errors.Join(ErrNoRoom, err)
		}
		return nil, fmt.Errorf("the report of the test of the graphics card: %w", err)
	}

	t.look()
	t.goThrough()
	t.finish()
	return t.r, nil
}

// goThrough does every step after the first.
func (t *test) goThrough() {
	work := make([]bool, len(t.order))
	t.step, t.steps = 1, 1
	for i, s := range t.order {
		if work[i] = t.anything(s); work[i] {
			t.steps++
		}
	}
	for i, s := range t.order {
		if work[i] {
			t.step++
			if t.anything(s) { // it may have been lost meanwhile
				t.progress(s.stage)
			}
		}
		for _, k := range s.tasks {
			t.do(k)
		}
	}
}

// look is the first step: what the converter can do, what PC this is, and
// whether the cards start at all.
func (t *test) look() {
	t.step = 1
	t.progress(stageLooking)
	c := &t.r.Converter
	c.Hwaccels = t.list("hwaccels", askHwaccels)
	c.Devices = t.list("devices", askDevices)
	if out, e := t.ask(t.o.FFmpeg, askEncoders, t.b.limits.ask); e.how == endedOK {
		c.Encoders = t.can(encoderNames(out))
	} else {
		t.unknown("encoders")
		t.guess = true
	}
	if out, e := t.ask(t.o.FFmpeg, askFilters, t.b.limits.ask); e.how == endedOK {
		c.Filters = t.can(filterNames(out))
	} else {
		t.unknown("filters")
		t.guess = true
	}
	t.lookAtPC()
	t.unknown("card-asleep-before-first-start", "vc1")
	t.save()

	// NVIDIA first: looking for Intel's graphics may wake the other card, and
	// then nobody would see how long that takes.
	t.openCard(nvidia)
	t.openCard(intel)
	if t.halted() == "" {
		// Only now, because it would have woken the card.
		t.rest(t.b.pause)
		t.lookAtCard("after opening")
	}
}

// rest waits, unless the test is stopped.
func (t *test) rest(d time.Duration) {
	select {
	case <-time.After(d):
	case <-t.ctx.Done():
	}
}

// openCard starts a vendor's card for the first time.
//
// An opening that is refused gets a second chance. Its words are partly guesses,
// and a test the owner has to repeat costs a new version of the program. Without
// the words that may be at fault, the report at least shows whether they were.
func (t *test) openCard(vendor string) {
	c := t.cards[vendor]
	first := openRun(vendor, "open", way{})
	switch why := t.halted(); {
	case t.lacks(parts(first.path, ordinary)[0]):
		c.why = notHere
	case vendor == intel && t.b.system != "windows":
		c.why = onlyWindows
	case why != "":
		c.why = why
	default:
		c.why = ""
	}
	if c.why != "" {
		t.notTried(first.id, c.why)
		return
	}
	e := t.open(first)
	ended := func(classes ...string) bool {
		return e != nil && e.Ended == endedFailed && slices.Contains(classes, e.Class)
	}
	switch {
	case vendor == nvidia && ended(ourWords):
		t.open(openRun(vendor, "open-plain", way{}))
	case vendor == nvidia && ended(refused, unknownClass):
		// The large distance between key frames is the word that is most of a
		// guess. This one is longer than every test film.
		if e = t.open(openRun(vendor, "open-500", way{keys: enoughHere})); e != nil && e.Ended == endedOK {
			c.keys = enoughHere
		} else if e != nil && e.Ended == endedFailed {
			t.open(openRun(vendor, "open-plain", way{}))
		}
	case vendor == intel && ended(ourWords, refused, didNotOpen, unknownClass):
		t.open(openRun(vendor, "open-plain", way{}))
	}
	switch {
	case e == nil:
		c.why = notWritten
	case e.Ended == wasCancelled:
		c.why = stopped
	case e.Ended == notStarted:
		c.why = noStart
	case e.Ended == wasStuck:
		c.why = cardStuck
	case e.Ended != endedOK:
		c.why = noCard
	}
	if c.why != "" || vendor != nvidia || t.halted() != "" {
		return
	}
	// Once more at once: the difference is what it costs to wake the card.
	switch again := t.open(openRun(vendor, "open-again", way{})); {
	case again == nil:
	case again.Ended == wasStuck:
		c.why = cardStuck
	case trouble(again, kindOpen):
		t.check(vendor)
	}
}

// finish ends the report.
func (t *test) finish() {
	t.lookAtCard("at the end")
	t.r.PC.PowerAtEnd = within(t.b.limits.pc, t.b.power)
	t.r.InFlight = nil
	skipped := func(why string) bool {
		return slices.ContainsFunc(t.r.NotTried, func(n NotTried) bool { return n.Why == why })
	}
	switch {
	case t.unwritten:
		t.r.State = stateUnwritten
	case t.lost:
		t.r.State = stateNoStart
	case t.cut || skipped(stopped):
		t.r.State = stateCancelled
		switch cause := context.Cause(t.ctx); {
		case errors.Is(cause, ErrFilmStarted):
			t.r.Cause = "film"
		case errors.Is(cause, ErrStopped):
			t.r.Cause = "owner"
		default:
			t.r.Cause = "closing"
		}
	case skipped(noTime):
		t.r.State = stateOutOfTime
	default:
		t.r.State = stateFinished
	}
	var left []string
	for name := range t.files {
		left = append(left, name)
	}
	t.drop(left...)
	if t.save() != nil {
		t.r.State = stateUnwritten
	}
	// Whatever could not be saved, the disk now says that the test is over.
	remove(t.o.Dir, []string{runningName})
}

// The converter about itself.

var plainName = regexp.MustCompile(`^[a-z0-9_-]+$`)

// version asks a program for its version. This is also how it is found out
// whether there is a program at all. It may take long over the answer the first
// time, while a virus scanner looks at it, and that is not the same as not being
// there.
func (t *test) version(exe string) (string, error) {
	var out []byte
	all, _ := t.start(proc{exe: exe, args: askVersion, whole: t.b.limits.version, out: func(_ time.Duration, b []byte) bool {
		out = append(out, b...)
		return false
	}})
	e := all[0]
	first, _, _ := strings.Cut(string(out), "\n")
	f := strings.Fields(first) // "ffmpeg version 8.1.3-Jellyfin Copyright (c) 2000-2026 ..."
	switch {
	case e.how == wasCancelled:
		return "", nil // the report will say that nothing was done
	case e.how == timeLimit, e.how == wasStuck, e.late:
		return "", fmt.Errorf("%w: asked for its version it ended with %q", ErrSilent, e.how)
	case e.how != endedOK, len(f) < 3, f[1] != "version":
		return "", fmt.Errorf("%w: asked for its version it ended with %q", ErrNoConverter, e.how)
	}
	return t.clean.name(f[2]), nil
}

// list reads one of the lists that is a headline and then a name on every line.
func (t *test) list(what string, words []string) []string {
	out, e := t.ask(t.o.FFmpeg, words, t.b.limits.ask)
	if e.how != endedOK {
		t.unknown(what)
		return nil
	}
	all := []string{}
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); plainName.MatchString(name) {
			all = append(all, name)
		}
	}
	return all
}

// encoderNames and filterNames read the two longer lists. They are made for
// people: a legend, then a line for each with some letters in front of the name:
//
//	V....D h264_nvenc           NVIDIA NVENC H.264 encoder (codec h264)
//	 .. scale_cuda        V->V       GPU accelerated video resizer
func encoderNames(out []byte) (all []string) {
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && strings.HasPrefix(f[0], "V") && plainName.MatchString(f[1]) {
			all = append(all, f[1])
		}
	}
	return all
}

func filterNames(out []byte) (all []string) {
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) >= 3 && strings.Contains(f[2], "->") && plainName.MatchString(f[1]) {
			all = append(all, f[1])
		}
	}
	return all
}

// ofInterest are parts of the names that go into the report.
var ofInterest = []string{"264", "265", "nvenc", "qsv", "amf", "cuda", "d3d11", "scale", "tonemap", "hwmap", "hwdownload", "vpp", "bwdif", "subtitles", "overlay"}

// can remembers what the converter has, and returns the part that is worth
// reporting.
func (t *test) can(names []string) []string {
	some := []string{}
	for _, n := range names {
		t.has[n] = true
		if slices.ContainsFunc(ofInterest, func(p string) bool { return strings.Contains(n, p) }) {
			some = append(some, n)
		}
	}
	return some
}

func (t *test) unknown(what ...string) {
	for _, w := range what {
		if !slices.Contains(t.r.NotKnown, w) {
			t.r.NotKnown = append(t.r.NotKnown, w)
		}
	}
}

// within asks for something that may take long or never come, and returns
// nothing when it did not come in time. Whatever goes wrong inside is no more
// than a missing answer: reading a PC must not take the program down.
func within[T any](limit time.Duration, ask func() T) (answer T) {
	got := make(chan T, 1)
	go func() {
		defer func() {
			if recover() != nil {
				var none T
				got <- none
			}
		}()
		got <- ask()
	}()
	select {
	case answer = <-got:
	case <-time.After(limit):
	}
	return answer
}
