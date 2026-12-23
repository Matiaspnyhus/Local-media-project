package hwprobe

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// bench is what the test stands on. usual gives the real one. The tests of this
// package change parts of it: smaller films, shorter waits, a kill that does
// nothing, a clock of their own. Nothing else is different then.
type bench struct {
	films  func() map[string]*film
	order  func(map[string]*film) []step // everything that is done after the first look
	system string                        // as Go calls it; Intel's path is for "windows" only
	start  func(*exec.Cmd) error
	kill   func(*os.Process) error
	now    func() time.Time
	used   func(t *test) time.Duration // how much of the time for the whole test is gone
	look   func() (PC, []string)       // the PC, and the names of what could not be read
	power  func() *Power
	names  func() []string
	smi    func() string // where nvidia-smi is; "" for nowhere
	// fullSpeed asks the system not to hold a process back, and freeRoom how much
	// is free on the disk a folder is on.
	fullSpeed func(*os.Process) error
	freeRoom  func(dir string) (int64, error)

	limits
	startLimit, stopLimit time.Duration

	// A speed run is measured for window, or for longWindow, beginning settle
	// after its first frame. ends is how long the beginning and the end of a long
	// one are.
	settle, window, longWindow, ends time.Duration
	// pause lets the card come to rest between its opening and the first look at
	// it with nvidia-smi. busyPause is how long is waited before a card is asked
	// again that said it was busy, and patience how long a program that would not
	// start is tried again.
	pause, busyPause, patience time.Duration
}

// limits is the table of 3.6; the five films have their own.
type limits struct {
	ask     time.Duration // the converter about itself
	version time.Duration // the first thing it is asked, which may be the first time in days that it runs
	early   time.Duration // the first output of anything that opens a card
	open    time.Duration
	speed   time.Duration
	long    time.Duration
	list    time.Duration // ffprobe
	like    time.Duration // a comparison
	still   time.Duration
	decode  time.Duration
	sample  time.Duration
	smi     time.Duration
	pc      time.Duration // everything that is read from the PC itself
}

func usual() *bench {
	return &bench{
		films:  usualFilms,
		order:  order,
		system: runtime.GOOS,
		start:  (*exec.Cmd).Start,
		kill:   (*os.Process).Kill,
		now:    time.Now,
		used:   func(t *test) time.Duration { return t.watch.awake(t.r.Started) },
		look:   lookAtPC,
		power:  powerNow,
		names:  names,
		smi:    findNvidiaSmi,

		fullSpeed: fullSpeed, freeRoom: freeRoom,
		limits: limits{ask: 10 * time.Second, version: time.Minute, early: 20 * time.Second, open: 30 * time.Second, speed: 25 * time.Second, long: 46 * time.Second,
			list: 15 * time.Second, like: 45 * time.Second, still: 20 * time.Second, decode: 20 * time.Second, sample: 15 * time.Second, smi: 5 * time.Second, pc: 10 * time.Second},
		startLimit: startLimit, stopLimit: stopLimit,
		settle: time.Second, window: 4 * time.Second, longWindow: 25 * time.Second, ends: 4 * time.Second,
		pause: 2 * time.Second, busyPause: 5 * time.Second, patience: 10 * time.Second,
	}
}

// test is one test while it runs. Everything in it belongs to the goroutine
// that runs the test.
type test struct {
	ctx    context.Context
	o      Options
	b      *bench
	r      *Report
	clean  *cleaner
	watch  *watcher
	budget time.Duration

	films map[string]*film
	order []step
	has   map[string]bool // the encoders and filters of this converter
	// guess says that one of its lists could not be read. Everything is taken to
	// be there then: the runs show soon enough what is not.
	guess bool
	cards map[string]*card
	// failing counts, for each family of runs, those that were trouble.
	failing map[string]int
	ready   map[string]bool // test films and samples that were made: well, or not
	made    map[string]*made
	files   map[string]bool // what lies in the work folder

	step, steps int
	// cut says that something was cancelled that had begun.
	cut bool
	// unwritten says that something could not be put on the disk, and lost that
	// the converter cannot be started any more. Either ends the test.
	unwritten, lost bool
	// vain is how often a second turn did not help either.
	vain int
}

// card is what is known of a vendor's card.
type card struct {
	why    string // why it cannot be used; "" when it can
	keys   int    // what stands after NVIDIA's -g; 0 for the usual
	checks int    // how often it was opened again to see whether it still answers
}

// made is a converted film that was made, for the checks that come later.
type made struct {
	id      string
	parts   []fragment
	header  int
	packets []packet
	right   bool // its key frames are where they should be
}

// The processes, and what they have to do with the test.

// start runs programs side by side. Every command of the test goes through here,
// except when NVIDIA's own program looks at the card. So this is the place that
// notices when the PC slept in the middle of something.
func (t *test) start(procs ...proc) (ended []outcome, slept bool) {
	before := t.watch.look()
	ended = make([]outcome, len(procs))
	var all sync.WaitGroup
	for i, p := range procs {
		all.Go(func() { ended[i] = t.b.process(t.ctx, t.o.WorkDir, p) })
	}
	all.Wait()
	slept = t.watch.look() != before
	t.r.Slept = t.r.Slept || slept
	for _, e := range ended {
		t.cut = t.cut || e.how == wasCancelled
	}
	return ended, slept
}

// startable is asked when the system did not start a program. It says whether
// programs start again after a while, as when something had the file open for a
// moment. If they do not, the converter was taken away or locked away (virus
// scanners do that), or the work folder was, and the test is over: whatever
// comes next would fail as well, and none of it would be about a card.
func (t *test) startable(p proc, e outcome) bool {
	if e.late {
		t.lost = true // it had a minute and a half
		return false
	}
	for began := time.Now(); t.ctx.Err() == nil; t.rest(t.b.patience / 10) {
		if e := t.b.process(t.ctx, t.o.WorkDir, proc{exe: p.exe, args: askVersion, whole: t.b.limits.version}); e.how != notStarted {
			return e.how != wasCancelled
		}
		if time.Since(began) > t.b.patience {
			t.lost = true
			break
		}
	}
	return false
}

// process runs a program that opens no card. It does so a second time when the
// first says nothing: when the PC slept in the middle of it, when it could not be
// started at that moment, or when it ran behind everything else the PC was doing
// and was not done in time. In the last case it gets its turn like any other
// program, and twice the time. But where that did not help twice, the PC is not
// busy: something hangs, and then nothing gets a second turn any more. job
// describes the process, and is asked again.
func (t *test) process(job func() proc) outcome {
	for try := 1; ; try++ {
		p := job()
		if try > 1 && p.quiet {
			p.quiet, p.whole = false, 2*p.whole
		}
		ended, slept := t.start(p)
		e := ended[0]
		var again bool
		switch {
		case e.how == notStarted:
			again = t.startable(p, e)
		case e.how == timeLimit:
			again = slept || p.quiet && t.vain < 2
			if try == 2 {
				t.vain++
			}
		default:
			again = slept && e.how != endedOK
		}
		if !again || try == 2 || t.halted() != "" {
			return e
		}
	}
}

// ask runs a program that is only there to answer, and returns what it wrote.
func (t *test) ask(exe string, args []string, limit time.Duration) (out []byte, e outcome) {
	e = t.process(func() proc {
		out = nil
		return proc{exe: exe, args: args, whole: limit, quiet: true, out: func(_ time.Duration, b []byte) bool {
			out = append(out, b...)
			return false
		}}
	})
	return out, e
}

// runs makes a run of the report, or several side by side, and enters them. It
// is nil when the report could not be written first. start describes the
// process of each. It is asked again when a run is repeated, which happens once,
// when the PC slept in the middle of it or it could not be started at that
// moment.
//
// Before a card is opened the report says so on the disk. If the card then
// takes the PC down, that report is what is left.
func (t *test) runs(all []run, start func(i int) proc) []*Entry {
	vendor := vendorOf(all[0].path)
	for try := 1; ; try++ {
		began := t.b.now().UTC().Truncate(time.Millisecond)
		procs := make([]proc, len(all))
		for i, r := range all {
			procs[i] = start(i)
			procs[i].exe, procs[i].args = t.o.FFmpeg, t.wordsOf(r)
		}
		if vendor != "" {
			if !t.mark(&Marker{ID: all[0].id, Vendor: vendor, Args: procs[0].args, Started: began}) {
				for _, r := range all {
					t.notTried(r.id, notWritten)
				}
				return nil
			}
		}
		ended, slept := t.start(procs...)
		again, stuck := slept, false
		var entries []*Entry
		for i, r := range all {
			entries = append(entries, t.enter(r, procs[i].args, began, ended[i], slept))
			stuck = stuck || ended[i].how == wasStuck
			if ended[i].heldBack {
				t.unknown(r.id) // it was made like any other then, and shows nothing
			}
		}
		t.r.InFlight = nil
		t.save()
		if i := slices.IndexFunc(ended, func(e outcome) bool { return e.how == notStarted }); i >= 0 {
			again = t.startable(procs[i], ended[i])
		}
		if !again || stuck || try == 2 || t.halted() != "" {
			return entries
		}
	}
}

// wordsOf is a run's command, as it is given to this card.
func (t *test) wordsOf(r run) []string {
	keys := 0
	if c := t.cards[vendorOf(r.path)]; c != nil {
		keys = c.keys
	}
	return r.words(keys)
}

// enter puts a run into the report.
func (t *test) enter(r run, args []string, began time.Time, e outcome, slept bool) *Entry {
	lines := e.said.lines()
	n := &Entry{ID: r.id, Args: args, Started: began, StartMs: e.start.Milliseconds(), TookMs: e.took.Milliseconds(), Ended: e.how, Exit: e.exit,
		Slept: slept, Class: classOf(e.how, lines), Bytes: e.bytes}
	n.Said, n.Removed = t.clean.said(lines, e.how == endedOK)
	if e.first >= 0 {
		n.FirstOutputMs = ms(e.first)
	}
	t.r.Runs = append(t.r.Runs, n)
	return n
}

func ms(d time.Duration) *int64 {
	v := d.Milliseconds()
	return &v
}

// mark writes the report with the run that is about to open a card. If that
// cannot be done the run is not made, and the test ends: what the run would find
// out could not be kept, and a crash could not be explained.
func (t *test) mark(m *Marker) bool {
	t.r.InFlight = m
	if t.save() == nil {
		return true
	}
	t.r.InFlight = nil
	t.unwritten = true
	return false
}

// save writes the report as it is now. When that fails after a run, the disk
// still has the one before, without that run. The next one holds everything
// again, if there is one that can be written.
func (t *test) save() error {
	t.r.TookMs = max(0, t.b.now().Sub(t.r.Started).Milliseconds())
	return write(t.o.Dir, t.r)
}

// Going through the order.

// halted says why nothing more is to be started, or "".
func (t *test) halted() string {
	switch {
	case t.unwritten:
		return notWritten
	case t.lost:
		return noStart
	case t.ctx.Err() != nil:
		return stopped
	case t.b.used(t) >= t.budget:
		return noTime
	}
	return ""
}

// whyNot says why a task cannot be done, or "". What could never be done here
// comes before what there was no time for. ahead asks it of a task whose turn
// has not come.
func (t *test) whyNot(k task, ahead bool) string {
	if slices.ContainsFunc(k.parts, t.lacks) {
		return notHere
	}
	if k.vendor != "" {
		if why := t.cards[k.vendor].why; why != "" {
			return why
		}
	}
	if len(k.serves) > 0 && !slices.ContainsFunc(k.serves, func(v string) bool { return t.cards[v].why == "" }) {
		return t.cards[k.serves[0]].why
	}
	if len(k.runs) > 0 && t.failing[k.runs[0].family()] >= mostFailures {
		return pathGone
	}
	if k.film != nil {
		if well, tried := t.ready[k.film.id]; tried && !well {
			return noFilm
		}
	}
	if why := t.halted(); why != "" || ahead {
		return why
	}
	if k.unless != nil {
		return k.unless(t)
	}
	return ""
}

// lacks says whether the converter is known to be without an encoder or a
// filter.
func (t *test) lacks(part string) bool { return !t.has[part] && !t.guess }

// anything says whether there is something to do in a step.
func (t *test) anything(s step) bool {
	return slices.ContainsFunc(s.tasks, func(k task) bool { return t.whyNot(k, true) == "" })
}

func (t *test) do(k task) {
	if why := t.whyNot(k, false); why != "" {
		for _, r := range k.runs {
			t.notTried(r.id, why)
		}
		return
	}
	from := len(t.r.Runs)
	k.do(t)
	t.drop(k.drops...)
	if k.vendor != "" {
		t.settle(k, t.r.Runs[from:])
	}
	t.save()
}

func (t *test) notTried(id, why string) {
	t.r.NotTried = append(t.r.NotTried, NotTried{ID: id, Why: why})
}

func (t *test) progress(stage string) {
	if t.o.Progress != nil {
		t.o.Progress(Progress{Stage: stage, Step: t.step, Steps: t.steps})
	}
}

// mostFailures is how often the runs of one family may be trouble before no
// more of them are made.
const mostFailures = 3

// trouble says whether a run ended in a way that puts the card itself in doubt:
// it was in a bad state, it did not come back in time, or it failed for a reason
// nobody knows. (A card that cannot decode a format is expected to say so, and
// not all its ways of saying it are known.)
func trouble(e *Entry, k kind) bool {
	switch e.Ended {
	case noOutput, timeLimit, tooMuch:
		return true
	case endedFailed:
		return e.Class == badState || e.Class == unknownClass && k != kindDecode
	}
	return false
}

// settle looks at how the runs of a task went and decides whether the card is
// still to be used. After trouble the card is opened once more. If it does not
// answer, nothing more is tried with it. If it does, the card is well and the
// way it was used is in doubt: after three times that path is left alone, and
// the vendor's other path goes on.
func (t *test) settle(k task, entries []*Entry) {
	last := map[string]*Entry{} // of a run that was repeated, the later one counts
	for _, e := range entries {
		if e.Ended == wasStuck {
			t.cards[k.vendor].why = cardStuck
			return
		}
		last[e.ID] = e
	}
	for _, e := range last {
		if trouble(e, k.runs[0].kind) {
			t.failing[k.runs[0].family()]++
			t.check(k.vendor)
			return
		}
	}
}

// check opens a card again to see whether it still answers. "Busy" is an answer,
// and may be over in a moment: something else, such as a game that starts, had all
// of the card. So a busy card is asked once more after a few seconds.
func (t *test) check(vendor string) {
	c := t.cards[vendor]
	open := func() *Entry {
		r := openRun(vendor, "open-check", way{})
		if c.checks++; c.checks > 1 {
			r.id += "-" + strconv.Itoa(c.checks)
		}
		return t.open(r)
	}
	busy := func(e *Entry) bool { return e != nil && e.Ended == endedFailed && e.Class == busyCard }
	e := open()
	if busy(e) {
		t.rest(t.b.busyPause)
		if t.halted() == "" {
			e = open()
		}
	}
	switch {
	case e == nil || e.Ended == endedOK || e.Ended == wasCancelled || e.Ended == notStarted:
	case e.Ended == wasStuck:
		c.why = cardStuck
	case busy(e):
		c.why = cardBusy
	default:
		c.why = cardGone
	}
}

// What the runs are.

// open is an opening run. Right are 48 frames with a key frame at the beginning
// and one where it was asked for.
func (t *test) open(r run) *Entry {
	var frames int
	var keys []int64
	all := t.runs([]run{r}, func(int) proc {
		frames, keys = 0, nil
		l := &liner{}
		return proc{early: t.b.early, whole: t.b.open, out: func(_ time.Duration, b []byte) bool {
			l.add(b, func(line string) {
				if at, key, ok := frameLine(line); ok {
					frames++
					if key {
						keys = append(keys, at)
					}
				}
			})
			return false
		}}
	})
	if all == nil {
		return nil
	}
	e := all[0]
	e.Frames = frames
	for _, k := range keys {
		e.KeysMs = append(e.KeysMs, filmMs(k))
		if k != 0 && k != openKey {
			e.ExtraMs = append(e.ExtraMs, filmMs(k))
		}
	}
	for _, k := range []int64{0, openKey} {
		if e.Ended == endedOK && !slices.Contains(keys, k) {
			e.MissingMs = append(e.MissingMs, filmMs(k))
		}
	}
	t.save()
	return e
}

// convert makes a converted film and checks everything about it that can be
// checked without looking at the pictures.
func (t *test) convert(r run) {
	var in *arriving
	limit := r.film.runLimit
	if vendorOf(r.path) == "" {
		// No card hangs here, and everything a card makes is held against this.
		limit *= 2
	}
	all := t.runs([]run{r}, func(int) proc {
		in = newArriving()
		return proc{early: t.b.early, whole: limit, out: func(at time.Duration, b []byte) bool {
			in.add(at, b)
			return false
		}}
	})
	if all == nil {
		return
	}
	e := all[0]
	in.finish(time.Duration(e.TookMs) * time.Millisecond)
	first := 0 // the chunk a viewer would be sent
	if r.kind == kindJump {
		first = 1 // what comes before the cut is thrown away
	}
	if len(in.parts) > first {
		e.FirstChunkMs = ms(in.parts[first].at)
	}
	if in.header > 0 {
		e.HeaderBytes, e.Header = in.header, in.headerSum()
	}
	if e.Ended != endedOK {
		return
	}
	m := &made{id: r.id, parts: in.parts, header: in.header}
	if err := t.put(fileOf(r.id), in.data); err != nil {
		e.Unread = notWritten
		return
	}
	out, ended := t.ask(t.o.FFprobe, packetWords(fileOf(r.id)), t.b.list)
	packets, ok := readPackets(out)
	if ended.how != endedOK || !ok {
		if e.Unread = ended.how; e.Unread == endedOK {
			e.Unread = endedFailed // it ended well and said nothing one can read
		}
		return
	}
	m.packets = packets
	if out, ended := t.ask(t.o.FFprobe, marksWords(fileOf(r.id)), t.b.list); ended.how == endedOK {
		e.Marks = readMarks(out)
	}
	e.Frames = len(packets)
	e.KeysMs, e.MissingMs, e.ExtraMs, e.LeadOK = keyFrameCheck(r.film, r.kind == kindJump, packets)
	m.right = len(e.MissingMs) == 0 && len(e.ExtraMs) == 0 && (e.LeadOK == nil || *e.LeadOK)
	order := inOrder(packets)
	e.OrderOK = &order
	e.AverageKbit, e.HighestKbit = bitRates(packets)
	if r.path != software {
		same := software + "/" + r.film.id + "/whole"
		if r.kind == kindJump {
			same = software + "/" + r.film.id + "/jump"
		}
		if with := t.made[same]; with != nil {
			same, at := sameTimes(packets, with.packets)
			if e.TimesSame = &same; !same {
				e.FirstDifferenceMs = &at
			}
		}
	}
	t.made[r.id] = m
}

// likeProcessor compares a converted film with the processor's. A jump begins a
// little before its chunk, and those frames are left out.
func (t *test) likeProcessor(r run) {
	m, with := t.made[r.id], t.made[software+"/"+r.film.id+"/whole"]
	if m == nil || with == nil {
		return
	}
	skip, wanted, from := 0, len(with.packets), r.film.cuts[0]
	if r.kind == kindJump {
		skip = leadFrames(r.film, m.packets)
		wanted -= leadFrames(r.film, with.packets)
		from = r.film.cuts[r.film.jump]
	}
	c := t.compare(r.id+":picture", with.id, samePictureWords(fileOf(m.id), fileOf(with.id)), skip, wanted)
	if c != nil && c.Frames > 0 && !c.close() {
		t.still(r, with, from+filmMs(int64(c.LowestFrame)), c.Lowest)
	}
}

// maxStill is the most a still may take. They are some 10 KB. One that is much
// larger shows nothing but noise, and the numbers say that as well.
const maxStill = 64 << 10

// still keeps a small picture of where a card's film was furthest from the
// processor's, both side by side. Numbers say that two pictures differ, and a
// person has to see how. There is one for each path and film, of the run in which
// it was worse.
func (t *test) still(r run, with *made, ms int64, like float64) {
	of := r.path + "/" + r.film.id
	at := slices.IndexFunc(t.r.Stills, func(s Still) bool { return s.Of == of })
	if at >= 0 && t.r.Stills[at].Like <= like {
		return
	}
	picture, e := t.ask(t.o.FFmpeg, stillWords(fileOf(r.id), fileOf(with.id), ms+outputOffsetMs), t.b.limits.still)
	if e.how != endedOK || !bytes.HasPrefix(picture, []byte("\xff\xd8")) || len(picture) > maxStill {
		return
	}
	s := Still{Of: of, Run: r.id, AtMs: ms, Like: like, JPEG: picture}
	if at >= 0 {
		t.r.Stills[at] = s
	} else {
		t.r.Stills = append(t.r.Stills, s)
	}
}

// join puts two runs of a path together at the cut the second one was made for,
// as a viewer gets them who jumps there, and looks at the second before the cut
// and the second after it.
func (t *test) join(r run) {
	whole, jump, with := t.made[r.path+"/"+r.film.id+"/whole"], t.made[r.id], t.made[software+"/"+r.film.id+"/whole"]
	if whole == nil || jump == nil || with == nil || !whole.right || !jump.right || len(whole.parts) < r.film.jump || len(jump.parts) < 2 {
		return
	}
	a, err := os.ReadFile(filepath.Join(t.o.WorkDir, fileOf(whole.id)))
	b, err2 := os.ReadFile(filepath.Join(t.o.WorkDir, fileOf(jump.id)))
	if err != nil || err2 != nil {
		return
	}
	both := slices.Clone(a[:whole.header])
	for _, p := range whole.parts[:r.film.jump] {
		both = append(both, a[p.from:p.to]...)
	}
	for _, p := range jump.parts[1:] {
		both = append(both, b[p.from:p.to]...)
	}
	if t.put(joinFile(r), both) != nil {
		return
	}
	from, to := joinSpan(r.film)
	t.compare(r.id+":join", with.id, joinWords(joinFile(r), fileOf(with.id), r.film), 0, between(with.packets, from, to))
}

// likeSource compares a converted film with the test film it was made from.
func (t *test) likeSource(id string) {
	m := t.made[id]
	name := id + ":source"
	if m == nil || slices.ContainsFunc(t.r.Comparisons, func(c *Comparison) bool { return c.ID == name }) {
		return
	}
	f := t.films[strings.Split(id, "/")[1]]
	t.compare(name, f.id, sourceWords(fileOf(id), f), 0, f.frames)
}

// compare holds two pictures against each other, frame by frame. It is nil when
// the test was stopped meanwhile.
func (t *test) compare(id, with string, words []string, skip, wanted int) *Comparison {
	var all []likeness
	e := t.process(func() proc {
		p := proc{exe: t.o.FFmpeg, args: words, whole: t.b.like, quiet: true}
		all, p.out = nil, likenesses(&all)
		return p
	})
	if e.how == wasCancelled {
		return nil
	}
	c := &Comparison{ID: id, With: with, Wanted: wanted, Ended: e.how, Class: classOf(e.how, e.said.lines())}
	if e.how != endedOK {
		c.Said, c.Removed = t.clean.said(e.said.lines(), false)
	}
	all = all[min(skip, len(all)):]
	c.Frames = len(all)
	c.Average, c.Y, c.U, c.V, c.Lowest, c.LowestFrame = summary(all)
	t.r.Comparisons = append(t.r.Comparisons, c)
	return c
}

// likenesses reads what a comparison says of every frame.
func likenesses(all *[]likeness) func(time.Duration, []byte) bool {
	l := &liner{}
	return func(_ time.Duration, b []byte) bool {
		l.add(b, func(line string) {
			if x, ok := likenessLine(line); ok {
				*all = append(*all, x)
			}
		})
		return false
	}
}

func summary(all []likeness) (average, y, u, v, lowest float64, at int) {
	if len(all) == 0 {
		return
	}
	lowest = math.Inf(1)
	for i, l := range all {
		average, y, u, v = average+l.all, y+l.y, u+l.u, v+l.v
		if l.all < lowest {
			lowest, at = l.all, i
		}
	}
	n := float64(len(all))
	return *round2(average / n), *round2(y / n), *round2(u / n), *round2(v / n), *round2(lowest), at
}

// speed measures how fast one run goes, or several at once.
func (t *test) speed(all ...run) {
	long := all[0].kind == kindLong
	window, limit := t.b.window, t.b.limits.speed
	if long {
		window, limit = t.b.longWindow, t.b.limits.long
	}
	arrived := make([][]arrival, len(all))
	looks := make(chan cardLook, 1)
	looking := false
	entries := t.runs(all, func(i int) proc {
		arrived[i] = nil
		l := &liner{}
		return proc{early: t.b.early, whole: limit, fullSpeed: all[i].way.fullSpeed, out: func(at time.Duration, b []byte) bool {
			now := float64(at) / float64(time.Millisecond)
			l.add(b, func(line string) {
				if n, key, ok := frameLine(line); ok {
					arrived[i] = append(arrived[i], arrival{n, now, key})
				}
			})
			if len(arrived[i]) == 0 {
				return false
			}
			since := at - time.Duration(arrived[i][0].atMs*float64(time.Millisecond))
			if long && !looking && since > t.b.settle+window/2 && t.lookNow(all[0].path) {
				looking = true
				go func() { looks <- t.nvidiaSmi("during the long run") }()
			}
			// A look that has begun is waited for: the card is asked nothing
			// that the report on the disk does not account for.
			return since >= t.b.settle+window && (!looking || len(looks) > 0)
		}}
	})
	if looking {
		t.saw(<-looks)
	}
	for i, e := range entries {
		seen := arrived[i]
		if len(seen) == 0 {
			continue
		}
		e.Frames = len(seen)
		e.MissingMs, e.ExtraMs = speedKeys(seen)
		first := int64(seen[0].atMs)
		e.FirstFrameMs = &first
		if e.Ended != endedOK {
			continue
		}
		from := first + t.b.settle.Milliseconds()
		to := from + window.Milliseconds()
		e.Speed = speedIn(seen, from, to)
		if long {
			e.SpeedFirst4s = speedOver(seen, from, from+t.b.ends.Milliseconds())
			e.SpeedLast4s = speedOver(seen, to-t.b.ends.Milliseconds(), to)
		}
	}
}

// lookNow says whether nvidia-smi is to look at the card in the middle of this
// path's long run: that of the whole path, or of the other if that is all there
// is.
func (t *test) lookNow(path string) bool {
	return t.b.smi() != "" && (path == nvidiaFull || path == nvidiaEncode && !worthwhile(t.r, nvidiaFull, "hdr"))
}

// decode finds out whether a card decodes a format.
func (t *test) decode(r run, vendor string) {
	if !t.makeSample(r.sample) {
		t.notTried(r.id, noFilm)
		return
	}
	var all []likeness
	entries := t.runs([]run{r}, func(int) proc {
		all = nil
		return proc{whole: t.b.limits.decode, out: likenesses(&all)}
	})
	if entries == nil || !done(entries[0]) {
		return // the card was not asked
	}
	d := Decoded{Sample: r.sample.id, Frames: len(all), Class: entries[0].Class}
	d.Average, _, _, _, _, _ = summary(all)
	d.OnCard = entries[0].Ended == endedOK && d.Frames >= decodedFrames && d.Average >= decodedAverage
	if t.r.Decoding == nil {
		t.r.Decoding = map[string][]Decoded{}
	}
	t.r.Decoding[vendor] = append(t.r.Decoding[vendor], d)
}

// Files.

// makeFilm makes one of the five films and looks whether it came out as it is
// described in films.go.
func (t *test) makeFilm(f *film) {
	n := t.makeFile(f.id, f.file, makeWords(f.source(), f.encode, f.file), f.makeLimit)
	if n == nil {
		return
	}
	if n.Made {
		out, e := t.ask(t.o.FFprobe, timesWords(f.file), t.b.list)
		if e.how == wasCancelled {
			return
		}
		at, ok := readTimes(out)
		n.AsExpected = ok && e.how == endedOK && len(at) == f.frames && slices.Min(at) == f.first && slices.Max(at) == f.last
		if e.how != endedOK {
			n.Ended = e.how
		}
	}
	t.ready[f.id] = n.AsExpected
	t.r.Films = append(t.r.Films, *n)
}

// makeSample makes one of the tiny films, the first time it is asked for.
func (t *test) makeSample(s sample) bool {
	if well, tried := t.ready[s.file()]; tried {
		return well
	}
	n := t.makeFile(s.id, s.file(), makeWords(s.source(), s.encode, s.file()), t.b.limits.sample)
	if n == nil {
		return false
	}
	n.AsExpected = n.Made // nothing is asked of it but that it is there
	t.ready[s.file()] = n.Made
	t.r.Films = append(t.r.Films, *n)
	return n.Made
}

// makeFile is nil when the test was stopped meanwhile.
func (t *test) makeFile(id, file string, words []string, limit time.Duration) *Film {
	t.files[file] = true
	e := t.process(func() proc { return proc{exe: t.o.FFmpeg, args: words, whole: limit, quiet: true} })
	if e.how == wasCancelled {
		return nil
	}
	n := &Film{ID: id, TookMs: e.took.Milliseconds(), Class: classOf(e.how, e.said.lines())}
	if n.Class == diskFull {
		t.unwritten = true // there will be no room for the next file either
	}
	n.Said, n.Removed = t.clean.said(e.said.lines(), e.how == endedOK)
	if st, err := os.Stat(filepath.Join(t.o.WorkDir, file)); err == nil && e.how == endedOK {
		n.Bytes = st.Size()
	}
	if n.Made = n.Bytes > 0; !n.Made {
		n.Ended = e.how
	}
	return n
}

// put writes a file into the work folder. When the disk is full the test is over:
// nothing that comes later could be kept either.
func (t *test) put(name string, b []byte) error {
	t.files[name] = true
	err := os.WriteFile(filepath.Join(t.o.WorkDir, name), b, 0o600)
	if noRoom(err) {
		t.unwritten = true
	}
	return err
}

// drop removes files that nothing needs any more.
func (t *test) drop(names ...string) {
	var mine []string
	for _, n := range names {
		if t.files[n] {
			mine = append(mine, n)
			delete(t.files, n)
		}
	}
	remove(t.o.WorkDir, mine)
}

// remove removes files by name. Windows does not let go of a file while a
// process has it open, and one that was just killed may have it for a moment
// longer, so what cannot be removed at once is tried again for a while.
func remove(dir string, names []string) {
	for began := time.Now(); len(names) > 0; time.Sleep(50 * time.Millisecond) {
		names = slices.DeleteFunc(names, func(n string) bool {
			err := os.Remove(filepath.Join(dir, n))
			return err == nil || errors.Is(err, fs.ErrNotExist)
		})
		if time.Since(began) > writePatience {
			return
		}
	}
}

// Sweep removes what a test that went down left in its work folder: files with
// the fixed names of this package and nothing else, and never a folder. A test
// does this by itself before it begins and when it ends. The program does it at
// its start as well, or up to 140 MB would lie there until somebody tests again.
func Sweep(workDir string) { remove(workDir, everyFile(usualFilms())) }

// everyFile are the names of all the files a test may write in its work folder.
func everyFile(films map[string]*film) (all []string) {
	for _, f := range films {
		all = append(all, f.file)
	}
	for _, s := range samples {
		all = append(all, s.file())
	}
	for _, r := range everyRun(films) {
		switch r.kind {
		case kindJump:
			all = append(all, joinFile(r), fileOf(r.id))
		case kindWhole:
			all = append(all, fileOf(r.id))
		}
	}
	return all
}
