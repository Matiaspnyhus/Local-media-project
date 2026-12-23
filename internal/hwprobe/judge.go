package hwprobe

import (
	"math"
	"slices"
	"strings"
	"time"
)

// Verdict is what the page needs to know of a report, in fixed words. The page
// has a sentence for each (docs/design/M4-hardware.md, section 4).
type Verdict struct {
	State    string            `json:"state"` // as in the report: how the test ended
	Cause    string            `json:"cause,omitempty"`
	DownWith string            `json:"downWith,omitempty"` // the vendor whose card was busy when the program or the PC went down
	Vendors  map[string]Vendor `json:"vendors"`            // "nvidia" and "intel", always both
	// Processor is how fast the processor alone is.
	Processor Speeds    `json:"processor"`
	AMD       bool      `json:"amd"`   // Windows lists an adapter from AMD, which cannot be tested yet
	Notes     []string  `json:"notes"` // see the words below
	Started   time.Time `json:"started"`
}

// Vendor is what there is to say about one maker's card.
type Vendor struct {
	Word   string `json:"word"`
	Listed bool   `json:"listed"` // Windows lists an adapter of this maker
	Speeds Speeds `json:"speeds"`
	// The driver there is and the one that is needed: only with
	// "driver-too-old", and only as far as they are known.
	DriverFound  string `json:"driverFound,omitempty"`
	DriverNeeded string `json:"driverNeeded,omitempty"`
	// Against says for every path and film what stands against it. An empty list
	// means that it passed.
	Against map[string]map[string][]string `json:"against"`
}

// Speeds are times playing speed, rounded down: to a whole number from 3 up, and
// to a half below. nil means that it was not measured.
type Speeds struct {
	Ordinary *float64 `json:"ordinary,omitempty"`
	HDR      *float64 `json:"hdr,omitempty"`
}

// The words for a vendor, in the order they are looked for.
const (
	wordTestAtFault = "test-at-fault" // the test itself went wrong
	wordStuck       = "stuck"
	wordWentDown    = "went-down"
	wordNotTried    = "not-tried"
	wordNothingYet  = "nothing-yet"
	wordNoAnswer    = "did-not-answer"
	wordTooOld      = "driver-too-old"
	wordBusy        = "busy"
	wordNoDriver    = "card-without-driver"
	wordNoCard      = "no-card"
	wordNoneFound   = "none-found" // the same, where Windows did not say which cards there are
	wordFailed      = "failed"
	wordNotFinished = "not-finished"
	wordPassed      = "passed"
	wordOrdinary    = "passed-ordinary"
	wordHDRLook     = "hdr-needs-a-look" // passed with ordinary films, and a person has to look at the HDR
	wordHDR         = "passed-hdr"       // with ordinary films it is no gain, with HDR it is
	wordHDRUntried  = "hdr-untried"      // it works with ordinary films, and HDR could not be tried
	wordLook        = "needs-a-look"
	wordNotEnough   = "not-fast-enough" // faster than the processor, but too slow to rely on
	wordNotFaster   = "not-faster"
	wordWrong       = "wrong-results"
)

// The words that can stand against a path with a film.
const (
	notReference = "reference" // the processor's own runs did not pass, so there is nothing to compare with
	notRan       = "ran"
	notKeys      = "keys"
	notOrder     = "order"
	notTimes     = "times"
	notHeader    = "header"
	notMarks     = "marks" // the film says something else of its picture than the processor's does
	notJoin      = "join"
	notPicture   = "picture-wrong"
	notSure      = "picture-needs-a-look"
	notRate      = "rate"
	notLevel     = "level"       // it asks more of the device that is to play it than the processor's does
	notPrompt    = "first-chunk" // a viewer would wait long for the first piece
	notSpeed     = "speed"
	notFaster    = "not-faster"
	notMade      = "not-tried"
)

var againstOrder = []string{notReference, notRan, notKeys, notOrder, notTimes, notHeader, notMarks, notJoin, notPicture, notSure, notRate, notLevel, notPrompt,
	notSpeed, notFaster, notMade}

// faults are what can only stand against a film that came out, and make it a
// wrong one. aLook are those that a person has to look at first: the limits
// behind them are guesses.
var (
	faults = []string{notKeys, notOrder, notTimes, notHeader, notMarks, notJoin, notPicture}
	aLook  = []string{notSure, notRate, notLevel, notPrompt}
)

// judged are the films a path is judged by. The other three only show more of a
// path that is judged already.
var judged = []string{"sdr", "hdr"}

// pathsOf are a vendor's paths, the better one first.
func pathsOf(vendor string) []string {
	if vendor == intel {
		return []string{intelFull, intelEncode}
	}
	return []string{nvidiaFull, nvidiaEncode}
}

// onlySpeed says that a path's pictures are not looked at with a film. Where the
// card only encodes, an HDR film is made normal by the processor, so what comes
// out is no other work for the card than with an ordinary film. Only how fast it
// goes is another question.
func onlySpeed(path, film string) bool {
	return film == "hdr" && (path == nvidiaEncode || path == intelEncode)
}

// reading is a report, sorted so that things are found in it.
type reading struct {
	r       *Report
	films   map[string]*film
	runs    map[string]*Entry // the last of each name
	like    map[string]*Comparison
	skipped map[string]string // why a run was not made
}

func readingOf(r *Report) reading {
	g := reading{r: r, films: usualFilms(), runs: map[string]*Entry{}, like: map[string]*Comparison{}, skipped: map[string]string{}}
	for _, e := range r.Runs {
		if !unseen(e) {
			g.runs[e.ID] = e
		}
	}
	for _, c := range r.Comparisons {
		g.like[c.ID] = c
	}
	for _, n := range r.NotTried {
		g.skipped[n.ID] = n.Why
	}
	return g
}

// unseen says that a run made a film and nobody got to look at it, because the
// program or the PC went down right after it. (A report is written when a run is
// over, and once more when it was looked at.) Such a run is as good as not made.
func unseen(e *Entry) bool {
	kind := e.ID[strings.LastIndex(e.ID, "/")+1:]
	return slices.Contains([]string{"whole", "jump", "again"}, kind) && e.Ended == endedOK && e.Unread == "" && e.OrderOK == nil
}

// done says whether a run says anything about its path: whether it was made to
// its end, well or not. One that the system did not start does not, and neither
// does one whose film could not be kept, or not be listed in time. (A film that
// ffprobe looked at and could not read is the path's own doing.)
func done(e *Entry) bool {
	return e != nil && e.Ended != wasCancelled && e.Ended != notStarted && (e.Unread == "" || e.Unread == endedFailed)
}

// well says whether it ended well and could be read.
func well(e *Entry) bool { return done(e) && e.Ended == endedOK && e.Unread == "" }

func keysRight(e *Entry) bool {
	return len(e.MissingMs) == 0 && len(e.ExtraMs) == 0 && (e.LeadOK == nil || *e.LeadOK)
}

// checks collects what stands against a path in the runs that convert a film.
func (g reading) checks(path, film string, add func(word string)) {
	f, base := g.films[film], path+"/"+film+"/"
	whole, jump, again := g.runs[base+"whole"], g.runs[base+"jump"], g.runs[base+"again"]
	for _, e := range []*Entry{whole, jump} {
		if e == jump && f.jump == 0 {
			continue
		}
		switch {
		case !done(e):
			add(notMade)
			continue
		case !well(e):
			add(notRan)
			continue
		}
		if !keysRight(e) {
			add(notKeys)
		}
		if e.OrderOK == nil || !*e.OrderOK {
			add(notOrder)
		}
		if path == software {
			continue
		}
		most, with := rateOver, g.runs[software+"/"+film+"/whole"]
		if e == jump {
			most, with = rateOverJump, g.runs[software+"/"+film+"/jump"]
		}
		if float64(e.AverageKbit) > most*float64(f.maxK) {
			add(notRate)
		}
		if !g.reference(film) {
			add(notReference)
			continue
		}
		if e.TimesSame == nil || !*e.TimesSame {
			add(notTimes)
		}
		switch same, silent := e.Marks.sameAs(with.Marks); {
		case !same:
			add(notMarks)
		case silent:
			add(notSure)
		case e.Marks.Level > with.Marks.Level:
			add(notLevel)
		}
		if !prompt(e, with) {
			add(notPrompt)
		}
		g.picture(e.ID, add)
	}
	for _, e := range []*Entry{jump, again} {
		if well(whole) && well(e) && e.Header != whole.Header {
			add(notHeader)
		}
	}
	if (path == software || g.reference(film)) && well(whole) && well(jump) && keysRight(whole) && keysRight(jump) {
		g.join(jump.ID, add)
	}
}

// picture and join are the two comparisons. Only one that came to its end can
// say that a picture is wrong. Where the time was up, or the comparison itself
// could not be made, nobody knows, and a person has to look.
func (g reading) picture(id string, add func(word string)) {
	switch c := g.like[id+":picture"]; {
	case c == nil:
		add(notMade)
	case !c.ended():
		add(notSure)
	case c.Ended == endedFailed, c.Frames != c.Wanted, c.worstPlane() < wrongAverage, c.Lowest < wrongLowest:
		add(notPicture)
	case !c.close():
		add(notSure)
	}
}

func (g reading) join(id string, add func(word string)) {
	switch c := g.like[id+":join"]; {
	case c == nil:
		add(notMade)
	case !c.ended():
		add(notSure)
	case c.Ended == endedFailed, c.Frames != c.Wanted, c.Frames == 0, c.Lowest < joinLowest:
		add(notJoin)
	}
}

// ended says whether a comparison came to its end, well or not.
func (c *Comparison) ended() bool { return c.Ended == endedOK || c.Ended == endedFailed }

// close says whether the pictures were the same, as far as they were compared.
func (c *Comparison) close() bool { return c.worstPlane() >= sameAverage && c.Lowest >= sameLowest }

// worstPlane is the average of the part of the picture that is furthest off: its
// brightness, or one of the two halves of its colour. The mix of all three would
// hide a picture that is only pale, because two thirds of it are brightness.
func (c *Comparison) worstPlane() float64 { return min(c.Y, c.U, c.V) }

// slowest is the lowest speed that was measured for a path with a film, the one
// of the warm PC included.
func (g reading) slowest(path, film string) *float64 {
	var low *float64
	for _, name := range []string{"speed", "long"} {
		if e := g.runs[path+"/"+film+"/"+name]; well(e) && e.Speed != nil && (low == nil || *e.Speed < *low) {
			low = e.Speed
		}
	}
	return low
}

// against lists what stands against a card's path with a film.
func (g reading) against(path, film string) []string {
	have := map[string]bool{}
	add := func(word string) { have[word] = true }
	if len(g.broken(film)) > 0 {
		add(notReference)
	}
	if onlySpeed(path, film) {
		g.checks(path, "sdr", add)
	} else {
		g.checks(path, film, add)
	}
	speed, long := g.runs[path+"/"+film+"/speed"], g.runs[path+"/"+film+"/long"]
	switch {
	case !done(speed):
		add(notMade)
	case !well(speed):
		add(notRan)
	}
	if done(long) && !well(long) {
		add(notRan)
	}
	for _, e := range []*Entry{speed, long} {
		// (If the processor's own key frames are not where they should be either,
		// it is the counting that is wrong.)
		if well(e) && !keysRight(e) && !g.countsWrong(film) {
			add(notKeys)
		}
	}
	if low := g.slowest(path, film); low != nil {
		if *low < fastEnough(film) {
			add(notSpeed)
		}
		if alone := g.slowest(software, film); alone != nil && *low < *alone {
			add(notFaster)
		}
	} else if well(speed) {
		add(notSpeed) // it ran, and too little came to measure
	}
	list := []string{}
	for _, w := range againstOrder {
		if have[w] {
			list = append(list, w)
		}
	}
	return list
}

func (g reading) countsWrong(film string) bool {
	return slices.ContainsFunc([]string{"speed", "long"}, func(name string) bool {
		e := g.runs[software+"/"+film+"/"+name]
		return well(e) && !keysRight(e)
	})
}

// broken lists what is wrong with the processor's own runs with a film. A run
// that was not made is not broken, and neither is one that nobody could look at
// closely enough.
func (g reading) broken(film string) (words []string) {
	g.checks(software, film, func(w string) {
		if w != notMade && w != notSure {
			words = append(words, w)
		}
	})
	return words
}

// reference says whether there is a film of the processor's to hold a card's
// against.
func (g reading) reference(film string) bool {
	base := software + "/" + film + "/"
	return well(g.runs[base+"whole"]) && (g.films[film].jump == 0 || well(g.runs[base+"jump"])) && len(g.broken(film)) == 0
}

func only(words []string, allowed ...string) bool {
	return !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(allowed, w) })
}

// worthwhile says whether a path has come through well enough so far that it is
// worth measuring for longer. That a person has to look at something is no reason
// not to.
func worthwhile(r *Report, path, film string) bool {
	g := readingOf(r)
	if path == software {
		return g.reference(film)
	}
	return only(g.against(path, film), aLook...)
}

// vendorOfRun says whose card a run opened, going by its name.
func vendorOfRun(id string) string {
	part := strings.Split(id, "/")
	switch {
	case part[0] == "nvidia-smi":
		return nvidia
	case part[0] == "decode" && len(part) > 1:
		return part[1]
	}
	return vendorOf(part[0])
}

// deciding says whether a card is judged by a run. The others only add to what
// is known, and a slip in one of them says nothing about these.
func deciding(id string) bool {
	part := strings.Split(id, "/")
	last := part[len(part)-1]
	if len(part) == 2 {
		return strings.HasPrefix(last, "open") && last != "open-plain"
	}
	return len(part) == 3 && slices.Contains(judged, part[1]) && slices.Contains([]string{"whole", "jump", "again", "speed", "long"}, last)
}

// Judge puts a report into words. It reads nothing else and switches nothing on.
func Judge(r *Report) Verdict {
	if r == nil {
		r = &Report{}
	}
	g := readingOf(r)
	v := Verdict{State: r.State, Cause: r.Cause, Started: r.Started, Notes: g.notes(), Vendors: map[string]Vendor{},
		Processor: Speeds{Ordinary: rounded(g.slowest(software, "sdr")), HDR: rounded(g.slowest(software, "hdr"))}}
	v.AMD, _ = listed(r, "amd")
	if n := len(r.Runs); n > 0 && r.Runs[n-1].Ended == wentDown {
		v.DownWith = vendorOfRun(r.Runs[n-1].ID)
	}
	for _, name := range []string{nvidia, intel} {
		one := Vendor{Against: map[string]map[string][]string{}}
		one.Listed, _ = listed(r, name)
		for _, path := range pathsOf(name) {
			one.Against[path] = map[string][]string{}
			for _, film := range judged {
				one.Against[path][film] = g.against(path, film)
			}
		}
		one.Speeds = g.speeds(name, one.Against)
		one.Word = g.word(name, one.Against)
		if one.Word == wordTooOld {
			one.DriverFound, one.DriverNeeded = g.drivers(name)
		}
		v.Vendors[name] = one
	}
	return v
}

// opening is the run that decided whether a vendor's card starts.
func (g reading) opening(vendor string) *Entry {
	path := pathsOf(vendor)[1]
	if e := g.runs[path+"/open-500"]; e != nil {
		return e
	}
	return g.runs[path+"/open"]
}

// word finds the one word for a vendor: the first that is true, in this order.
func (g reading) word(vendor string, against map[string]map[string][]string) string {
	paths := pathsOf(vendor)

	// 1. The test itself. (That the disk was full or nothing could be started is
	// said of the whole test, and leaves the card where it was.)
	for _, e := range g.runs {
		if e.Class == ourWords && deciding(e.ID) && (vendorOfRun(e.ID) == vendor || vendorOfRun(e.ID) == "") {
			return wordTestAtFault
		}
	}
	for _, f := range g.r.Films {
		if f.ID == "sdr" && !f.AsExpected && f.Class != diskFull && f.Ended != notStarted {
			return wordTestAtFault
		}
	}
	if len(g.broken("sdr")) > 0 {
		return wordTestAtFault
	}

	// 2. A card that took something with it.
	for _, e := range g.r.Runs {
		if e.Ended == wasStuck && vendorOfRun(e.ID) == vendor {
			return wordStuck
		}
	}
	if n := len(g.r.Runs); n > 0 && g.r.Runs[n-1].Ended == wentDown && vendorOfRun(g.r.Runs[n-1].ID) == vendor {
		return wordWentDown
	}

	// 3. No opening.
	opening := g.opening(vendor)
	if !done(opening) {
		switch g.skipped[paths[1]+"/open"] {
		case notHere, onlyWindows:
			return wordNotTried
		}
		if g.r.State == stateFinished {
			return wordTestAtFault
		}
		return wordNothingYet
	}

	// 4. No answer, at the opening or when it was asked again later. (After a
	// question that was not answered well nothing more is asked of a card, so the
	// last one counts.)
	if e := g.lastCheck(paths[1]); done(e) && e.Ended != endedOK {
		if e.Class == busyCard {
			return wordBusy
		}
		return wordNoAnswer
	}
	there, driven := listed(g.r, vendor)
	if opening.Ended != endedOK {
		none := wordNoCard
		if slices.Contains(g.r.NotKnown, "adapters") || slices.Contains(g.r.NotKnown, "pc") {
			none = wordNoneFound
		}
		switch {
		case opening.Ended != endedFailed, opening.Class == badState:
			return wordNoAnswer
		// 5. An answer that says why not.
		case opening.Class == driverTooOld:
			return wordTooOld
		case opening.Class == busyCard:
			return wordBusy
		case opening.Class == noDriver && there, opening.Class == didNotOpen && there && !driven:
			return wordNoDriver
		case opening.Class == noDriver, opening.Class == noDevice, opening.Class == didNotOpen && !there:
			return none
		}
		return wordFailed
	}

	// 6. Not enough to say.
	if slices.ContainsFunc(paths, g.cutShort) {
		return wordNotFinished
	}

	// 7. What its paths did, the best of them with each film. A card can be a gain
	// with one kind of film and none with the other.
	best := func(film string) grade {
		low := gradeBad
		for _, p := range paths {
			low = min(low, g.grade(p, film, against[p][film]))
		}
		return low
	}
	ordinary, hdr := best("sdr"), best("hdr")
	works := ordinary == gradePassed || ordinary == gradeSlow || ordinary == gradeNotFaster
	switch {
	case ordinary == gradePassed && hdr == gradePassed:
		return wordPassed
	case ordinary == gradePassed && hdr == gradeLook:
		return wordHDRLook
	case ordinary == gradeLook, works && hdr == gradeLook:
		return wordLook
	case works && hdr == gradePassed:
		return wordHDR
	case works && slices.ContainsFunc(paths, func(p string) bool { return g.grade(p, "hdr", against[p]["hdr"]) == gradeUntried }):
		return wordHDRUntried
	case ordinary == gradePassed:
		return wordOrdinary
	case works && (ordinary == gradeSlow || hdr == gradeSlow):
		return wordNotEnough
	case works:
		return wordNotFaster
	}
	return g.whyNone(paths, against)
}

// grade is what a path came to with a film, the best first.
type grade int

const (
	gradePassed    grade = iota
	gradeLook            // a person has to look at something
	gradeSlow            // it is right, and faster than the processor, but not by enough
	gradeNotFaster       // it is right, and no faster than the processor
	gradeUntried         // it could not be tried, and that was not its doing
	gradeBad
)

func (g reading) grade(path, film string, words []string) grade {
	switch {
	case len(words) == 0:
		return gradePassed
	case only(words, aLook...):
		return gradeLook
	case only(words, append([]string{notSpeed}, aLook...)...):
		return gradeSlow
	case only(words, append([]string{notSpeed, notFaster}, aLook...)...):
		return gradeNotFaster
	case g.untried(path, film, words):
		return gradeUntried
	}
	return gradeBad
}

// untried says whether a path could not be tried with a film for a reason that
// has nothing to do with the card: there was no such film, or nothing of the
// processor's to hold it against, or the converter lacks a part, or the system
// would not start it.
func (g reading) untried(path, film string, words []string) bool {
	if !only(words, notMade, notReference) {
		return false
	}
	for _, name := range []string{"whole", "jump", "speed"} {
		id := path + "/" + film + "/" + name
		if g.runs[id] != nil {
			continue
		}
		switch g.skipped[id] {
		case noFilm, notHere, "":
		default:
			return false
		}
	}
	return true
}

// lastCheck is the last time a card was opened again to see whether it still
// answers.
func (g reading) lastCheck(path string) (last *Entry) {
	for _, e := range g.r.Runs {
		if strings.HasPrefix(e.ID, path+"/open-check") {
			last = e
		}
	}
	return last
}

// cutShort says whether something a path is judged by is missing only because
// the test ended before it was made.
func (g reading) cutShort(path string) bool {
	if g.r.State == stateFinished {
		return false
	}
	missing := func(id string) bool {
		if e := g.runs[id]; e != nil {
			return !done(e)
		}
		switch g.skipped[id] {
		case "", stopped, noTime, notWritten, noStart:
			return true
		}
		return false
	}
	for _, film := range judged {
		base := path + "/" + film + "/"
		if missing(base + "speed") {
			return true
		}
		if onlySpeed(path, film) {
			continue
		}
		if missing(base+"whole") || missing(base+"jump") {
			return true
		}
		// Both were made, and the test ended while their pictures were compared.
		whole, jump := g.runs[base+"whole"], g.runs[base+"jump"]
		if g.reference(film) && (well(whole) && g.like[whole.ID+":picture"] == nil || well(jump) && g.like[jump.ID+":picture"] == nil) {
			return true
		}
	}
	return false
}

// whyNone looks closer when none of a vendor's paths came through with ordinary
// films. "The films did not come out right" is only said when a film came out,
// could be read, and was wrong. Otherwise it is said why none came out.
func (g reading) whyNone(paths []string, against map[string]map[string][]string) string {
	var ours, silent, busy, other int
	for _, p := range paths {
		for _, film := range judged {
			if slices.ContainsFunc(against[p][film], func(w string) bool { return slices.Contains(faults, w) }) {
				return wordWrong
			}
		}
		for _, name := range []string{"whole", "jump", "speed"} {
			switch e := g.runs[p+"/sdr/"+name]; {
			case e == nil, well(e):
			case !done(e):
				ours++ // it was not started, or what it made could not be kept
			case e.Ended == noOutput, e.Ended == timeLimit, e.Class == badState:
				silent++
			case e.Class == busyCard:
				busy++
			default:
				other++
			}
		}
	}
	switch {
	case ours > 0:
		return wordTestAtFault
	case silent > 0:
		return wordNoAnswer
	case other > 0:
		return wordFailed
	case busy > 0:
		return wordBusy
	}
	// Nothing went wrong with a card, and still none of its paths can be judged.
	return wordTestAtFault
}

// speeds are the ones to quote: for each film those of the path that came to the
// most with it, as far as it was measured.
func (g reading) speeds(vendor string, against map[string]map[string][]string) (s Speeds) {
	quote := func(film string) (v *float64) {
		low := gradeBad + 1
		for _, p := range pathsOf(vendor) {
			if speed, grade := g.slowest(p, film), g.grade(p, film, against[p][film]); speed != nil && grade < low {
				v, low = speed, grade
			}
		}
		return rounded(v)
	}
	return Speeds{Ordinary: quote("sdr"), HDR: quote("hdr")}
}

// rounded rounds down, so that nobody is promised more than was measured.
func rounded(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := math.Floor(*v)
	if *v < 3 {
		r = math.Floor(*v*2) / 2
	}
	return &r
}

// drivers finds the driver there is, as its maker counts, and the one that
// ffmpeg says it needs.
func (g reading) drivers(vendor string) (found, needed string) {
	for _, a := range g.r.PC.Adapters {
		if a.Vendor == vendor && found == "" {
			found = a.PublicDriver
		}
	}
	for _, line := range g.opening(vendor).Said {
		if m := neededDriver.FindStringSubmatch(line); m != nil {
			needed = strings.TrimRight(m[1], ".")
		}
	}
	return found, needed
}

// busyFrom is from how many percent on a card counts as busy with something
// else.
const busyFrom = 30

// notes are the things that may have spoiled the figures, the further checks that
// did not come out well, and how a test ended that did not end by itself.
func (g reading) notes() []string {
	list := []string{}
	r := g.r
	for _, p := range []*Power{r.PC.PowerAtStart, r.PC.PowerAtEnd} {
		if p != nil && p.Source == "battery" && len(list) == 0 {
			list = append(list, "battery")
		}
	}
	if r.Slept || slices.ContainsFunc(r.Runs, func(e *Entry) bool { return e.Slept }) {
		list = append(list, "slept")
	}
	if len(r.NvidiaSmi) > 0 && r.NvidiaSmi[0].BusyPercent != nil && *r.NvidiaSmi[0].BusyPercent >= busyFrom {
		list = append(list, "busy")
	}
	list = append(list, g.beside()...)
	switch {
	case r.State == stateOutOfTime:
		list = append(list, "out-of-time")
	case r.State == stateUnwritten:
		list = append(list, "could-not-write")
	case r.State == stateNoStart:
		list = append(list, "could-not-start")
	case r.State == stateCancelled && r.Cause == "owner":
		list = append(list, "stopped")
	case r.State == stateCancelled && r.Cause == "film":
		list = append(list, "film-started")
	case r.State == stateCancelled:
		list = append(list, "closed")
	}
	return list
}

// beside are the runs that no path is judged by and that did not go well all the
// same: two films at once, the HDR of phones and television, and long jumps.
// What exactly was wrong is in the report.
func (g reading) beside() (list []string) {
	pair := func(n string) *Entry { return g.runs[nvidiaFull+"/hdr/pair-"+n] }
	bad := func(e *Entry) bool { return done(e) && (!well(e) || !keysRight(e) && !g.countsWrong("hdr")) }
	if bad(pair("1")) || bad(pair("2")) {
		list = append(list, "two-at-once")
	}
	for _, x := range [][3]string{{"phone-hdr", nvidiaFull, "hlg"}, {"far-jump", nvidiaFull, "far"}, {"far-jump", nvidiaEncode, "gaps"}} {
		amiss := false
		g.checks(x[1], x[2], func(w string) { amiss = amiss || w != notMade && w != notReference })
		if amiss && !slices.Contains(list, x[0]) {
			list = append(list, x[0])
		}
	}
	return list
}
