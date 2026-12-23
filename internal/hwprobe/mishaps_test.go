package hwprobe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// What can go wrong on a PC around a test, without the card having to do with it:
// the converter is locked away, the disk is full, the PC sleeps, everything takes
// longer than it should. Every one of these was once taken for something the card
// did. So what is asked here is always the same: that the report says what it
// was, and that nothing is said against a card.

// at has something done when a test comes to a step.
func at(stage string, do func()) func(*Options, *bench) {
	return func(o *Options, _ *bench) {
		o.Progress = func(p Progress) {
			if p.Stage == stage {
				do()
			}
		}
	}
}

// movable is the stand-in under a name of its own, so that it can be taken away.
// Taken away means renamed. On Windows it is a copy: nobody can delete a program
// there while it runs, under whatever name, and this one is the test that is
// running. The folder it is in has to go at the end.
func movable(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "converter"+filepath.Ext(self))
	if runtime.GOOS == "windows" || os.Link(self, name) != nil {
		b, err := os.ReadFile(self)
		if err == nil {
			err = os.WriteFile(name, b, 0o700)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return name
}

// rename tries for a while: on Windows something else may have a file open for a
// moment.
func rename(t *testing.T, from, to string) {
	t.Helper()
	if err := patiently(func() error { return os.Rename(from, to) }); err != nil {
		t.Error(err)
	}
}

// Virus scanners take programs away that they do not know, in the middle of
// anything. All that comes after that fails, and the owner must not read that the
// card made wrong films.
func TestConverterTakenAway(t *testing.T) {
	for _, c := range []struct {
		stage string
		probe bool // it is ffprobe that goes
	}{{stageProcessorOrdinary, false}, {stageNvidiaOrdinary, false}, {stageNvidiaOrdinary, true}, {stageSpeeds, false}} {
		gone := movable(t)
		began := time.Now()
		r, _ := tested(t, context.Background(), standIn{}, func(o *Options, b *bench) {
			if c.probe {
				o.FFprobe = gone
			} else {
				o.FFmpeg = gone
			}
			at(c.stage, func() { rename(t, gone, gone+"-locked away") })(o, b)
		})
		v := Judge(r)
		if r.State != stateNoStart || !slices.Equal(v.Notes, []string{"could-not-start"}) {
			t.Errorf("%+v: it ended as %q with the notes %q", c, r.State, v.Notes)
		}
		for _, vendor := range []string{nvidia, intel} {
			if v.Vendors[vendor].Word != wordNotFinished {
				t.Errorf("%+v: %s is %+v", c, vendor, v.Vendors[vendor])
			}
		}
		n := 0
		for _, e := range r.Runs {
			if e.Ended == notStarted || e.Unread == notStarted {
				n++
			}
		}
		if want := 1; c.stage == stageProcessorOrdinary && n != 0 || c.stage != stageProcessorOrdinary && n != want {
			t.Errorf("%+v: %d runs were tried in vain", c, n)
		}
		if took := time.Since(began); took > 30*time.Second {
			t.Errorf("%+v: it took %v", c, took)
		}
	}
}

// The same in the middle of the list of what the cards can decode. A line that
// says "it cannot" would be wrong there: the card was never asked.
func TestConverterTakenAwayWhileDecoding(t *testing.T) {
	gone, away := movable(t), false
	r, _ := tested(t, context.Background(), standIn{}, func(o *Options, b *bench) {
		o.FFmpeg = gone
		leaveOut(stageSpeeds, stageNvidiaCloser, stageIntel, stageWarm)(o, b)
		start := b.start
		b.start = func(c *exec.Cmd) error {
			if words := strings.Join(c.Args, " "); !away && strings.Contains(words, "qsv") && strings.Contains(words, "psnr") {
				rename(t, gone, gone+"-locked away")
				away = true
			}
			return start(c)
		}
	})
	if last := r.Runs[len(r.Runs)-1]; r.State != stateNoStart || last.Ended != notStarted || !strings.HasPrefix(last.ID, "decode/intel/") {
		t.Errorf("%s, the last run is %+v", r.State, last)
	}
	if n, i := r.Decoding[nvidia], r.Decoding[intel]; len(n) != len(samples) || len(i) != 0 {
		t.Errorf("NVIDIA's list has %d lines, and Intel's says %s", len(n), asJSON(t, i))
	}
}

// One that is only held for a moment is waited for, and the run is made again.
func TestConverterHeldForAMoment(t *testing.T) {
	held := movable(t)
	r, _ := tested(t, context.Background(), standIn{}, func(o *Options, b *bench) {
		o.FFmpeg, b.patience = held, 10*time.Second
		leaveOut(stageNvidiaCloser, stageOthers, stageWarm)(o, b)
		at(stageNvidiaOrdinary, func() {
			rename(t, held, held+"-held")
			time.AfterFunc(300*time.Millisecond, func() { rename(t, held+"-held", held) })
		})(o, b)
	})
	ids := idsOf(r)
	i := slices.Index(ids, "nvidia-encode/sdr/whole")
	if i < 0 || ids[i+1] != ids[i] || r.Runs[i].Ended != notStarted || r.Runs[i+1].Ended != endedOK {
		t.Errorf("the runs are %q", ids)
	}
	if v := Judge(r); r.State != stateFinished || len(v.Notes) != 0 || v.Vendors[nvidia].Word != wordPassed || v.Vendors[intel].Word != wordPassed {
		t.Errorf("%s, %+v", r.State, v)
	}
}

// Programs that tidy up may take the folder with the films. Nothing can be
// started in a folder that is not there.
func TestWorkFolderTakenAway(t *testing.T) {
	exe := standIn{How: "pretend"}.use(t)
	o, b := options(t, exe, exe), quickBench()
	at(stageNvidiaOrdinary, func() { rename(t, o.WorkDir, o.WorkDir+"-taken away") })(&o, b)
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	if v := Judge(r); r.State != stateNoStart || v.Vendors[nvidia].Word != wordNotFinished || v.Vendors[intel].Word != wordNotFinished {
		t.Errorf("%s, %+v", r.State, v)
	}
	if disk, err := Latest(o.Dir); err != nil || disk.State != stateNoStart {
		t.Errorf("on the disk: %+v, %v", disk, err)
	}
}

// A PC can go to sleep while a film is being made, listed or compared, and not
// only while one is converted. On Windows the limit is over then when it wakes up.
func TestSleepAnywhere(t *testing.T) {
	short := time.Second // all that is slept in here is over its limit after this
	for name, c := range map[string]struct {
		has   []string
		until string
	}{
		"while the encoders are listed":    {[]string{"-encoders"}, stageNvidiaOrdinary},
		"while the ordinary film is made":  {[]string{" -y -f lavfi", "sdr.mkv"}, stageNvidiaOrdinary},
		"while the film is listed":         {[]string{"packet=pts_time -of", "sdr.mkv"}, stageNvidiaOrdinary},
		"while a converted film is listed": {[]string{"packet=pts_time,dts_time", "nvidia-full-sdr-whole.mp4"}, stageProcessorHDR},
		"while two films are compared":     {[]string{"psnr=stats_file=-", "-i nvidia-full-sdr-whole.mp4"}, stageProcessorHDR},
		"while the HDR film is made":       {[]string{" -y -f lavfi", "hdr.mkv"}, stageNvidiaHDR},
	} {
		here := filepath.Join(t.TempDir(), "here")
		var ahead atomic.Int64
		go func() {
			for range 3000 {
				if _, err := os.Stat(here); err == nil {
					ahead.Store(int64(3 * time.Hour))
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		stop, cancel := context.WithCancelCause(context.Background())
		r, _ := tested(t, stop, standIn{Rules: []answer{{Has: c.has, Only: 1, Hang: true, Touch: here}}}, func(o *Options, b *bench) {
			at(c.until, func() { cancel(ErrStopped) })(o, b)
			b.now = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
			b.limits.ask, b.limits.list, b.limits.like = short, short, short
			b.films = func() map[string]*film {
				all := usualFilms()
				for _, f := range all {
					f.makeLimit = short
				}
				return all
			}
		})
		cancel(nil)
		v := Judge(r)
		if !r.Slept || !slices.Equal(v.Notes, []string{"slept", "stopped"}) {
			t.Errorf("%s: nobody noticed that the PC slept: %q", name, v.Notes)
		}
		for _, f := range r.Films {
			if !f.AsExpected {
				t.Errorf("%s: %+v", name, f)
			}
		}
		if slices.Contains(r.NotKnown, "encoders") {
			t.Errorf("%s: the encoders were not asked for again", name)
		}
		// Only what came after the test was stopped is missing.
		for _, film := range judged {
			if film == "hdr" && c.until != stageNvidiaHDR {
				continue
			}
			if words := readingOf(r).broken(film); len(words) > 0 {
				t.Errorf("%s: %q stand against the processor's own %s", name, words, film)
			}
		}
		if words := v.Vendors[nvidia].Against[nvidiaFull]["sdr"]; !slices.Equal(words, []string{notMade}) || v.Vendors[nvidia].Word != wordNotFinished {
			t.Errorf("%s: %q stand against the card, which is %q", name, words, v.Vendors[nvidia].Word)
		}
	}
}

// What is not measured runs behind everything else the PC does, and may then not
// be done in time. It gets a second turn, with twice the time. Otherwise a PC that
// is busy with something would never have an HDR film to try.
func TestSecondTurn(t *testing.T) {
	quick := func(limit time.Duration) func(*Options, *bench) {
		return func(o *Options, b *bench) {
			decides(o, b)
			b.films = func() map[string]*film {
				all := usualFilms()
				all["hdr"].makeLimit = limit
				return all
			}
		}
	}
	slow := answer{Has: []string{" -y -f lavfi", "hdr.mkv"}, WaitMs: 3200, Work: true} // both times
	r, commands := tested(t, context.Background(), standIn{Rules: []answer{slow}}, quick(3*time.Second))
	n := 0
	for _, c := range commands {
		if slow.fits(c) {
			n++
		}
	}
	if v := Judge(r); n != 2 || v.Vendors[nvidia].Word != wordPassed || len(v.Notes) != 0 {
		t.Errorf("the film was tried %d times: %+v", n, v)
	}

	// A second turn is for a PC that is busy. Where two of them did not help, it is
	// not that: something hangs, and the test must not wait three times as long for
	// all of it.
	hangs := answer{Has: []string{"packet=pts_time,dts_time"}, Hang: true}
	r, commands = tested(t, context.Background(), standIn{Rules: []answer{hangs}}, func(o *Options, b *bench) {
		decides(o, b)
		b.limits.list = 100 * time.Millisecond
	})
	n = 0
	for _, c := range commands {
		if hangs.fits(c) {
			n++
		}
	}
	made := 0
	for _, e := range r.Runs {
		if e.Unread == timeLimit {
			made++
		}
	}
	if made < 6 || n != made+2 || r.State != stateFinished {
		t.Errorf("%s: %d films were made, and there were %d tries to list what is in them", r.State, made, n)
	}

	// If that is not enough either, the card was never tried with such a film, and
	// that is what is said of it.
	slow = answer{Has: slow.Has, Hang: true}
	r, _ = tested(t, context.Background(), standIn{Rules: []answer{slow}}, quick(300*time.Millisecond))
	if v := Judge(r); r.State != stateFinished || v.Vendors[nvidia].Word != wordHDRUntried || whyNot(r)[noFilm] == 0 {
		t.Errorf("%s, %+v, not tried %v", r.State, v.Vendors[nvidia], whyNot(r))
	}
}

// No card can hang when the processor works alone, and everything a card makes is
// held against what the processor made. So its runs get twice as long.
func TestTheProcessorGetsLonger(t *testing.T) {
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	slow := func(encoder string) answer {
		return answer{Has: []string{encoder, "-i sdr.mkv", "-f mp4"}, Not: []string{"-ss", "cuda"}, WaitMs: 4200, Work: true}
	}
	r, _ := tested(t, stop, standIn{Rules: []answer{slow("libx264"), slow("h264_nvenc")}}, func(o *Options, b *bench) {
		b.films = func() map[string]*film {
			all := usualFilms()
			all["sdr"].runLimit = 4 * time.Second
			return all
		}
		at(stageProcessorHDR, func() { cancel(ErrStopped) })(o, b)
	})
	if e := find(t, r, "software/sdr/whole"); e.Ended != endedOK || e.TookMs < 4200 {
		t.Errorf("the processor's run ended as %q after %d ms", e.Ended, e.TookMs)
	}
	if e := find(t, r, "nvidia-encode/sdr/whole"); e.Ended != timeLimit {
		t.Errorf("the card's ended as %q after %d ms", e.Ended, e.TookMs)
	}
}

// A card that is asked whether it still answers may say that it is busy: a game
// is just starting, say. That can be over in a moment.
func TestBusyForAMoment(t *testing.T) {
	odd := answer{Has: []string{"h264_nvenc", "-i sdr.mkv", "-f mp4"}, Only: 1, Said: "[error] nobody knows this", Exit: 1}
	busy := answer{Has: []string{"testsrc2=size=1920x1080", "h264_nvenc"}, Only: 3, Said: "[h264_nvenc @ 0x5581] [error] OpenEncodeSessionEx failed: out of memory (10): (no details)", Exit: 1}
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{odd, busy}}, decides)
	ids := idsOf(r)
	i := slices.Index(ids, "nvidia-encode/open-check")
	if i < 0 || ids[i+1] != "nvidia-encode/open-check-2" || r.Runs[i].Class != busyCard || r.Runs[i+1].Ended != endedOK {
		t.Errorf("the runs are %q", ids)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordPassed || whyNot(r)[cardBusy] != 0 || whyNot(r)[cardGone] != 0 {
		t.Errorf("%+v, not tried %v", v.Vendors[nvidia], whyNot(r))
	}

	// If it goes on, nothing more is tried with the card, and that is why.
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	busy.Only, busy.From = 0, 3
	r, _ = tested(t, stop, standIn{Rules: []answer{odd, busy}}, at(stageOthers, func() { cancel(ErrStopped) }))
	if v := Judge(r); v.Vendors[nvidia].Word != wordBusy || v.Vendors[intel].Word != wordPassed || whyNot(r)[cardBusy] == 0 || whyNot(r)[cardGone] != 0 {
		t.Errorf("%+v, not tried %v", v.Vendors, whyNot(r))
	}
}

// The first time in days that the converter runs, a virus scanner may look at it
// for a while. That is not the same as a converter that is not there.
func TestSlowToAnswer(t *testing.T) {
	exe := standIn{How: "pretend", Log: filepath.Join(t.TempDir(), "commands"),
		Rules: []answer{{Has: []string{"-version"}, Only: 1, WaitMs: 2000, Work: true}}}.use(t)
	o, b := options(t, exe, exe), quickBench()
	if b.limits.version < 30*time.Second {
		t.Errorf("it has only %v to answer", b.limits.version)
	}
	b.limits.version = 500 * time.Millisecond
	if r, err := runTest(context.Background(), o, b); r != nil || !errors.Is(err, ErrSilent) || errors.Is(err, ErrNoConverter) {
		t.Errorf("%v, %v", r, err)
	}
	if left := filesIn(t, o.Dir); len(left) != 0 {
		t.Errorf("there is a report: %q", left)
	}
	// The button works again at once, and by now the scanner knows it.
	b.limits.version = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	at(stageProcessorOrdinary, cancel)(&o, b)
	if r, err := runTest(ctx, o, b); err != nil || r.Converter.FFmpeg != "8.1.3-Pretended" {
		t.Errorf("%v, %v", r, err)
	}
}

// Whether there is room is asked before anything is touched.
func TestTooLittleRoom(t *testing.T) {
	log := filepath.Join(t.TempDir(), "commands")
	exe := standIn{How: "pretend", Log: log}.use(t)
	for name, full := range map[string]func(o Options) string{
		"for the films":   func(o Options) string { return o.WorkDir },
		"for the reports": func(o Options) string { return o.Dir },
	} {
		o, b := options(t, exe, exe), quickBench()
		b.freeRoom = func(dir string) (int64, error) {
			if dir == full(o) {
				return 1 << 20, nil
			}
			return 1 << 40, nil
		}
		if r, err := runTest(context.Background(), o, b); r != nil || !errors.Is(err, ErrNoRoom) {
			t.Errorf("no room %s: %v, %v", name, r, err)
		}
		if left := filesIn(t, o.Dir); len(left) != 0 {
			t.Errorf("no room %s, and there is a report: %q", name, left)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("something was started although there is no room")
	}
	// A system that does not say is no reason not to try.
	o, b := options(t, exe, exe), quickBench()
	b.freeRoom = func(string) (int64, error) { return 0, errors.ErrUnsupported }
	ctx, cancel := context.WithCancel(context.Background())
	at(stageProcessorOrdinary, cancel)(&o, b)
	if r, err := runTest(ctx, o, b); err != nil || len(r.Runs) == 0 {
		t.Errorf("where nobody knows how much room there is: %v, %v", r, err)
	}
	// And this system says it.
	if free, err := freeRoom(o.Dir); err != nil || free <= 0 {
		t.Errorf("%d bytes are free here, %v", free, err)
	}
}

// If the room runs out all the same, while a film is made, the test is over. It
// says nothing against anybody, and does not go on with half a film.
func TestNoRoomForAFilm(t *testing.T) {
	for film, stage := range map[string]string{"sdr.mkv": stageProcessorOrdinary, "hdr.mkv": stageProcessorHDR} {
		full := answer{Has: []string{" -y -f lavfi", film}, Exit: 228, Said: "[out#0/matroska @ 0x5581] [error] Error writing trailer: No space left on device"}
		r, commands := tested(t, context.Background(), standIn{Rules: []answer{full}}, nil)
		v := Judge(r)
		if r.State != stateUnwritten || !slices.Equal(v.Notes, []string{"could-not-write"}) || r.Films[len(r.Films)-1].Class != diskFull {
			t.Errorf("%s: %s, %q, %+v", stage, r.State, v.Notes, r.Films)
		}
		if v.Vendors[nvidia].Word != wordNotFinished || v.Vendors[intel].Word != wordNotFinished {
			t.Errorf("%s: %+v", stage, v.Vendors)
		}
		if last := commands[len(commands)-1]; !full.fits(last) {
			t.Errorf("%s: after that the test went on with %q", stage, last)
		}
	}
}

// Two pictures that are not the same are kept, small and side by side, where they
// are furthest apart: numbers alone do not say what is wrong.
func TestStillsAreKept(t *testing.T) {
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	worse := func(file string, like, low float64) answer {
		return answer{Has: []string{"psnr=stats_file=-", "-i " + file, "software-"}, Work: true, Like: like, Low: low}
	}
	r, commands := tested(t, stop, standIn{Rules: []answer{
		worse("nvidia-encode-sdr-whole.mp4", 30, 24),
		worse("nvidia-encode-sdr-jump.mp4", 29, 21),
		worse("nvidia-full-sdr-whole.mp4", 30, 22),
		worse("nvidia-full-sdr-jump.mp4", 29, 23),
	}}, at(stageProcessorHDR, func() { cancel(ErrStopped) }))
	if len(r.Stills) != 2 {
		t.Fatalf("%d pictures: %+v", len(r.Stills), r.Stills)
	}
	for i, want := range []Still{{Of: "nvidia-encode/sdr", Run: "nvidia-encode/sdr/jump", Like: 21}, {Of: "nvidia-full/sdr", Run: "nvidia-full/sdr/whole", Like: 22}} {
		s := r.Stills[i]
		if s.Of != want.Of || s.Run != want.Run || s.Like != want.Like || string(s.JPEG) != "\xff\xd8 a pretended picture" {
			t.Errorf("%+v, and it should be %+v", s, want)
		}
		// It is the frame in which they differ most, on the film's own clock.
		c := readingOf(r).like[s.Run+":picture"]
		if from := map[string]int64{"nvidia-encode/sdr/jump": usualFilms()["sdr"].cuts[usualFilms()["sdr"].jump]}[s.Run]; s.AtMs != from+filmMs(int64(c.LowestFrame)) {
			t.Errorf("%s was taken at %d ms, and the worst frame is number %d from %d ms on", s.Run, s.AtMs, c.LowestFrame, from)
		}
	}
	if !slices.ContainsFunc(commands, func(c string) bool {
		return (answer{Has: []string{"-i nvidia-full-sdr-whole.mp4", "-i software-sdr-whole.mp4", "hstack"}}).fits(c)
	}) {
		t.Error("the picture was not made of the two films that were compared")
	}

	// One that cannot be made is not kept, and that changes nothing else.
	stop, cancel2 := context.WithCancelCause(context.Background())
	defer cancel2(nil)
	r, _ = tested(t, stop, standIn{Rules: []answer{worse("nvidia-full-sdr-whole.mp4", 30, 22), {Has: []string{"hstack"}, Exit: 1, Out: "\xff\xd8 half a pic"}}},
		at(stageProcessorHDR, func() { cancel2(ErrStopped) }))
	if len(r.Stills) != 0 || r.State != stateCancelled || !slices.Contains(Judge(r).Vendors[nvidia].Against[nvidiaFull]["sdr"], notSure) {
		t.Errorf("%s, %+v", r.State, r.Stills)
	}
}

// The films that are converted are short. That a card adds a key frame of its own
// after a while is only seen where its speed is measured.
func TestKeyFramesOfALongRun(t *testing.T) {
	// The long run is the second of its kind here, after the short one.
	odd := answer{Has: []string{"scale_cuda", "-stream_loop -1 -i hdr.mkv"}, Only: 2, Work: true, Extra: true}
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{odd}}, leaveOut(stageNvidiaCloser, stageIntel, stageOthers))
	if e := find(t, r, "nvidia-full/hdr/long"); !slices.Equal(e.ExtraMs, []int64{filmMs(extraKey)}) || len(e.MissingMs) != 0 {
		t.Errorf("%+v", e)
	}
	if e := find(t, r, "nvidia-full/hdr/speed"); len(e.ExtraMs) != 0 || len(e.MissingMs) != 0 {
		t.Errorf("%+v", e)
	}
	v := Judge(r).Vendors[nvidia]
	if a := v.Against[nvidiaFull]; !slices.Equal(a["hdr"], []string{notKeys}) || len(a["sdr"]) != 0 || len(v.Against[nvidiaEncode]["hdr"]) != 0 {
		t.Errorf("%+v", v.Against)
	}
}

// Something else has the card to itself for a moment, just while its speed is
// measured. Then it is slow, and how slow has to be said: a run without a speed
// would leave the reader with "too slow" and no number.
func TestStandsStill(t *testing.T) {
	halts := answer{Has: []string{"-stream_loop", "h264_nvenc"}, Work: true, Stands: 300}
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{halts}}, decides)
	for _, path := range pathsOf(nvidia) {
		for _, film := range judged {
			if e := find(t, r, path+"/"+film+"/speed"); e.Ended != endedOK || e.Speed == nil || *e.Speed > fastEnough(film) {
				t.Errorf("%s %s: %s", e.ID, e.Ended, asJSON(t, e.Speed))
			}
		}
	}
	if v := Judge(r).Vendors[nvidia]; v.Speeds.Ordinary == nil || v.Speeds.HDR == nil {
		t.Errorf("%s", asJSON(t, v))
	}
}

// Windows may not know how to let a program run at full speed. Then nobody can
// say whether it was held back.
func TestHeldBack(t *testing.T) {
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	var asked []int
	r, _ := tested(t, stop, standIn{Rules: []answer{refusedCard, noIntel}}, func(_ *Options, b *bench) {
		b.fullSpeed = func(p *os.Process) error { asked = append(asked, p.Pid); return errors.ErrUnsupported }
	})
	if len(asked) != 1 || !slices.Contains(r.NotKnown, "software/sdr/full-speed") {
		t.Errorf("it was asked %d times, not known %q", len(asked), r.NotKnown)
	}
	if e := find(t, r, "software/sdr/full-speed"); e.Ended != endedOK || e.Speed == nil {
		t.Errorf("%+v", e)
	}
}
