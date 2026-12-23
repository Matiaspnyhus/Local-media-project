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
	yes, soon := true, int64(700)
	look := Look{Format: "yuv420p", Width: 1920, Height: 1080, Shape: "1:1", Range: "tv", Space: "bt709", Transfer: "bt709", Primaries: "bt709"}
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
			one := Entry{OrderOK: &yes, Header: path + film, AverageKbit: 9000, FirstChunkMs: &soon,
				Marks: &Marks{Profile: "High", Level: 40, File: look, Frame: look}}
			if path != software {
				one.TimesSame = &yes
			}
			add(base+"whole", one)
			one.LeadOK = &yes
			add(base+"jump", one)
			r.Comparisons = append(r.Comparisons, &Comparison{ID: base + "jump:join", Frames: 47, Wanted: 47, Average: 40, Lowest: 38, Ended: endedOK})
			if path != software {
				r.Comparisons = append(r.Comparisons,
					&Comparison{ID: base + "whole:picture", Frames: 240, Wanted: 240, Average: 41, Lowest: 37, Y: 41, U: 39, V: 38, Ended: endedOK},
					&Comparison{ID: base + "jump:picture", Frames: 96, Wanted: 96, Average: 40, Lowest: 36, Y: 40, U: 38, V: 37, Ended: endedOK})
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
	yes, no, slow, half, late := true, false, 1.4, 0.55, int64(19000)
	type (
		runs  = func(id string) *Entry
		likes = func(id string) *Comparison
	)
	starts := func(prefix ...string) func(string) bool {
		return func(id string) bool {
			return slices.ContainsFunc(prefix, func(p string) bool { return strings.HasPrefix(id, p) })
		}
	}
	// speeds sets what was measured for a path: with the ordinary film and with HDR.
	speeds := func(run runs, of map[string][2]float64) {
		for path, v := range of {
			run(path+"/sdr/speed").Speed, run(path+"/hdr/speed").Speed = &v[0], &v[1]
		}
	}
	// everyFilm has every run of NVIDIA's that makes a film end in some way.
	everyFilm := func(r *Report, end func(e *Entry)) {
		for _, e := range r.Runs {
			if vendorOfRun(e.ID) == nvidia && len(strings.Split(e.ID, "/")) == 3 {
				end(e)
			}
		}
		r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return strings.HasPrefix(c.ID, "nvidia") })
	}
	noHDR := func(r *Report) {
		r.Comparisons = slices.DeleteFunc(r.Comparisons, func(c *Comparison) bool { return strings.Contains(c.ID, "/hdr/") })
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
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/sdr/again", Ended: endedOK, Header: "other", OrderOK: &yes})
		}, wordPassed, wordPassed, against{"", "", notHeader}, ""},
		{"a bad join", func(r *Report, _ runs, like likes) { like("nvidia-full/hdr/jump:join").Lowest = 24 }, wordPassed, wordPassed, against{"", notJoin}, ""},
		{"a join with a frame too few", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/jump:join").Frames = 46 }, wordPassed, wordPassed, against{notJoin}, ""},
		{"a wrong picture", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/whole:picture").U = 19 }, wordPassed, wordPassed, against{notPicture}, ""},
		{"a wrong frame", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/jump:picture").Lowest = 6 }, wordPassed, wordPassed, against{notPicture}, ""},
		{"a frame too many", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/jump:picture").Frames = 97 }, wordPassed, wordPassed, against{notPicture}, ""},
		{"a picture somebody has to look at", func(r *Report, _ runs, like likes) { like("nvidia-full/hdr/whole:picture").Y = 28.7 }, wordPassed, wordPassed, against{"", notSure}, ""},
		// Colours a fifth too weak, at full size: the mix of the three parts is far
		// above any limit, and one of the parts is not.
		{"a pale picture", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/hdr/whole:picture")
			c.Average, c.Lowest, c.Y, c.U, c.V = 31.2, 31.0, 46.3, 27.4, 25.8
		}, wordPassed, wordPassed, against{"", notSure}, ""},
		{"colours a tenth too weak", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/sdr/whole:picture")
			c.Average, c.Lowest, c.Y, c.U, c.V = 34.1, 33.5, 44.5, 29.8, 29.4
		}, wordPassed, wordPassed, against{notSure}, ""},

		// Only a comparison that came to its end can say that a picture is wrong.
		{"a comparison that took too long", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/hdr/whole:picture")
			c.Ended, c.Frames = timeLimit, 40
		}, wordPassed, wordPassed, against{"", notSure}, ""},
		{"one that took too long to begin", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/hdr/jump:picture")
			*c = Comparison{ID: c.ID, Wanted: c.Wanted, Ended: timeLimit}
		}, wordPassed, wordPassed, against{"", notSure}, ""},
		{"one that was not started", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/sdr/whole:picture")
			*c = Comparison{ID: c.ID, Wanted: c.Wanted, Ended: notStarted}
		}, wordPassed, wordPassed, against{notSure}, ""},
		{"one that could not be ended", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/whole:picture").Ended = wasStuck }, wordPassed, wordPassed, against{notSure}, ""},
		{"a join nobody could look at in time", func(r *Report, _ runs, like likes) {
			c := like("nvidia-full/sdr/jump:join")
			*c = Comparison{ID: c.ID, Wanted: c.Wanted, Ended: timeLimit}
		}, wordPassed, wordPassed, against{notSure}, ""},
		{"none of NVIDIA's in time", func(r *Report, _ runs, like likes) {
			for _, c := range r.Comparisons {
				if strings.HasPrefix(c.ID, "nvidia") {
					*c = Comparison{ID: c.ID, Wanted: c.Wanted, Ended: timeLimit}
				}
			}
		}, wordLook, wordPassed, against{notSure, notSure, notSure}, ""},
		{"a film that cannot be compared", func(r *Report, _ runs, like likes) { like("nvidia-full/sdr/whole:picture").Ended = endedFailed }, wordPassed, wordPassed, against{notPicture}, ""},

		// What a film says of itself.
		{"it calls itself HDR in the file", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/whole").Marks.File.Transfer = "smpte2084" }, wordPassed, wordPassed, against{"", notMarks}, ""},
		{"and in the picture alone", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/jump").Marks.Frame.Primaries = "bt2020" }, wordPassed, wordPassed, against{"", notMarks}, ""},
		{"it calls its range the full one", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks.Frame.Range = "pc" }, wordPassed, wordPassed, against{notMarks}, ""},
		{"ten bits", func(r *Report, run runs, _ likes) {
			m := run("nvidia-full/sdr/whole").Marks
			m.Profile, m.File.Format, m.Frame.Format = "High 10", "yuv420p10le", "yuv420p10le"
		}, wordPassed, wordPassed, against{notMarks}, ""},
		{"dots that are not square", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks.File.Shape = "4:3" }, wordPassed, wordPassed, against{notMarks}, ""},
		{"another profile", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks.Profile = "Main" }, wordPassed, wordPassed, against{notMarks}, ""},
		{"nothing said about the dots", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks.Frame.Shape = "" }, wordPassed, wordPassed, against{}, ""},
		{"nothing said in the picture about colours", func(r *Report, run runs, _ likes) {
			m := run("nvidia-full/sdr/whole").Marks
			m.Frame.Range, m.Frame.Space, m.Frame.Transfer, m.Frame.Primaries = "", "", "", ""
		}, wordPassed, wordPassed, against{notSure}, ""},
		{"nobody could read what it says", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks = nil }, wordPassed, wordPassed, against{notSure}, ""},
		{"it asks more of a device", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks.Level = 62 }, wordPassed, wordPassed, against{notLevel}, ""},
		{"it asks less", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").Marks.Level = 31 }, wordPassed, wordPassed, against{}, ""},

		{"too many bits", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/whole").AverageKbit = 12600 }, wordPassed, wordPassed, against{notRate}, ""},
		// The processor's own jump takes 1.19 times the ceiling.
		{"many bits in a jump", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/jump").AverageKbit = 13500 }, wordPassed, wordPassed, against{}, ""},
		{"too many in a jump", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/jump").AverageKbit = 14100 }, wordPassed, wordPassed, against{notRate}, ""},
		{"a long wait after a jump", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/jump").FirstChunkMs = &late }, wordPassed, wordPassed, against{notPrompt}, ""},
		{"a long wait after every jump", func(r *Report, run runs, _ likes) {
			run("nvidia-full/sdr/jump").FirstChunkMs, run("nvidia-encode/sdr/jump").FirstChunkMs = &late, &late
		}, wordLook, wordPassed, against{notPrompt, "", notPrompt}, ""},
		{"no longer than the processor's by much", func(r *Report, run runs, _ likes) {
			processor := int64(6400)
			run("software/sdr/jump").FirstChunkMs, run("nvidia-full/sdr/jump").FirstChunkMs = &processor, &late
		}, wordPassed, wordPassed, against{}, ""},
		{"a run that fails", func(r *Report, run runs, _ likes) { fails(run("nvidia-full/hdr/speed"), endedFailed, thisFilm) }, wordPassed, wordPassed, against{"", notRan}, ""},
		{"a run nobody can read", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/whole").Unread = endedFailed }, wordPassed, wordPassed, against{"", notRan}, ""},
		{"too slow", func(r *Report, run runs, _ likes) { run("nvidia-full/hdr/speed").Speed = &slow }, wordPassed, wordPassed, against{"", notSpeed + " " + notFaster}, ""},
		{"too slow once it is warm", func(r *Report, run runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-full/hdr/long", Ended: endedOK, Speed: &slow})
		}, wordPassed, wordPassed, against{"", notSpeed + " " + notFaster}, ""},
		{"a key frame of its own after two minutes", func(r *Report, run runs, _ likes) {
			fast := 6.1
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-full/hdr/long", Ended: endedOK, Speed: &fast, ExtraMs: []int64{121333}})
		}, wordPassed, wordPassed, against{"", notKeys}, ""},
		{"one missing in the speed run", func(r *Report, run runs, _ likes) { run("nvidia-full/sdr/speed").MissingMs = []int64{9009} }, wordPassed, wordPassed, against{notKeys}, ""},
		{"the same with the processor", func(r *Report, run runs, _ likes) {
			run("nvidia-full/sdr/speed").MissingMs, run("software/sdr/speed").MissingMs = []int64{9009}, []int64{9009}
		}, wordPassed, wordPassed, against{}, ""},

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
		{"somebody has to look at the HDR", func(r *Report, run runs, like likes) {
			like("nvidia-full/hdr/whole:picture").U = 30
			run("nvidia-encode/hdr/speed").Speed = &slow
		}, wordHDRLook, wordPassed, against{"", notSure}, ""},
		{"a gain with HDR only", func(r *Report, run runs, _ likes) {
			run("nvidia-full/sdr/speed").Speed, run("nvidia-encode/sdr/speed").Speed = &slow, &slow
		}, wordHDR, wordPassed, against{notSpeed + " " + notFaster, "", notSpeed + " " + notFaster}, ""},
		// These figures were made up by whoever checked this package first: a
		// processor so strong that the card is a little slower with ordinary films.
		{"a strong processor", func(r *Report, run runs, _ likes) {
			speeds(run, map[string][2]float64{software: {11.7, 1.46}, nvidiaFull: {11.4, 5.9}, nvidiaEncode: {10.9, 1.4}})
		}, wordHDR, wordHDR, against{notFaster, "", notFaster}, ""},
		{"no gain with either", func(r *Report, run runs, _ likes) {
			speeds(run, map[string][2]float64{software: {11.7, 6.3}, nvidiaFull: {11.4, 5.9}, nvidiaEncode: {10.9, 3.4}})
		}, wordNotFaster, wordNotFaster, against{notFaster, notFaster, notFaster}, ""},
		{"a gain, and still too slow", func(r *Report, run runs, _ likes) {
			speeds(run, map[string][2]float64{software: {1.0, 0.4}, nvidiaFull: {2.5, 1.1}, nvidiaEncode: {2.2, 0.6}})
		}, wordNotEnough, wordPassed, against{notSpeed, notSpeed, notSpeed}, ""},
		{"too slow, and nobody knows how fast the processor is", func(r *Report, run runs, _ likes) {
			speeds(run, map[string][2]float64{nvidiaFull: {2.5, 1.1}, nvidiaEncode: {2.2, 0.6}})
			run("software/sdr/speed").Speed, run("software/hdr/speed").Speed = nil, nil
		}, wordNotEnough, wordPassed, against{notSpeed, notSpeed, notSpeed}, ""},

		// HDR that could not be tried is not HDR that did not pass.
		{"no HDR film", func(r *Report, _ runs, _ likes) {
			r.Films[1].AsExpected = false
			takenOut(r, func(id string) bool { return strings.Contains(id, "/hdr/") }, noFilm)
		}, wordHDRUntried, wordHDRUntried, against{"", notMade}, ""},
		{"the processor has no HDR ready to compare with", func(r *Report, run runs, _ likes) {
			fails(run("software/hdr/whole"), timeLimit, "")
			noHDR(r)
		}, wordHDRUntried, wordHDRUntried, against{"", notReference}, ""},
		{"no gain with ordinary films, and no HDR film", func(r *Report, run runs, _ likes) {
			run("nvidia-full/sdr/speed").Speed, run("nvidia-encode/sdr/speed").Speed = &slow, &slow
			takenOut(r, func(id string) bool { return strings.Contains(id, "/hdr/") }, noFilm)
		}, wordHDRUntried, wordHDRUntried, against{notSpeed + " " + notFaster, notMade, notSpeed + " " + notFaster}, ""},
		{"HDR was tried, and the card could not", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-full/hdr/whole"), endedFailed, thisFilm)
			fails(run("nvidia-full/hdr/jump"), endedFailed, thisFilm)
			fails(run("nvidia-encode/hdr/speed"), endedFailed, thisFilm)
		}, wordOrdinary, wordPassed, against{"", notRan}, ""},
		{"key frames wherever it likes", func(r *Report, run runs, _ likes) {
			for _, id := range []string{"nvidia-full/sdr/whole", "nvidia-encode/sdr/whole", "nvidia-full/hdr/whole"} {
				run(id).ExtraMs = []int64{6089}
			}
		}, wordWrong, wordPassed, against{notKeys, notKeys, notKeys}, ""},
		// "Wrong" is only said of films that came out.
		{"no room for any of it", func(r *Report, _ runs, _ likes) { everyFilm(r, func(e *Entry) { fails(e, endedFailed, busyCard) }) },
			wordBusy, wordPassed, against{notRan, notRan, notRan}, ""},
		{"no answer from any of it", func(r *Report, _ runs, _ likes) { everyFilm(r, func(e *Entry) { fails(e, noOutput, "") }) },
			wordNoAnswer, wordPassed, against{notRan, notRan, notRan}, ""},
		{"the driver refuses all of it", func(r *Report, _ runs, _ likes) { everyFilm(r, func(e *Entry) { fails(e, endedFailed, refused) }) },
			wordFailed, wordPassed, against{notRan, notRan, notRan}, ""},
		{"all of it fails, and nobody knows why", func(r *Report, _ runs, _ likes) { everyFilm(r, func(e *Entry) { fails(e, endedFailed, unknownClass) }) },
			wordFailed, wordPassed, against{notRan, notRan, notRan}, ""},
		{"one way had no room, and the other did not answer", func(r *Report, _ runs, _ likes) {
			everyFilm(r, func(e *Entry) {
				if fails(e, endedFailed, busyCard); strings.HasPrefix(e.ID, nvidiaEncode) {
					fails(e, timeLimit, "")
				}
			})
		}, wordNoAnswer, wordPassed, against{notRan, notRan, notRan}, ""},
		{"nothing of it was started", func(r *Report, _ runs, _ likes) { everyFilm(r, func(e *Entry) { fails(e, notStarted, "") }) },
			wordTestAtFault, wordPassed, against{notMade, notMade, notMade}, ""},
		{"nothing of it could be kept", func(r *Report, _ runs, _ likes) {
			everyFilm(r, func(e *Entry) { *e = Entry{ID: e.ID, Ended: endedOK, Unread: notWritten} })
		}, wordTestAtFault, wordPassed, against{notMade, notMade, notMade}, ""},
		{"nothing of it could be listed in time", func(r *Report, _ runs, _ likes) {
			everyFilm(r, func(e *Entry) { *e = Entry{ID: e.ID, Ended: endedOK, Unread: timeLimit} })
		}, wordTestAtFault, wordPassed, against{notMade, notMade, notMade}, ""},
		{"one film came out, and wrong", func(r *Report, _ runs, _ likes) {
			everyFilm(r, func(e *Entry) {
				if e.ID != "nvidia-full/hdr/whole" {
					fails(e, endedFailed, refused)
				}
				e.ExtraMs = []int64{6089}
			})
		}, wordWrong, wordPassed, against{notRan, notRan + " " + notKeys + " " + notMade, notRan}, ""},

		// The processor, which everything is held against.
		{"the processor's own film is wrong", func(r *Report, run runs, _ likes) { run("software/sdr/jump").MissingMs = []int64{6006} },
			wordTestAtFault, wordTestAtFault, against{notReference, "", notReference}, ""},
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
		{"no room when asked again", func(r *Report, _ runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/open-check", Ended: endedFailed, Class: busyCard}, &Entry{ID: "nvidia-encode/open-check-2", Ended: endedFailed, Class: busyCard})
		}, wordBusy, wordPassed, against{}, ""},
		{"no room for a moment", func(r *Report, _ runs, _ likes) {
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-encode/open-check", Ended: endedFailed, Class: busyCard}, &Entry{ID: "nvidia-encode/open-check-2", Ended: endedOK})
		}, wordPassed, wordPassed, against{}, ""},
		{"no driver, and Windows did not say which cards there are", func(r *Report, run runs, _ likes) {
			fails(run("nvidia-encode/open"), endedFailed, noDriver)
			fails(run("intel-encode/open"), endedFailed, didNotOpen)
			r.PC.Adapters, r.NotKnown = nil, []string{"adapters"}
		}, wordNoneFound, wordNoneFound, against{}, ""},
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

		{"the disk was full before there was a film", func(r *Report, _ runs, _ likes) {
			r.State, r.Films = stateUnwritten, []Film{{ID: "sdr", Ended: endedFailed, Class: diskFull}}
			takenOut(r, func(id string) bool { return strings.Count(id, "/") == 2 }, notWritten)
		}, wordNotFinished, wordNotFinished, against{notMade, notMade, notMade}, "could-not-write"},
		{"the converter was gone in the middle", func(r *Report, run runs, _ likes) {
			r.State = stateNoStart
			fails(run("nvidia-full/sdr/whole"), notStarted, "")
			takenOut(r, starts("nvidia-full/sdr/jump", "nvidia-full/sdr/speed", "nvidia-full/hdr", "nvidia-encode/hdr", "intel-"), noStart)
		}, wordNotFinished, wordNothingYet, against{notMade, notMade}, "could-not-start"},
		{"it was gone before a card was opened", func(r *Report, run runs, _ likes) {
			r.State = stateNoStart
			takenOut(r, starts("nvidia-encode/open-", "nvidia-encode/sdr", "nvidia-encode/hdr", "nvidia-full", "intel-", "software"), noStart)
			fails(run("nvidia-encode/open"), notStarted, "")
		}, wordNothingYet, wordNothingYet, against{notMade, notMade, notMade}, "could-not-start"},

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
		{"asleep while a film was made", func(r *Report, _ runs, _ likes) { r.Slept = true }, wordPassed, wordPassed, against{}, "slept"},
		{"no room for a second film", func(r *Report, _ runs, _ likes) {
			v := 3.1
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-full/hdr/pair-1", Ended: endedOK, Speed: &v}, &Entry{ID: "nvidia-full/hdr/pair-2", Ended: endedFailed, Class: busyCard})
		}, wordPassed, wordPassed, against{}, "two-at-once"},
		{"two at once, and both well", func(r *Report, _ runs, _ likes) {
			v := 3.1
			r.Runs = append(r.Runs, &Entry{ID: "nvidia-full/hdr/pair-1", Ended: endedOK, Speed: &v}, &Entry{ID: "nvidia-full/hdr/pair-2", Ended: endedOK, Speed: &v})
		}, wordPassed, wordPassed, against{}, ""},
		{"the HDR of phones comes out wrong", func(r *Report, run runs, _ likes) {
			for _, path := range []string{software, nvidiaFull} {
				e := *run(path + "/hdr/whole")
				e.ID, e.TimesSame = path+"/hlg/whole", run("nvidia-full/hdr/whole").TimesSame
				r.Runs = append(r.Runs, &e)
			}
			r.Comparisons = append(r.Comparisons, &Comparison{ID: "nvidia-full/hlg/whole:picture", Frames: 72, Wanted: 72, Average: 9, Lowest: 8.8, Y: 7.6, U: 24, V: 22, Ended: endedOK})
		}, wordPassed, wordPassed, against{}, "phone-hdr"},
		{"a long jump leaves key frames out", func(r *Report, run runs, _ likes) {
			for _, path := range []string{software, nvidiaEncode} {
				for _, kind := range []string{"/whole", "/jump"} {
					e := *run(path + "/sdr" + kind)
					e.ID, e.MissingMs = path+"/gaps"+kind, nil
					if e.AverageKbit = 4500; path != software {
						e.MissingMs = []int64{9009}
					}
					r.Runs = append(r.Runs, &e)
				}
			}
		}, wordPassed, wordPassed, against{}, "far-jump"},
		{"the film for long jumps could not be made", func(r *Report, _ runs, _ likes) {
			r.NotTried = append(r.NotTried, NotTried{"nvidia-full/far/whole", noFilm}, NotTried{"nvidia-full/far/jump", noFilm}, NotTried{"nvidia-full/hdr/pair-1", cardBusy})
		}, wordPassed, wordPassed, against{}, ""},
	} {
		r := changed(t, c.change)
		v := Judge(r)
		n, i := v.Vendors[nvidia], v.Vendors[intel]
		if n.Word != c.nvidia || i.Word != c.intel {
			t.Errorf("%s: NVIDIA %s and Intel %s, not %s and %s. Against: %v", c.name, n.Word, i.Word, c.nvidia, c.intel, n.Against)
		}
		// (Where NVIDIA's card passes, nothing listed means that nothing stands
		// against it. Where it does not, that the list is left to the reader.)
		if c.against != (against{}) || c.nvidia == wordPassed {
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

	// The speeds. Of the path that came to the most; of the first that was
	// measured if none came to anything; and never more than was measured.
	fast := 6.99
	v := Judge(changed(t, func(r *Report, run runs, like likes) {
		run("nvidia-full/hdr/speed").Speed = &fast
		run("software/hdr/speed").Speed = &half
		like("nvidia-full/sdr/whole:picture").V = 10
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
	// Where none passes, one that is only too slow is quoted before one that is wrong.
	v = Judge(changed(t, func(r *Report, run runs, like likes) {
		speeds(run, map[string][2]float64{software: {1, 0.4}, nvidiaFull: {9.9, 1.1}, nvidiaEncode: {2.6, 0.6}})
		like("nvidia-full/sdr/whole:picture").V = 10
	}))
	if n := v.Vendors[nvidia]; n.Word != wordNotEnough || *n.Speeds.Ordinary != 2.5 || *n.Speeds.HDR != 1 {
		t.Errorf("NVIDIA comes to %s at %v and %v", n.Word, *n.Speeds.Ordinary, *n.Speeds.HDR)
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
			like("nvidia-full/hdr/whole:picture").Y = 25
			run("nvidia-full/hdr/whole").AverageKbit = 20000
		}, [3]bool{true, true, true}},
		"a wrong picture": {func(r *Report, _ func(string) *Entry, like func(string) *Comparison) {
			like("nvidia-full/hdr/whole:picture").Y = 15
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
