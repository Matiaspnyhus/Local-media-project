package hwprobe

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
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
	kill   func(*os.Process) error
	now    func() time.Time
	used   func(t *test) time.Duration // how much of the time for the whole test is gone
	look   func() (PC, []string)       // the PC, and the names of what could not be read
	power  func() *Power
	names  func() []string
	smi    func() string // where nvidia-smi is; "" for nowhere

	limits
	stopLimit time.Duration

	// A speed run is measured for window, or for longWindow, beginning settle
	// after its first frame. ends is how long the beginning and the end of a long
	// one are.
	settle, window, longWindow, ends time.Duration
	// pause lets the card come to rest between its opening and the first look at
	// it with nvidia-smi.
	pause time.Duration
}

// limits is the table of 3.6; the four films have their own.
type limits struct {
	ask    time.Duration // the converter about itself
	early  time.Duration // the first output of anything that opens a card
	open   time.Duration
	speed  time.Duration
	long   time.Duration
	list   time.Duration // ffprobe
	like   time.Duration // a comparison
	decode time.Duration
	sample time.Duration
	smi    time.Duration
	pc     time.Duration // everything that is read from the PC itself
}

func usual() *bench {
	return &bench{
		films:  usualFilms,
		order:  order,
		system: runtime.GOOS,
		kill:   (*os.Process).Kill,
		now:    time.Now,
		used:   func(t *test) time.Duration { return t.watch.awake(t.r.Started) },
		look:   lookAtPC,
		power:  powerNow,
		names:  names,
		smi:    findNvidiaSmi,
		limits: limits{ask: 10 * time.Second, early: 20 * time.Second, open: 30 * time.Second, speed: 25 * time.Second, long: 46 * time.Second,
			list: 15 * time.Second, like: 45 * time.Second, decode: 20 * time.Second, sample: 15 * time.Second, smi: 5 * time.Second, pc: 10 * time.Second},
		stopLimit: stopLimit,
		settle:    time.Second, window: 4 * time.Second, longWindow: 25 * time.Second, ends: 4 * time.Second,
		pause: 2 * time.Second,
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
	// unwritten says that the marker could not be written, which ends the test.
	unwritten bool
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

// The process, and what it has to do with the test.

func (t *test) process(p proc) outcome {
	e := t.b.process(t.ctx, t.o.WorkDir, p)
	t.cut = t.cut || e.how == wasCancelled
	return e
}

// ask runs a program that is only there to answer, and returns what it wrote.
func (t *test) ask(exe string, args []string, limit time.Duration) ([]byte, outcome) {
	var out []byte
	e := t.process(proc{exe: exe, args: args, whole: limit, quiet: true, out: func(_ time.Duration, b []byte) bool {
		out = append(out, b...)
		return false
	}})
	return out, e
}

// runs makes a run of the report, or several side by side, and enters them. It
// is nil when the report could not be written first. start describes the
// process of each. It is asked again when a run is repeated, which happens once,
// when the PC slept in the middle of it.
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
		before := t.watch.look()
		ended := make([]outcome, len(all))
		var others sync.WaitGroup
		for i := 1; i < len(all); i++ {
			others.Go(func() { ended[i] = t.b.process(t.ctx, t.o.WorkDir, procs[i]) })
		}
		ended[0] = t.b.process(t.ctx, t.o.WorkDir, procs[0])
		others.Wait()
		slept := t.watch.look() != before

		var entries []*Entry
		for i, r := range all {
			entries = append(entries, t.enter(r, procs[i].args, began, ended[i], slept))
		}
		t.r.InFlight = nil
		t.save()
		stuck := slices.ContainsFunc(entries, func(e *Entry) bool { return e.Ended == wasStuck })
		if !slept || stuck || try == 2 || t.halted() != "" {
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
	t.cut = t.cut || e.how == wasCancelled
	lines := e.said.lines()
	n := &Entry{ID: r.id, Args: args, Started: began, TookMs: e.took.Milliseconds(), Ended: e.how, Exit: e.exit, Slept: slept,
		Class: classOf(e.how, lines), Bytes: e.bytes}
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

// save writes the report as it is now. When that fails after a run, nothing is
// lost yet: the next one holds everything too.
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

// check opens a card again to see whether it still answers.
func (t *test) check(vendor string) {
	c := t.cards[vendor]
	r := openRun(vendor, "open-check", way{})
	if c.checks++; c.checks > 1 {
		r.id += "-" + strconv.Itoa(c.checks)
	}
	switch e := t.open(r); {
	case e == nil || e.Ended == endedOK || e.Ended == wasCancelled:
	case e.Ended == wasStuck:
		c.why = cardStuck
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
	all := t.runs([]run{r}, func(int) proc {
		in = newArriving()
		return proc{early: t.b.early, whole: r.film.runLimit, out: func(at time.Duration, b []byte) bool {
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
	skip, wanted := 0, len(with.packets)
	if r.kind == kindJump {
		skip = leadFrames(r.film, m.packets)
		wanted -= leadFrames(r.film, with.packets)
	}
	t.compare(r.id+":picture", with.id, samePictureWords(fileOf(m.id), fileOf(with.id)), skip, wanted)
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

// compare holds two pictures against each other, frame by frame.
func (t *test) compare(id, with string, words []string, skip, wanted int) {
	all, e := t.likenesses(proc{exe: t.o.FFmpeg, args: words, whole: t.b.like, quiet: true})
	if e.how == wasCancelled {
		return
	}
	c := &Comparison{ID: id, With: with, Wanted: wanted, Ended: e.how, Class: classOf(e.how, e.said.lines())}
	if e.how != endedOK {
		c.Said, c.Removed = t.clean.said(e.said.lines(), false)
	}
	all = all[min(skip, len(all)):]
	c.Frames = len(all)
	c.Average, c.Y, c.U, c.V, c.Lowest, c.LowestFrame = summary(all)
	t.r.Comparisons = append(t.r.Comparisons, c)
}

// likenesses runs a comparison and reads what it says of every frame.
func (t *test) likenesses(p proc) (all []likeness, e outcome) {
	l := &liner{}
	p.out = func(_ time.Duration, b []byte) bool {
		l.add(b, func(line string) {
			if x, ok := likenessLine(line); ok {
				all = append(all, x)
			}
		})
		return false
	}
	return all, t.process(p)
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
		return proc{early: t.b.early, whole: limit, out: func(at time.Duration, b []byte) bool {
			now := float64(at) / float64(time.Millisecond)
			l.add(b, func(line string) {
				if n, _, ok := frameLine(line); ok {
					arrived[i] = append(arrived[i], arrival{n, now})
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
			return since >= t.b.settle+window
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
		first := int64(seen[0].atMs)
		e.FirstFrameMs = &first
		if e.Ended != endedOK {
			continue
		}
		from := first + t.b.settle.Milliseconds()
		to := from + window.Milliseconds()
		e.Speed = speedOver(seen, from, to)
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
		l := &liner{}
		return proc{whole: t.b.limits.decode, out: func(_ time.Duration, b []byte) bool {
			l.add(b, func(line string) {
				if x, ok := likenessLine(line); ok {
					all = append(all, x)
				}
			})
			return false
		}}
	})
	if entries == nil || entries[0].Ended == wasCancelled {
		return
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

// makeFilm makes one of the four films and looks whether it came out as it is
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
	e := t.process(proc{exe: t.o.FFmpeg, args: words, whole: limit, quiet: true})
	if e.how == wasCancelled {
		return nil
	}
	n := &Film{ID: id, TookMs: e.took.Milliseconds(), Class: classOf(e.how, e.said.lines())}
	n.Said, n.Removed = t.clean.said(e.said.lines(), e.how == endedOK)
	if st, err := os.Stat(filepath.Join(t.o.WorkDir, file)); err == nil && e.how == endedOK {
		n.Bytes = st.Size()
	}
	if n.Made = n.Bytes > 0; !n.Made {
		n.Ended = e.how
	}
	return n
}

func (t *test) put(name string, b []byte) error {
	t.files[name] = true
	return os.WriteFile(filepath.Join(t.o.WorkDir, name), b, 0o600)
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
// its start as well, or up to 200 MB would lie there until somebody tests again.
func Sweep(workDir string) {
	films := usualFilms()
	var all []string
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
	remove(workDir, all)
}
