package hwprobe

import (
	"slices"
	"strings"
)

// This file is the order of the test: every run it makes, in the steps the
// owner sees go by. It is a plain list, worked out before anything runs, so
// that what a test did not get to can be named in its report, and so that the
// commands can be held to a written list without running one.
//
// The runs that decide whether a card can be used come first. A test that is
// cut short, because someone starts a film, is then still worth reading.

// The steps, by the words that are handed to Options.Progress. The page has a
// sentence for each.
const (
	stageLooking           = "looking"
	stageProcessorOrdinary = "processor-ordinary"
	stageNvidiaOrdinary    = "nvidia-ordinary"
	stageProcessorHDR      = "processor-hdr"
	stageNvidiaHDR         = "nvidia-hdr"
	stageSpeeds            = "speeds"
	stageNvidiaCloser      = "nvidia-closer"
	stageIntel             = "intel"
	stageOthers            = "others"
	stageWarm              = "warm"
)

type kind int

const (
	kindOpen   kind = iota // two seconds of a drawn picture through the encoder
	kindPlain              // the same with no word that could be at fault
	kindWhole              // a film from its beginning to its end
	kindJump               // a film from a chunk in the middle on
	kindSpeed              // a film over and over, for a few seconds
	kindLong               // the same for half a minute
	kindDecode             // a sample decoded on the card
)

// run is one run of the converter: its name in the report and what it is.
type run struct {
	id     string
	kind   kind
	path   string // for a decoding run only the path whose words open the card
	film   *film
	sample sample
	way    way
}

// words is the command. keys is the number that stands after NVIDIA's -g where
// the run does not say another: not the usual one if the driver would not take
// that (see test.open).
func (r run) words(keys int) []string {
	w := r.way
	if w.keys == 0 {
		w.keys = keys
	}
	switch r.kind {
	case kindOpen, kindPlain:
		return openWords(vendorOf(r.path), w, r.kind == kindPlain)
	case kindJump:
		return jumpWords(r.path, r.film, w)
	case kindSpeed, kindLong:
		return speedWords(r.path, r.film, w)
	case kindDecode:
		return decodeWords(vendorOf(r.path), r.sample)
	}
	return wholeWords(r.path, r.film, w)
}

// family is what a run is counted with when runs keep failing: its path, or the
// decoding table of its vendor.
func (r run) family() string {
	if r.kind == kindDecode {
		return "decode/" + vendorOf(r.path)
	}
	return r.path
}

// The openings.
func openRun(vendor, name string, w way) run {
	path := nvidiaEncode
	if vendor == intel {
		path = intelEncode
	}
	r := run{id: path + "/" + name, kind: kindOpen, path: path, way: w}
	if name == "open-plain" {
		r.kind = kindPlain
	}
	return r
}

// task is one thing to do: mostly a run with everything that is checked about
// it. do is what it does.
type task struct {
	runs []run
	// vendor is whose card it opens, and serves whose cards it is done for
	// although it opens none, such as making a film that only NVIDIA's path is
	// tried with. (Any one of them is enough.) With neither it is always done.
	vendor string
	serves []string
	film   *film    // the film it needs, which has to have been made
	parts  []string // the encoders and filters it needs
	// unless says at the last moment why it should not be done after all.
	unless func(t *test) string
	do     func(t *test)
	drops  []string // the files nothing needs any more once it is done
}

type step struct {
	stage string
	tasks []task
}

// order is the table of 3.5, without its first step (see test.look).
func order(films map[string]*film) []step {
	sdr, hdr, hlg, far, gaps := films["sdr"], films["hdr"], films["hlg"], films["far"], films["gaps"]
	forNvidia := func(tasks ...task) []task {
		for i := range tasks {
			tasks[i].serves = []string{nvidia}
		}
		return tasks
	}
	// The path that is most likely to be used is measured before the others, and
	// so has what the PC gives while it is still cool, and is measured at all if a
	// film is started meanwhile.
	speeds := func(paths ...string) (all []task) {
		for _, p := range paths {
			all = append(all, speedTask(p, sdr, "speed", way{}))
			if p == software {
				all = append(all, fullSpeedTask(sdr))
			}
			all = append(all, speedTask(p, hdr, "speed", way{}))
		}
		return all
	}
	// Other ways of saying how many bits the picture may take, each compared
	// with the film it was made from. The noise in the test film is so costly that
	// everything with a ceiling comes out at the ceiling, however good it was asked
	// to be. So where the question is which number stands for which quality there is
	// none, for the cards and for the processor alike.
	bits := func(path, name, words string) task {
		k := wholeTask(path, sdr, name, way{bits: words}, false)
		alone := k.do
		k.do = func(t *test) { alone(t); t.likeSource(k.runs[0].id) }
		if path == software {
			k.serves = []string{nvidia, intel}
		}
		return k
	}
	var decoding, long []task
	for _, v := range []string{nvidia, intel} {
		for _, s := range samples {
			decoding = append(decoding, decodeTask(v, s))
		}
	}
	for _, p := range []string{nvidiaFull, software, nvidiaEncode, intelFull, intelEncode} {
		long = append(long, longTask(p, hdr))
	}
	return []step{
		{stageProcessorOrdinary, slices.Concat(filmTask(sdr), group(software, sdr))},
		{stageNvidiaOrdinary, slices.Concat(group(nvidiaEncode, sdr), group(nvidiaFull, sdr))},
		{stageProcessorHDR, slices.Concat(filmTask(hdr), group(software, hdr))},
		{stageNvidiaHDR, group(nvidiaFull, hdr)},
		{stageSpeeds, speeds(nvidiaFull, software, nvidiaEncode)},
		{stageNvidiaCloser, slices.Concat(
			// Is the header the same in a second run?
			[]task{wholeTask(nvidiaEncode, sdr, "again", way{}, false),
				// Does a key frame that was asked for start the count again? If
				// not, there is one too many here, 146 frames in.
				wholeTask(nvidiaEncode, sdr, "count", way{keys: twoChunks}, false),
				pairTask(nvidiaFull, hdr)},
			forNvidia(slices.Concat(filmTask(far), group(software, far))...),
			dropping(group(nvidiaFull, far), far.file, fileOf(software+"/far/whole")),
			forNvidia(slices.Concat(filmTask(gaps), group(software, gaps))...),
			dropping(group(nvidiaEncode, gaps), gaps.file, fileOf(software+"/gaps/whole")))},
		{stageIntel, slices.Concat(group(intelEncode, sdr), group(intelFull, sdr), group(intelFull, hdr), speeds(intelFull, intelEncode))},
		{stageOthers, slices.Concat(
			[]task{wholeTask(nvidiaFull, hdr, "download", way{inMemory: true}, true),
				speedTask(nvidiaFull, hdr, "download-speed", way{inMemory: true}),
				wholeTask(nvidiaEncode, sdr, "fast", way{fast: true}, true),
				speedTask(nvidiaEncode, sdr, "fast-speed", way{fast: true})},
			decoding,
			[]task{bits(software, "crf22", "-crf 22"),
				bits(nvidiaEncode, "cq20", "-cq 20"),
				bits(nvidiaEncode, "cq23", "-cq 23"),
				bits(nvidiaEncode, "cq26", "-cq 26"),
				bits(intelEncode, "quality", "-global_quality 23"),
				// These two are held to the ceiling, by other words than the usual ones.
				bits(nvidiaEncode, "target", target(sdr.maxK)),
				bits(intelEncode, "quality-ceiling", target(sdr.maxK)+" -global_quality 23"),
				sourceTask(nvidiaEncode, sdr), sourceTask(intelEncode, sdr), sourceTask(nvidiaFull, hdr)},
			forNvidia(slices.Concat(filmTask(hlg), group(software, hlg))...),
			dropping(group(nvidiaFull, hlg), hlg.file, fileOf(software+"/hlg/whole")))},
		{stageWarm, long},
	}
}

// filmTask makes a film. What it is made with has to be there, and for an HDR
// film also what makes it normal again: without that nothing can be compared.
func filmTask(f *film) []task {
	return []task{{parts: f.needs, do: func(t *test) { t.makeFilm(f) }}}
}

// dropping has the last of some tasks remove files as well.
func dropping(tasks []task, files ...string) []task {
	last := &tasks[len(tasks)-1]
	last.drops = append(last.drops, files...)
	return tasks
}

// fileOf is what a run's output is called in the work folder.
func fileOf(id string) string { return strings.ReplaceAll(id, "/", "-") + ".mp4" }

// lasting are the converted films that are still needed when the runs of their
// path are done. The processor's are what all others are compared with; these
// and some of the others are compared with the test film itself, late in the
// test.
func lasting(path string, f *film) bool {
	switch path {
	case software:
		return true
	case nvidiaEncode, intelEncode:
		return f.id == "sdr"
	case nvidiaFull:
		return f.id == "hdr"
	}
	return false
}

// needing is a task for one run, with what the run needs.
func needing(r run, do func(t *test)) task {
	return task{runs: []run{r}, vendor: vendorOf(r.path), film: r.film, parts: slices.Concat(parts(r.path, r.film.light), r.film.needs), do: do}
}

// wholeTask converts a film from beginning to end and checks the result.
// compared says whether the picture is held against the processor's.
func wholeTask(path string, f *film, name string, w way, compared bool) task {
	r := run{id: path + "/" + f.id + "/" + name, kind: kindWhole, path: path, film: f, way: w}
	k := needing(r, func(t *test) {
		t.convert(r)
		if compared {
			t.likeProcessor(r)
		}
	})
	if name != "whole" {
		k.drops = []string{fileOf(r.id)}
	}
	return k
}

// group is what every path does with a film: convert it whole, convert it from
// the middle on, and see whether the one can take over from the other.
func group(path string, f *film) []task {
	compared := path != software
	all := []task{wholeTask(path, f, "whole", way{}, compared)}
	if f.jump == 0 {
		return all
	}
	r := run{id: path + "/" + f.id + "/jump", kind: kindJump, path: path, film: f}
	k := needing(r, func(t *test) {
		t.convert(r)
		if compared {
			t.likeProcessor(r)
		}
		t.join(r)
	})
	k.drops = []string{fileOf(r.id), joinFile(r)}
	if !lasting(path, f) {
		k.drops = append(k.drops, fileOf(all[0].runs[0].id))
	}
	return append(all, k)
}

// joinFile is the two runs of a path put together at the cut.
func joinFile(r run) string { return fileOf(r.path + "/" + r.film.id + "/join") }

func speedTask(path string, f *film, name string, w way) task {
	r := run{id: path + "/" + f.id + "/" + name, kind: kindSpeed, path: path, film: f, way: w}
	return needing(r, func(t *test) { t.speed(r) })
}

// fullSpeedTask is the processor's speed once more, with Windows asked not to
// hold ffmpeg back. If it is much faster than the run before it, the program has
// been converting on the small cores of the processor all along.
func fullSpeedTask(f *film) task {
	k := speedTask(software, f, "full-speed", way{fullSpeed: true})
	k.unless = func(t *test) string {
		if t.b.system != "windows" {
			return onlyWindows
		}
		return ""
	}
	return k
}

// longTask is a speed run long enough to show whether a warm laptop gets
// slower. It is only made for a path that has come through everything else.
func longTask(path string, f *film) task {
	r := run{id: path + "/" + f.id + "/long", kind: kindLong, path: path, film: f}
	k := needing(r, func(t *test) { t.speed(r) })
	if path == software {
		k.serves = []string{nvidia, intel}
	}
	k.unless = func(t *test) string {
		if !worthwhile(t.r, path, f.id) {
			return notPassed
		}
		return ""
	}
	return k
}

// pairTask measures two at once.
func pairTask(path string, f *film) task {
	one := run{id: path + "/" + f.id + "/pair-1", kind: kindSpeed, path: path, film: f}
	two := one
	two.id = path + "/" + f.id + "/pair-2"
	k := needing(one, func(t *test) { t.speed(one, two) })
	k.runs = []run{one, two}
	return k
}

func decodeTask(vendor string, s sample) task {
	path := nvidiaFull
	if vendor == intel {
		path = intelFull
	}
	r := run{id: "decode/" + vendor + "/" + s.id, kind: kindDecode, path: path, sample: s}
	return task{runs: []run{r}, vendor: vendor, parts: append(parts(path, ordinary), s.needs), do: func(t *test) { t.decode(r, vendor) }}
}

// sourceTask compares two films that were made earlier, the path's and the
// processor's, with the test film they were made from.
func sourceTask(path string, f *film) task {
	return task{serves: []string{vendorOf(path)}, film: f, do: func(t *test) {
		t.likeSource(path + "/" + f.id + "/whole")
		t.likeSource(software + "/" + f.id + "/whole")
	}}
}

// openings are all the opening runs a test may make. Which ones it does make
// depends on how they go.
func openings() []run {
	return []run{
		openRun(nvidia, "open", way{}), openRun(nvidia, "open-again", way{}), openRun(nvidia, "open-500", way{keys: enoughHere}),
		openRun(nvidia, "open-plain", way{}), openRun(nvidia, "open-check", way{}),
		openRun(intel, "open", way{}), openRun(intel, "open-plain", way{}), openRun(intel, "open-check", way{}),
	}
}

// everyRun is every run there can be.
func everyRun(films map[string]*film) []run {
	all := openings()
	for _, s := range order(films) {
		for _, k := range s.tasks {
			all = append(all, k.runs...)
		}
	}
	return all
}

// everyCommand is every command the package can give, in no order that matters.
func everyCommand() [][]string {
	films := usualFilms()
	all := [][]string{askVersion, askHwaccels, askDevices, askEncoders, askFilters, askNvidiaSmi, timesWords("x"), packetWords("x"), marksWords("x")}
	for _, r := range everyRun(films) {
		all = append(all, r.words(0))
	}
	for _, f := range films {
		all = append(all, makeWords(f.source(), f.encode, f.file), sourceWords("x", f))
		if f.jump > 0 {
			all = append(all, joinWords("x", "y", f))
		}
	}
	for _, s := range samples {
		all = append(all, makeWords(s.source(), s.encode, s.file()))
	}
	return append(all, samePictureWords("x", "y"), stillWords("x", "y", 6000))
}
