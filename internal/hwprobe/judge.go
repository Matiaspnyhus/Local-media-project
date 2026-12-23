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
	wordFailed      = "failed"
	wordNotFinished = "not-finished"
	wordPassed      = "passed"
	wordOrdinary    = "passed-ordinary"
	wordLook        = "needs-a-look"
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
	notJoin      = "join"
	notPicture   = "picture-wrong"
	notSure      = "picture-needs-a-look"
	notRate      = "rate"
	notSpeed     = "speed"
	notFaster    = "not-faster"
	notMade      = "not-tried"
)

var againstOrder = []string{notReference, notRan, notKeys, notOrder, notTimes, notHeader, notJoin, notPicture, notSure, notRate, notSpeed, notFaster, notMade}

// judged are the films a path is judged by. The other two only show more of a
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
	runs    map[string]*Entry // the last of each name
	like    map[string]*Comparison
	skipped map[string]string // why a run was not made
}

func readingOf(r *Report) reading {
	g := reading{r: r, runs: map[string]*Entry{}, like: map[string]*Comparison{}, skipped: map[string]string{}}
	for _, e := range r.Runs {
		g.runs[e.ID] = e
	}
	for _, c := range r.Comparisons {
		g.like[c.ID] = c
	}
	for _, n := range r.NotTried {
		g.skipped[n.ID] = n.Why
	}
	return g
}

// done says whether a run was made to its end, well or not.
func done(e *Entry) bool {
	return e != nil && e.Ended != wasCancelled && e.Unread != wasCancelled
}

// well says whether it ended well and could be read.
func well(e *Entry) bool { return done(e) && e.Ended == endedOK && e.Unread == "" }

func keysRight(e *Entry) bool {
	return len(e.MissingMs) == 0 && len(e.ExtraMs) == 0 && (e.LeadOK == nil || *e.LeadOK)
}

// checks collects what stands against a path in the two runs that convert a
// film. For the processor these are only the checks that need nothing to
// compare with.
func (g reading) checks(path, film string, add func(word string)) {
	base := path + "/" + film + "/"
	compared := path != software
	whole, jump, again := g.runs[base+"whole"], g.runs[base+"jump"], g.runs[base+"again"]
	most := usualFilms()[film].maxK
	for _, e := range []*Entry{whole, jump} {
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
		if !compared {
			continue
		}
		if e.TimesSame == nil || !*e.TimesSame {
			add(notTimes)
		}
		if float64(e.AverageKbit) > rateOver*float64(most) {
			add(notRate)
		}
		switch c := g.like[e.ID+":picture"]; {
		case c == nil:
			add(notMade)
		case c.Ended == endedFailed, c.Ended == endedOK && c.Frames != c.Wanted, c.Average < wrongAverage, c.Lowest < wrongLowest:
			add(notPicture)
		case c.Ended != endedOK, c.Average < sameAverage, c.Lowest < sameLowest:
			add(notSure)
		}
	}
	for _, e := range []*Entry{jump, again} {
		if well(whole) && well(e) && e.Header != whole.Header {
			add(notHeader)
		}
	}
	if well(whole) && well(jump) && keysRight(whole) && keysRight(jump) {
		switch c := g.like[jump.ID+":join"]; {
		case c == nil:
			add(notMade)
		case c.Ended != endedOK, c.Frames != c.Wanted, c.Frames == 0, c.Lowest < joinLowest:
			add(notJoin)
		}
	}
}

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
	if have[notReference] {
		// What needs the processor's film to compare with says nothing then.
		for _, w := range []string{notTimes, notPicture, notSure, notJoin} {
			delete(have, w)
		}
	}
	list := []string{}
	for _, w := range againstOrder {
		if have[w] {
			list = append(list, w)
		}
	}
	return list
}

// broken lists what is wrong with the processor's own runs with a film. A run
// that was not made is not broken.
func (g reading) broken(film string) (words []string) {
	g.checks(software, film, func(w string) {
		if w != notMade {
			words = append(words, w)
		}
	})
	return words
}

func only(words []string, allowed ...string) bool {
	return !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(allowed, w) })
}

// worthwhile says whether a path has come through well enough so far that it is
// worth measuring for longer. That a person has to look at its pictures, or that
// it takes a few bits too many, is no reason not to: both limits are guesses.
func worthwhile(r *Report, path, film string) bool {
	g := readingOf(r)
	if path == software {
		return well(g.runs[path+"/"+film+"/whole"]) && len(g.broken(film)) == 0
	}
	return only(g.against(path, film), notSure, notRate)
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

	// 1. The test itself.
	for _, e := range g.runs {
		if e.Class == ourWords && deciding(e.ID) && (vendorOfRun(e.ID) == vendor || vendorOfRun(e.ID) == "") {
			return wordTestAtFault
		}
	}
	for _, f := range g.r.Films {
		if f.ID == "sdr" && !f.AsExpected {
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
		return wordNothingYet
	}

	// 4. No answer, at the opening or when it was asked again later.
	for id, e := range g.runs {
		if strings.HasPrefix(id, paths[1]+"/open-check") && done(e) && e.Ended != endedOK {
			return wordNoAnswer
		}
	}
	there, works := listed(g.r, vendor)
	if opening.Ended != endedOK {
		switch {
		case opening.Ended != endedFailed && opening.Ended != notStarted, opening.Class == badState:
			return wordNoAnswer
		// 5. An answer that says why not.
		case opening.Class == driverTooOld:
			return wordTooOld
		case opening.Class == busyCard:
			return wordBusy
		case opening.Class == noDriver && there, opening.Class == didNotOpen && there && !works:
			return wordNoDriver
		case opening.Class == noDriver, opening.Class == noDevice, opening.Class == didNotOpen && !there:
			return wordNoCard
		}
		return wordFailed
	}

	// 6. Not enough to say.
	if slices.ContainsFunc(paths, g.cutShort) {
		return wordNotFinished
	}

	// 7. What its paths did with the ordinary film, the best of them.
	best := wordWrong
	better := func(w string) {
		order := []string{wordPassed, wordLook, wordNotFaster, wordWrong}
		if slices.Index(order, w) < slices.Index(order, best) {
			best = w
		}
	}
	for _, p := range paths {
		switch words := against[p]["sdr"]; {
		case len(words) == 0:
			better(wordPassed)
		case only(words, notSure, notRate):
			better(wordLook)
		case only(words, notSure, notRate, notSpeed, notFaster):
			better(wordNotFaster)
		}
	}
	switch {
	case best == wordPassed && !slices.ContainsFunc(paths, func(p string) bool { return len(against[p]["hdr"]) == 0 }):
		return wordOrdinary
	case best == wordWrong:
		return g.whyWrong(paths, against)
	}
	return best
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
		why := g.skipped[id]
		return why == "" || why == stopped || why == noTime || why == notWritten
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
		ready := len(g.broken(film)) == 0 && well(g.runs[software+"/"+film+"/whole"])
		if ready && (well(whole) && g.like[whole.ID+":picture"] == nil || well(jump) && g.like[jump.ID+":picture"] == nil) {
			return true
		}
	}
	return false
}

// whyWrong looks closer when none of a vendor's paths came through. "The films
// did not come out right" is only said of films that came out. When every run
// that decides it was turned away or never answered, that is what is said.
func (g reading) whyWrong(paths []string, against map[string]map[string][]string) string {
	busy, silent, tried := 0, 0, 0
	for _, p := range paths {
		if only(against[p]["sdr"], notMade, notReference) {
			continue // it could not be tried
		}
		for _, name := range []string{"whole", "jump", "speed"} {
			e := g.runs[p+"/sdr/"+name]
			if e == nil {
				continue
			}
			tried++
			switch {
			case e.Ended == endedFailed && e.Class == busyCard:
				busy++
			case e.Ended == noOutput, e.Ended == timeLimit, e.Class == badState:
				silent++
			}
		}
	}
	switch {
	case tried == 0:
		return wordFailed
	case busy == tried:
		return wordBusy
	case silent == tried:
		return wordNoAnswer
	}
	return wordWrong
}

// speeds are the ones to quote: for each film those of the first path that
// passed, or, when none did, of the first that was measured.
func (g reading) speeds(vendor string, against map[string]map[string][]string) (s Speeds) {
	quote := func(film string) *float64 {
		for _, p := range pathsOf(vendor) {
			if len(against[p][film]) == 0 {
				return rounded(g.slowest(p, film))
			}
		}
		for _, p := range pathsOf(vendor) {
			if v := g.slowest(p, film); v != nil {
				return rounded(v)
			}
		}
		return nil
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

// notes are the things that may have spoiled the figures, and how a test ended
// that did not end by itself.
func (g reading) notes() []string {
	list := []string{}
	r := g.r
	for _, p := range []*Power{r.PC.PowerAtStart, r.PC.PowerAtEnd} {
		if p != nil && p.Source == "battery" && len(list) == 0 {
			list = append(list, "battery")
		}
	}
	if slices.ContainsFunc(r.Runs, func(e *Entry) bool { return e.Slept }) {
		list = append(list, "slept")
	}
	if len(r.NvidiaSmi) > 0 && r.NvidiaSmi[0].BusyPercent != nil && *r.NvidiaSmi[0].BusyPercent >= busyFrom {
		list = append(list, "busy")
	}
	switch {
	case r.State == stateOutOfTime:
		list = append(list, "out-of-time")
	case r.State == stateUnwritten:
		list = append(list, "could-not-write")
	case r.State == stateCancelled && r.Cause == "owner":
		list = append(list, "stopped")
	case r.State == stateCancelled && r.Cause == "film":
		list = append(list, "film-started")
	case r.State == stateCancelled:
		list = append(list, "closed")
	}
	return list
}
