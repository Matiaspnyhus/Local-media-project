package hwprobe

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// wellRun is the report of a test in which everything came out as it should, put
// together by hand: only what Judge looks at, with speeds as a laptop with such
// a card may have them (nobody knows yet).
func wellRun() *Report {
	r := &Report{Version: Version, State: stateFinished, Started: time.Date(2026, 12, 23, 18, 2, 0, 0, time.UTC),
		PC: PC{System: "windows", PowerAtStart: &Power{Source: "mains"}, PowerAtEnd: &Power{Source: "mains"},
			Adapters: []Adapter{{Vendor: nvidia, PublicDriver: "560.94", Works: true}, {Vendor: intel, Works: true}}},
		Films: []Film{{ID: "sdr", Made: true, AsExpected: true}, {ID: "hdr", Made: true, AsExpected: true}}}
	yes := true
	add := func(id string, e Entry) {
		e.ID, e.Ended = id, endedOK
		r.Runs = append(r.Runs, &e)
	}
	speeds := map[string][2]float64{software: {5.4, 2.7}, nvidiaEncode: {9.9, 3.4}, nvidiaFull: {14.6, 6.2}, intelEncode: {8.1, 2.9}, intelFull: {9.8, 3.3}}
	add("nvidia-encode/open", Entry{})
	add("nvidia-encode/open-again", Entry{})
	add("intel-encode/open", Entry{})
	for _, path := range []string{software, nvidiaEncode, nvidiaFull, intelEncode, intelFull} {
		for i, film := range judged {
			speed := speeds[path][i]
			base := path + "/" + film + "/"
			add(base+"speed", Entry{Speed: &speed})
			if onlySpeed(path, film) {
				continue
			}
			one := Entry{OrderOK: &yes, Header: path + film, AverageKbit: 9000}
			if path != software {
				one.TimesSame = &yes
			}
			add(base+"whole", one)
			one.LeadOK = &yes
			add(base+"jump", one)
			r.Comparisons = append(r.Comparisons, &Comparison{ID: base + "jump:join", Frames: 47, Wanted: 47, Average: 40, Lowest: 38, Ended: endedOK})
			if path != software {
				r.Comparisons = append(r.Comparisons,
					&Comparison{ID: base + "whole:picture", Frames: 240, Wanted: 240, Average: 41, Lowest: 37, Ended: endedOK},
					&Comparison{ID: base + "jump:picture", Frames: 96, Wanted: 96, Average: 40, Lowest: 36, Ended: endedOK})
			}
		}
	}
	return r
}

// changed is a copy of it that a test may do anything to.
func changed(t *testing.T, change func(r *Report, run func(id string) *Entry, like func(id string) *Comparison)) *Report {
	t.Helper()
	b, _ := json.Marshal(wellRun())
	r := &Report{}
	if err := json.Unmarshal(b, r); err != nil {
		t.Fatal(err)
	}
	change(r, func(id string) *Entry { return find(t, r, id) }, func(id string) *Comparison {
		if c := readingOf(r).like[id]; c != nil {
			return c
		}
		t.Fatalf("no comparison %q", id)
		return nil
	})
	return r
}

func takenOut(r *Report, fits func(id string) bool, why string) {
	r.Runs = slices.DeleteFunc(r.Runs, func(e *Entry) bool {
		if fits(e.ID) && why != "" {
			r.NotTried = append(r.NotTried, NotTried{e.ID, why})
		}
		return fits(e.ID)
	})
	r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return fits(c.ID[:strings.Index(c.ID, ":")]) })
}

func fails(e *Entry, how, class string) {
	*e = Entry{ID: e.ID, Ended: how, Class: class}
}

func TestJudge(t *testing.T) {
	no, slow, half := false, 1.4, 0.55
	type (
		runs  = func(id string) *Entry
		likes = func(id string) *Comparison
	)
	starts := func(prefix ...string) func(string) bool {
		return func(id string) bool {
			return slices.ContainsFunc(prefix, func(p string) bool { return strings.HasPrefix(id, p) })
		}
	}
	// against is what stands against a vendor's better path with the ordinary
	// film, then with HDR, and against its other path with the ordinary film.
	type against [3]string
	for _, c := range []struct {
		name          string
		change        func(r *Report, run runs, like likes)
		nvidia, intel string
		against       against
		notes         string
	}{
		{"everything is well", func(*Report, runs, likes) {}, wordPassed, wordPassed, against{}, ""},

		// Each check by itself, on the better path: the other one carries on.
		{"a key frame is missing", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").MissingMs = []int64{3003} }, wordPassed, wordPassed, against{notKeys}, ""},
		{"one too many", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/jump").ExtraMs = []int64{6089} }, wordPassed, wordPassed, against{notKeys}, ""},
		{"a jump that begins on the cut", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/jump").LeadOK = &no }, wordPassed, wordPassed, against{"", notKeys}, ""},
		{"out of order", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").OrderOK = &no }, wordPassed, wordPassed, against{notOrder}, ""},
		{"other times", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/jump").TimesSame = &no }, wordPassed, wordPassed, against{notTimes}, ""},
		{"another header", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/jump").Header = "other" }, wordPassed, wordPassed, against{"", notHeader}, ""},
		{"another header the second time", func(r *Report, run runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/sdr/again", Ended: endedOK, Header: "other"})
		}, wordPassed, wordPassed, against{"", "", notHeader}, ""},
		{"a bad join", func(r *Report, _ runs, like likes) { like("nvidia-full/hdr/jump:join").Lowest = 24 }, wordPassed, wordPassed, against{"", notJoin}, ""},
		{"a join with a frame too few", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/jump:join").Frames = 46 }, wordPassed, wordPassed, against{notJoin}, ""},
		{"a wrong picture", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/whole:picture").Average = 19 }, wordPassed, wordPassed, against{notPicture}, ""},
		{"a wrong frame", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/jump:picture").Lowest = 6 }, wordPassed, wordPassed, against{notPicture}, ""},
		{"a frame too many", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/jump:picture").Frames = 97 }, wordPassed, wordPassed, against{notPicture}, ""},
		{"a picture somebody has to look at", func(r *Report, _ runs, like likes) { like("nvidia-full/hdr/whole:picture").Average = 28.7 }, wordPassed, wordPassed, against{"", notSure}, ""},
		{"a comparison that took too long", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/hdr/whole:picture")
			c.Ended, c.Frames = timeLimit, 40
		}, wordPassed, wordPassed, against{"", notSure}, ""},
		{"too many bits", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").AverageKbit = 12600 }, wordPassed, wordPassed, against{notRate}, ""},
		{"a run that fails", func(r *Report, run runs, _ likes) { fails(run("nvidia-full/hdr/speed"), endedFailed, thisFilm) }, wordPassed, wordPassed, against{"", notRan}, ""},
		{"a run nobody can read", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/whole").Unread = endedFailed }, wordPassed, wordPassed, against{"", notRan}, ""},
		{"too slow", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/speed").Speed = &slow }, wordPassed, wordPassed, against{"", notSpeed + " " + notFaster}, ""},
		{"too slow once it is warm", func(r *Report, run runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-full/hdr/long", Ended: endedOK, Speed: &slow})
		}, wordPassed, wordPassed, against{"", notSpeed + " " + notFaster}, ""},

		// What the vendor comes to when both its paths have something.
		{"HDR on neither path", func(r *Report, run runs, _ likes) {
			run("nvidia-full/hdr/speed").Speed, run("nvidia-encode/hdr/speed").Speed = &slow, &slow
		}, wordOrdinary, wordPassed, against{"", notSpeed + " " + notFaster}, ""},
		{"somebody has to look", func(r *Report, run runs, like likes) {
			like("nvidia-full/sdr/whole:picture").Lowest, like("nvidia-encode/sdr/whole:picture").Lowest = 20, 20
		}, wordLook, wordPassed, against{notSure, "", notSure}, ""},
		{"somebody has to look, and one is slow", func(r *Report, run runs, like likes) {
			like("nvidia-full/sdr/whole:picture").Lowest, like("nvidia-encode/sdr/whole:picture").Lowest = 20, 20
			run("nvidia-full/sdr/speed").Speed = &slow
		}, wordLook, wordPassed, against{notSure + " " + notSpeed + " " + notFaster, "", notSure}, ""},
		{"not worth it", func(r *Report, run runs, _ likes) {
			run("nvidia-full/sdr/speed").Speed, run("nvidia-encode/sdr/speed").Speed = &slow, &slow
		}, wordNotFaster, wordPassed, against{notSpeed + " " + notFaster, "", notSpeed + " " + notFaster}, ""},
		{"key frames wherever it likes", func(r *Report, run runs, _ likes) {
			for _, id := range []string{"nvidia-full/sdr/whole", "nvidia-encode/sdr/whole", "nvidia-full/hdr/whole"} {
				run(id).ExtraMs = []int64{6089}
			}
		}, wordWrong, wordPassed, against{notKeys, notKeys, notKeys}, ""},
		{"no room for any of it", func(r *Report, run runs, _ likes) {
			for _, e := range r.Runs {
				if vendorOfRun(e.ID) == nvidia && len(strings.Split(e.ID, "/")) == 3 {
					fails(e, endedFailed, busyCard)
				}
			}
			r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return strings.HasPrefix(c.ID, "nvidia") })
		}, wordBusy, wordPassed, against{notRan, notRan, notRan}, ""},
		{"no answer from any of it", func(r *Report, run runs, _ likes) {
			for _, e := range r.Runs {
				if vendorOfRun(e.ID) == nvidia && len(strings.Split(e.ID, "/")) == 3 {
					fails(e, noOutput, "")
				}
			}
			r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return strings.HasPrefix(c.ID, "nvidia") })
		}, wordNoAnswer, wordPassed, against{notRan, notRan, notRan}, ""},

		// The processor, which everything is held against.
		{"the processor's own film is wrong", func(r *Report, run runs, _ likes) { run("software/sdr/jump").MissingMs = []int64{6006} },
			wordTestAtFault, wordTestAtFault, against{notReference, "", notReference}, ""},
		{"the processor cannot do HDR", func(r *Report, run runs, _ likes) {
			fails(run("software/hdr/whole"), timeLimit, "")
			r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return strings.Contains(c.ID, "/hdr/") })
		}, wordOrdinary, wordOrdinary, against{"", notReference}, ""},
		{"no film", func(r *Report, _ runs, _ likes) {
			r.Films[0].AsExpected = false
			takenOut(r, starts("software/sdr", "nvidia-full/sdr", "nvidia-encode/sdr", "intel-full/sdr", "intel-encode/sdr"), noFilm)
		}, wordTestAtFault, wordTestAtFault, against{notMade, "", notMade}, ""},

		// Our own words. A slip in Intel's says nothing about NVIDIA's card.
		{"a word Intel's encoder does not know", func(r *Report, run runs, _ likes) { run("intel-encode/sdr/whole").Class = ourWords }, wordPassed, wordTestAtFault, against{}, ""},
		{"a word NVIDIA's does not know", func(r *Report, run runs, _ likes) { fails(run("nvidia-encode/open"), endedFailed, ourWords) }, wordTestAtFault, wordPassed, against{}, ""},
		{"a word the processor's does not know", func(r *Report, run runs, _ likes) { run("software/hdr/speed").Class = ourWords }, wordTestAtFault, wordTestAtFault, against{}, ""},
		{"a slip in something that decides nothing", func(r *Report, run runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/sdr/target", Ended: endedFailed, Class: ourWords}, &Entry{ID: "decode/nvidia/vp9-8", Ended: endedFailed, Class: ourWords})
		}, wordPassed, wordPassed, against{}, ""},

		// Openings.
		{"no driver, and Windows lists the card", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-encode/open"), endedFailed, noDriver)
			fails(run("intel-encode/open"), endedFailed, didNotOpen)
			r.PC.Adapters = []Adapter{{Vendor: nvidia}, {Vendor: intel}}
		}, wordNoDriver, wordNoDriver, against{}, ""},
		{"nothing there", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-encode/open"), endedFailed, noDriver)
			fails(run("intel-encode/open"), endedFailed, didNotOpen)
			r.PC.Adapters = nil
		}, wordNoCard, wordNoCard, against{}, ""},
		{"a card that is switched off", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-encode/open"), endedFailed, noDevice)
			fails(run("intel-encode/open"), endedFailed, noDevice)
		}, wordNoCard, wordNoCard, against{}, ""},
		{"it works in Windows and does not open", func(r *Report, run runs, _ likes) { fails(run("intel-encode/open"), endedFailed, didNotOpen) }, wordPassed, wordFailed, against{}, ""},
		{"too old", func(r *Report, run runs, _ likes) { fails(run("nvidia-encode/open"), endedFailed, driverTooOld) }, wordTooOld, wordPassed, against{}, ""},
		{"a game", func(r *Report, run runs, _ likes) { fails(run("nvidia-encode/open"), endedFailed, busyCard) }, wordBusy, wordPassed, against{}, ""},
		{"nobody knows", func(r *Report, run runs, _ likes) { fails(run("nvidia-encode/open"), endedFailed, unknownClass) }, wordFailed, wordPassed, against{}, ""},
		{"no answer at once", func(r *Report, run runs, _ likes) { fails(run("nvidia-encode/open"), noOutput, "") }, wordNoAnswer, wordPassed, against{}, ""},
		{"the card is in trouble", func(r *Report, run runs, _ likes) { fails(run("nvidia-encode/open"), endedFailed, badState) }, wordNoAnswer, wordPassed, against{}, ""},
		{"no answer later", func(r *Report, _ runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/open-check-2", Ended: endedFailed, Class: unknownClass})
		}, wordNoAnswer, wordPassed, against{}, ""},
		{"it answered when asked again", func(r *Report, _ runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/open-check", Ended: endedOK})
		}, wordPassed, wordPassed, against{}, ""},
		{"stuck", func(r *Report, run runs, _ likes) { fails(run("intel-full/hdr/whole"), wasStuck, "") }, wordPassed, wordStuck, against{}, ""},
		{"the second chance worked", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-encode/open"), endedFailed, refused)
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/open-500", Ended: endedOK})
		}, wordPassed, wordPassed, against{}, ""},
		{"it did not", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-encode/open"), endedFailed, refused)
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/open-500", Ended: endedFailed, Class: refused}, &Entry{ID: "nvidia-encode/open-plain", Ended: endedOK})
		}, wordFailed, wordPassed, against{}, ""},

		// Tests that ended early.
		{"a film after what decides", func(r *Report, _ runs, _ likes) {
			r.State, r.Cause = stateCancelled, "film"
			takenOut(r, starts("intel-encode/sdr", "intel-encode/hdr", "intel-full"), stopped)
		}, wordPassed, wordNotFinished, against{}, "film-started"},
		{"the owner in the middle of it", func(r *Report, run runs, _ likes) {
			r.State, r.Cause = stateCancelled, "owner"
			run("nvidia-full/hdr/speed").Ended = wasCancelled
			takenOut(r, starts("intel-"), stopped)
		}, wordNotFinished, wordNothingYet, against{"", notMade}, "stopped"},
		{"closed while a picture was compared", func(r *Report, _ runs, _ likes) {
			r.State, r.Cause = stateCancelled, "closing"
			r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return c.ID == "nvidia-encode/sdr/jump:picture" })
		}, wordNotFinished, wordPassed, against{"", "", notMade}, "closed"},
		{"out of time", func(r *Report, _ runs, _ likes) {
			r.State = stateOutOfTime
			takenOut(r, starts("nvidia-encode/hdr", "nvidia-full/hdr", "intel-"), noTime)
		}, wordNotFinished, wordNothingYet, against{"", notMade}, "out-of-time"},
		{"the PC went down with Intel's", func(r *Report, _ runs, _ likes) {
			r.State = stateWentDown
			takenOut(r, starts("intel-full"), "")
			r.Runs = append(r.Runs, &Entry{ID: "intel-full/sdr/whole", Ended: wentDown})
		}, wordPassed, wordWentDown, against{}, ""},
		{"the disk is full", func(r *Report, _ runs, _ likes) {
			r.State = stateUnwritten
			takenOut(r, starts("nvidia-full", "nvidia-encode/hdr", "intel-"), notWritten)
		}, wordNotFinished, wordNothingYet, against{notMade, notMade}, "could-not-write"},

		{"this way was given up", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-full/sdr/whole"), endedFailed, unknownClass)
			takenOut(r, func(id string) bool { return id != "nvidia-full/sdr/whole" && strings.HasPrefix(id, "nvidia-full") }, pathGone)
		}, wordPassed, wordPassed, against{notRan + " " + notMade, notMade}, ""},
		{"no words for Intel here", func(r *Report, _ runs, _ likes) { takenOut(r, starts("intel-"), onlyWindows) }, wordPassed, wordNotTried, against{}, ""},
		{"no encoder for NVIDIA here", func(r *Report, _ runs, _ likes) { takenOut(r, starts("nvidia-"), notHere) }, wordNotTried, wordPassed, against{notMade, notMade, notMade}, ""},

		// Notes.
		{"on battery at the end, asleep, and a game", func(r *Report, run runs, _ likes) {
			n := 35
			r.PC.PowerAtEnd.Source = "battery"
			r.NvidiaSmi = []NvidiaSmi{{BusyPercent: &n}}
			run("software/hdr/speed").Slept = true
		}, wordPassed, wordPassed, against{}, "battery slept busy"},
	} {
		r := changed(t, c.change)
		v := Judge(r)
		n, i := v.Vendors[nvidia], v.Vendors[intel]
		if n.Word != c.nvidia || i.Word != c.intel {
			t.Errorf("%s: NVIDIA %s and Intel %s, not %s and %s. Against: %v", c.name, n.Word, i.Word, c.nvidia, c.intel, n.Against)
		}
		if c.against != (against{}) {
			got := against{strings.Join(n.Against[nvidiaFull]["sdr"], " "), strings.Join(n.Against[nvidiaFull]["hdr"], " "), strings.Join(n.Against[nvidiaEncode]["sdr"], " ")}
			if got != c.against {
				t.Errorf("%s: against it stand %q, not %q", c.name, got, c.against)
			}
		}
		if got := strings.Join(v.Notes, " "); got != c.notes {
			t.Errorf("%s: the notes are %q, not %q", c.name, got, c.notes)
		}
		if v.State != r.State || v.Started != r.Started {
			t.Errorf("%s: %+v", c.name, v)
		}
	}

	// The speeds. Of the first path that passed; of the first that was measured
	// if none did; and never more than was measured.
	fast := 6.99
	v := Judge(changed(t, func(r *Report, run runs, like likes) {
		run("nvidia-full/hdr/speed").Speed = &fast
		run("software/hdr/speed").Speed = &half
		like("nvidia-full/sdr/whole:picture").Average = 10
	}))
	if n := v.Vendors[nvidia].Speeds; *n.Ordinary != 9 || *n.HDR != 6 {
		t.Errorf("NVIDIA's speeds are %v and %v", *n.Ordinary, *n.HDR)
	}
	if *v.Processor.Ordinary != 5 || *v.Processor.HDR != 0.5 {
		t.Errorf("the processor's are %v and %v", *v.Processor.Ordinary, *v.Processor.HDR)
	}
	v = Judge(changed(t, func(r *Report, run runs, _ likes) {
		run("nvidia-full/sdr/speed").Speed, run("nvidia-encode/sdr/speed").Speed = &slow, &half
		r.Runs = append(r.Runs, &Entry{ID: "nvidia-full/hdr/long", Ended: endedOK, Speed: &slow})
	}))
	if n := v.Vendors[nvidia].Speeds; *n.Ordinary != 1 || *n.HDR != 3 {
		t.Errorf("NVIDIA's speeds are %v and %v", *n.Ordinary, *n.HDR)
	}
	for in, want := range map[float64]float64{14.99: 14, 3: 3, 2.99: 2.5, 2.4: 2, 1.02: 1, 0.7: 0.5, 0.49: 0} {
		if got := rounded(&in); *got != want {
			t.Errorf("%v is said as %v", in, *got)
		}
	}
	if rounded(nil) != nil {
		t.Error("a speed that was not measured is said")
	}

	// A driver that is too old: which it is, and which is needed.
	old := changed(t, func(r *Report, run runs, _ likes) {
		fails(run("nvidia-encode/open"), endedFailed, driverTooOld)
		run("nvidia-encode/open").Said = []string{"[h264_nvenc] [error] The minimum required Nvidia driver for nvenc is 522.25 or newer"}
		r.PC.Adapters[0].PublicDriver = "472.12"
	})
	if n := Judge(old).Vendors[nvidia]; n.DriverFound != "472.12" || n.DriverNeeded != "522.25" {
		t.Errorf("found %q, needed %q", n.DriverFound, n.DriverNeeded)
	}
	old.PC.Adapters, old.Runs[0].Said = nil, nil
	if n := Judge(old).Vendors[nvidia]; n.Word != wordTooOld || n.DriverFound != "" || n.DriverNeeded != "" {
		t.Errorf("when nobody knows: %+v", n)
	}
}

// Judge is asked at any time, also when there is no report yet or a test is
// going on, and always has both vendors.
func TestJudgeOfNothing(t *testing.T) {
	for _, r := range []*Report{nil, {}, {State: stateRunning}} {
		v := Judge(r)
		if len(v.Vendors) != 2 || v.Vendors[nvidia].Word != wordNothingYet || v.Vendors[intel].Word != wordNothingYet || v.Notes == nil || v.DownWith != "" {
			t.Errorf("%+v: %+v", r, v)
		}
	}
	before := wellRun()
	r := wellRun()
	Judge(r)
	if !reflect.DeepEqual(r, before) {
		t.Error("judging a report changed it")
	}
}

// The words a page has to have a sentence for. They are in the document, in
// section 4; a new one needs one.
func TestTheWords(t *testing.T) {
	r := wellRun()
	got := asJSON(t, Judge(r))
	for _, name := range []string{`"state"`, `"vendors"`, `"nvidia":{"word":"passed","listed":true,"speeds":{"ordinary":14,"hdr":6}`, `"processor":{"ordinary":5,"hdr":2.5}`, `"amd":false`, `"notes":[]`, `"started"`} {
		if !strings.Contains(got, name) {
			t.Errorf("%s is not in %s", name, got)
		}
	}
}

// Whether a path has done well enough to be measured for half a minute.
func TestWorthwhile(t *testing.T) {
	no := false
	for name, c := range map[string]struct {
		change func(r *Report, run func(string) *Entry, like func(string) *Comparison)
		want   [3]bool // software, nvidia-full, nvidia-encode
	}{
		"well": {func(*Report, func(string) *Entry, func(string) *Comparison) {}, [3]bool{true, true, true}},
		"a picture to look at, and many bits": {func(r *Report, run func(string) *Entry, like func(string) *Comparison) {
			like("nvidia-full/hdr/whole:picture").Average = 25
			run("nvidia-full/hdr/whole").AverageKbit = 20000
		}, [3]bool{true, true, true}},
		"a wrong picture": {func(r *Report, _ func(string) *Entry, like func(string) *Comparison) {
			like("nvidia-full/hdr/whole:picture").Average = 15
		}, [3]bool{true, false, true}},
		"key frames where it likes": {func(r *Report, run func(string) *Entry, _ func(string) *Comparison) {
			run("nvidia-encode/sdr/whole").OrderOK = &no
		}, [3]bool{true, true, false}},
		"nothing to hold it against": {func(r *Report, run func(string) *Entry, _ func(string) *Comparison) {
			run("software/hdr/jump").OrderOK = &no
		}, [3]bool{false, false, false}},
	} {
		r := changed(t, c.change)
		if got := [3]bool{worthwhile(r, software, "hdr"), worthwhile(r, nvidiaFull, "hdr"), worthwhile(r, nvidiaEncode, "hdr")}; got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
