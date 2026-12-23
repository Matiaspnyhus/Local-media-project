package hwprobe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The twin. It takes a card's command and has the real converter do the same
// work on the processor: the same film, cut at the same places, with the same
// words for everything that is not the card's own. What comes out are real films
// in real pieces, so every check of this package has something real to look at.
//
// And it can be told to make a mistake that a card could make. Then the check
// that is there for it has to notice.

// pathOf says which way of converting a command belongs to.
func pathOf(command string) string {
	for _, p := range [][2]string{{"scale_cuda", nvidiaFull}, {"h264_nvenc", nvidiaEncode}, {"vpp_qsv", intelFull}, {"h264_qsv", intelEncode}} {
		if strings.Contains(command, p[0]) {
			return p[1]
		}
	}
	return software
}

func (s standIn) twin(args []string) {
	command := strings.Join(args, " ")
	switch {
	case strings.Contains(command, "-encoders"):
		s.alsoHas(args, " V....D ", "h264_nvenc", "h264_qsv")
	case strings.Contains(command, "-filters"):
		s.alsoHas(args, " ... ", "scale_cuda V->V", "tonemap_cuda V->V", "hwmap V->V", "hwdownload V->V", "vpp_qsv V->V")
	}
	if path := pathOf(command); path != software {
		args = onProcessor(args)
		if mistake := mistakes[s.Faults[path]]; mistake != nil && slices.Contains(args, "-filter_complex") {
			args = mistake(args)
		}
	}
	become(s.Real, args)
}

// alsoHas prints one of the converter's lists, and what a card needs with it.
func (s standIn) alsoHas(args []string, letters string, names ...string) {
	out, err := exec.Command(s.Real, args...).Output()
	os.Stdout.Write(out)
	for _, n := range names {
		fmt.Println(letters + n)
	}
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

var (
	cardSize  = regexp.MustCompile(`scale_cuda=w=(\d+):h=(\d+):interp_algo=bicubic(:format=(\w+))?`)
	intelSize = regexp.MustCompile(`vpp_qsv=w=(\d+):h=(\d+)(:format=(\w+))?:passthrough=0`)
)

// onProcessor puts the processor's words in the place of a card's, step for
// step, by the table of the document (1.3) read backwards.
func onProcessor(args []string) (all []string) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case slices.Contains([]string{"-init_hw_device", "-filter_hw_device", "-hwaccel", "-hwaccel_device", "-hwaccel_output_format"}, a) && args[i+1] != "list":
			i++ // its value goes with it
		case a == "-c:v" && vendorOf(pathOf(args[i+1])) != "":
			end := i + slices.Index(args[i:], "-fps_mode")
			value := func(word string) string {
				if j := slices.Index(args[i:end], word); j >= 0 {
					return args[i+j+1]
				}
				return ""
			}
			most, _ := strconv.Atoi(strings.TrimSuffix(value("-maxrate"), "k"))
			all = append(all, strings.Fields(fmt.Sprintf("-c:v libx264 -preset veryfast -crf 22 -maxrate %dk -bufsize %dk -profile:v high -bf %s -sc_threshold 0 -g %s -forced-idr 1",
				most, 2*most, value("-bf"), value("-g")))...)
			i = end - 1
		default:
			for _, size := range []*regexp.Regexp{cardSize, intelSize} {
				a = size.ReplaceAllStringFunc(a, func(x string) string {
					m := size.FindStringSubmatch(x)
					if m[4] != "" {
						m[4] = ",format=" + m[4]
					}
					return "scale=" + m[1] + ":" + m[2] + ":flags=bicubic" + m[4]
				})
			}
			all = append(all, strings.NewReplacer("tonemap_cuda=", "tonemapx=", ":tonemap_mode=max:tradeoff=disabled", "", "hwmap=derive_device=qsv,", "", "hwdownload,", "").Replace(a))
		}
	}
	return all
}

// mistakes are what the twin can do wrong, each a change to the processor's
// words.
var mistakes = map[string]func([]string) []string{
	// The card puts key frames where it likes, or leaves some out.
	"no key frames asked for":        withoutKeys,
	"the card counts for itself":     func(a []string) []string { return setting("-g", "146")(withoutKeys(a)) },
	"a key frame at every new scene": setting("-sc_threshold", "40"),
	"frames stored out of order":     setting("-bf", "2"),
	// It has a clock of its own, half a frame off.
	"a clock of its own": inPicture(func(p string) string { return strings.Replace(p, "start_time=0.000", "start_time=0.021", 1) }),
	// It hands out the picture of the frame before. Every time and every key
	// frame is right then, and only looking at the pictures shows it. (The film
	// is ten seconds long; what would come after its end is cut off.)
	"the picture is one frame late": inPicture(func(p string) string { return "setpts=PTS+1001/24000/TB," + p + ",trim=end=10" }),
	"two colours changed over":      inPicture(func(p string) string { return p + ",shuffleplanes=0:2:1" }),
	"another size after a jump": func(a []string) []string {
		if !slices.Contains(a, "-ss") {
			return a
		}
		return inPicture(func(p string) string {
			return strings.Replace(p, "scale=160:90:flags=bicubic,", "scale=160:88:flags=bicubic,", 1)
		})(a)
	},
	// (So small a picture cannot be made that large, so it is padded.)
	"far too many bits": func(a []string) []string {
		i := slices.Index(a, "-crf")
		a = slices.Replace(slices.Clone(a), i, i+2, "-b:v", "20000k", "-minrate", "20000k", "-x264-params", "nal-hrd=cbr")
		return setting("-maxrate", "20000k", "-bufsize", "20000k")(a)
	},
	"far too slow": inPicture(func(p string) string { return p + ",realtime" }),
	// The wide colours of HDR are not brought in, or HDR is not made normal at all.
	"wide colours left as they are": inPicture(func(p string) string { return strings.Replace(p, ":m=bt709:p=bt709", ":m=bt709:p=bt2020", 1) }),
	"HDR not made normal": inPicture(func(p string) string {
		return regexp.MustCompile(`tonemapx=[^,]*:format=`).ReplaceAllString(p, "format=")
	}),
}

func withoutKeys(a []string) []string {
	if i := slices.Index(a, "-force_key_frames"); i >= 0 {
		return slices.Delete(slices.Clone(a), i, i+2)
	}
	return a
}

// setting gives words other values.
func setting(to ...string) func([]string) []string {
	return func(a []string) []string {
		a = slices.Clone(a)
		for i := 0; i < len(to); i += 2 {
			a[slices.Index(a, to[i])+1] = to[i+1]
		}
		return a
	}
}

// inPicture changes what is done to every frame.
func inPicture(change func(string) string) func([]string) []string {
	return func(a []string) []string {
		a = slices.Clone(a)
		i := slices.Index(a, "-filter_complex") + 1
		a[i] = "[0:v:0]" + change(strings.TrimSuffix(strings.TrimPrefix(a[i], "[0:v:0]"), "[v]")) + "[v]"
		return a
	}
}

// smallFilms are the four films with very few dots, so that converting them takes
// a moment and not half a minute. Nothing else about them is different: they are
// as long, have as many frames, and are cut at the same places.
func smallFilms() map[string]*film {
	all := usualFilms()
	for _, f := range all {
		f.width, f.height, f.w, f.h = 160, 90, 160, 90
	}
	all["hdr"].width, all["hdr"].height = 320, 180
	return all
}

// twinBench is the test on small films, with short looks at the speed.
func twinBench() *bench {
	b := quickBench()
	b.films = smallFilms
	b.settle, b.window, b.longWindow, b.ends = 100*time.Millisecond, 300*time.Millisecond, 600*time.Millisecond, 200*time.Millisecond
	b.smi = func() string { return "" }
	return b
}

// unmeasured leaves out what the speeds say: on a PC that does other things
// meanwhile, and with looks as short as here, they say nothing.
func unmeasured(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool { return w == notSpeed || w == notFaster })
}

// The whole test, on real films. Every path has to come through every check.
func TestTwin(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	exe := standIn{How: "twin", Real: ffmpeg}.use(t)
	o := options(t, exe, ffprobe)
	began := time.Now()
	r, err := runTest(context.Background(), o, twinBench())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d runs in %v", len(r.Runs), time.Since(began).Round(time.Second))
	g := readingOf(r)
	hdr := slices.Contains(r.Converter.Filters, "tonemapx")
	if !hdr {
		t.Logf("this converter (%s) cannot make HDR normal the way the program does", r.Converter.FFmpeg)
	}
	for _, f := range r.Films {
		if !f.AsExpected {
			t.Errorf("the film %s did not come out as it is described: %+v", f.ID, f)
		}
	}
	for _, e := range r.Runs {
		if e.Ended != endedOK || e.Class != "" || e.Unread != "" {
			t.Errorf("%s ended as %s, %s, %s: %q", e.ID, e.Ended, e.Class, e.Unread, e.Said)
		}
	}
	for _, path := range []string{software, nvidiaEncode, nvidiaFull, intelEncode, intelFull} {
		for _, film := range filmOrder {
			if g.runs[path+"/"+film+"/whole"] == nil {
				if film == "sdr" || hdr && film == "hdr" && !onlySpeed(path, film) && path != software {
					t.Errorf("%s was not tried with %s", path, film)
				}
				continue
			}
			if film == "hlg" { // it is too short for a jump
				if c := g.like[path+"/hlg/whole:picture"]; path != software && (c == nil || c.Average < sameAverage || c.Lowest < sameLowest) {
					t.Errorf("%s with hlg: %+v", path, c)
				}
				continue
			}
			g.checks(path, film, true, func(w string) { t.Errorf("against %s with %s stands: %s", path, film, w) })
		}
	}
	for _, c := range r.Comparisons {
		if c.Frames != c.Wanted || c.Average < 30 {
			t.Errorf("%+v", c)
		}
		t.Logf("%-32s %6.2f on average, %6.2f at worst", c.ID, c.Average, c.Lowest)
	}
	for _, vendor := range []string{nvidia, intel} {
		if len(r.Decoding[vendor]) < 8 {
			t.Errorf("the decoding table of %s has only %d lines", vendor, len(r.Decoding[vendor]))
		}
		for _, d := range r.Decoding[vendor] {
			if !d.OnCard {
				t.Errorf("%s, %+v", vendor, d)
			}
		}
	}
	// A key frame that nobody asked for shows where the count goes on: here the
	// processor does not start it again, and it comes in the third chunk.
	if e := find(t, r, "nvidia-encode/sdr/count"); !slices.Equal(e.ExtraMs, nil) {
		t.Logf("with a key frame after 146 frames at the latest there are extra ones at %v", e.ExtraMs)
	}
	v := Judge(r)
	for name, vendor := range v.Vendors {
		for path, films := range vendor.Against {
			for film, words := range films {
				if words = unmeasured(words); len(words) > 0 && (hdr || film != "hdr") {
					t.Errorf("%s, %s with %s: %q", name, path, film, words)
				}
			}
		}
		t.Logf("%s: %s, %s", name, vendor.Word, asJSON(t, vendor.Speeds))
	}
	if left := filesIn(t, o.WorkDir); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

// Now with a mistake in each path. The check that is there for it has to notice
// it, and those that are not may stay quiet.
func TestMistakesAreNoticed(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	type mistake struct {
		name string
		want []string // what has to stand against the path
	}
	for _, c := range []struct {
		film        string
		encode, all mistake // in nvidia-encode and in nvidia-full
		until       string  // the step before which it may end
	}{
		{"sdr", mistake{"no key frames asked for", []string{notKeys}}, mistake{"the card counts for itself", []string{notKeys}}, stageProcessorHDR},
		{"sdr", mistake{"a key frame at every new scene", []string{notKeys}}, mistake{"frames stored out of order", []string{notOrder, notTimes}}, stageProcessorHDR},
		{"sdr", mistake{"a clock of its own", []string{notTimes}}, mistake{"another size after a jump", []string{notHeader}}, stageProcessorHDR},
		{"sdr", mistake{"the picture is one frame late", []string{notPicture}}, mistake{"two colours changed over", []string{notPicture}}, stageProcessorHDR},
		{"sdr", mistake{"far too many bits", []string{notRate}}, mistake{"far too slow", []string{notSpeed}}, stageNvidiaCloser},
		{"hdr", mistake{}, mistake{"wide colours left as they are", []string{notSure}}, stageSpeeds},
		{"hdr", mistake{}, mistake{"HDR not made normal", []string{notPicture}}, stageSpeeds},
	} {
		s := standIn{How: "twin", Real: ffmpeg, Faults: map[string]string{nvidiaEncode: c.encode.name, nvidiaFull: c.all.name}}
		stop, cancel := context.WithCancelCause(context.Background())
		o := options(t, s.use(t), ffprobe)
		o.Progress = func(p Progress) {
			if p.Stage == c.until {
				cancel(ErrStopped)
			}
		}
		r, err := runTest(stop, o, twinBench())
		if err != nil {
			t.Fatal(err)
		}
		cancel(nil)
		if c.film == "hdr" && !slices.Contains(r.Converter.Filters, "tonemapx") {
			t.Logf("%s: not with this converter", c.all.name)
			continue
		}
		g := readingOf(r)
		if words := g.broken(c.film); len(words) > 0 {
			t.Errorf("%s: the processor's own film has something against it: %q", c.all.name, words)
		}
		for path, m := range map[string]mistake{nvidiaEncode: c.encode, nvidiaFull: c.all} {
			if m.name == "" {
				continue
			}
			words := g.against(path, c.film)
			for _, w := range m.want {
				if !slices.Contains(words, w) {
					t.Errorf("%s: nothing noticed it. Against it stand %q", m.name, words)
				}
			}
			var seen []string
			for _, e := range r.Runs {
				if strings.HasPrefix(e.ID, path+"/"+c.film) {
					seen = append(seen, fmt.Sprintf("%s: key frames %v, missing %v, extra %v, %d kbit", e.ID, e.KeysMs, e.MissingMs, e.ExtraMs, e.AverageKbit))
				}
			}
			for _, x := range r.Comparisons {
				if strings.HasPrefix(x.ID, path+"/"+c.film) {
					seen = append(seen, fmt.Sprintf("%s: %.1f, at worst %.1f", x.ID, x.Average, x.Lowest))
				}
			}
			t.Logf("%s: %q\n    %s", m.name, words, strings.Join(seen, "\n    "))
		}
	}
}

// The converter as it is, on this PC. On the machines this is usually run on
// there is no card, and then what is said about that is worth seeing: at GitHub
// this is the first time anything reads the words that only Windows knows.
func TestTheRealConverter(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	b := twinBench()
	real := usual()
	b.system, b.look, b.names, b.power, b.smi = real.system, real.look, real.names, real.power, real.smi
	o := options(t, ffmpeg, ffprobe)
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s, %d runs, %d ms", r.Converter.FFmpeg, len(r.Runs), r.TookMs)
	if r.State != stateFinished {
		t.Errorf("it ended as %s", r.State)
	}
	g := readingOf(r)
	for _, film := range judged {
		if film == "hdr" && !slices.Contains(r.Converter.Filters, "tonemapx") {
			t.Log("HDR is not tried: this converter cannot make it normal the way the program does")
			continue
		}
		g.checks(software, film, true, func(w string) { t.Errorf("against the processor with %s stands: %s", film, w) })
		if v := g.slowest(software, film); v == nil {
			t.Errorf("the processor's speed with %s was not measured", film)
		} else {
			t.Logf("the processor converts the small film %s at %.1f times playing speed", film, *v)
		}
	}
	for _, e := range r.Runs {
		vendor := vendorOfRun(e.ID)
		if vendor == "" || !strings.Contains(e.ID, "/open") {
			continue
		}
		exit := "none"
		if e.Exit != nil {
			exit = strconv.Itoa(*e.Exit)
		}
		t.Logf("%s ended as %q, exit code %s, class %q:\n    %s", e.ID, e.Ended, exit, e.Class, strings.Join(e.Said, "\n    "))
		if e.Ended == endedFailed && !strings.HasSuffix(e.ID, "/open-plain") {
			// It could not be opened, so there is none, and that has to be
			// recognised. (With one, the test has just tried it, which is fine.)
			if want := []string{noDriver, noDevice, didNotOpen}; !slices.Contains(want, e.Class) {
				t.Errorf("%s: a PC without such a card is taken for %q", e.ID, e.Class)
			}
		}
	}
	v := Judge(r)
	t.Logf("the judgement: NVIDIA %s, Intel %s, not tried %v", v.Vendors[nvidia].Word, v.Vendors[intel].Word, whyNot(r))
	if len(v.Notes) > 0 {
		t.Logf("notes: %q", v.Notes)
	}
}
