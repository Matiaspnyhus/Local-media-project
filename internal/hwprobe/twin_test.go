package hwprobe

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"math"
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
			ceiling := ""
			if most, _ := strconv.Atoi(strings.TrimSuffix(value("-maxrate"), "k")); most > 0 {
				ceiling = fmt.Sprintf("-maxrate %dk -bufsize %dk ", most, 2*most)
			}
			all = append(all, strings.Fields(fmt.Sprintf("-c:v libx264 -preset veryfast -crf 22 %s-profile:v high -bf %s -sc_threshold 0 -g %s -forced-idr 1",
				ceiling, value("-bf"), value("-g")))...)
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
	// Its brightness is right, and its colours are a tenth too weak. The mix of the
	// two does not see that; only each half of the colour by itself does.
	"pale colours": inPicture(func(p string) string { return p + ",lutyuv=u=128+(val-128)*0.9:v=128+(val-128)*0.9" }),
	// The picture is right, and what the film says of it is not. A device goes by
	// that: it may show the picture in the wrong colours or the wrong shape, or
	// refuse it.
	"says that it is HDR": inPicture(func(p string) string {
		i := strings.LastIndex(p, "setparams=")
		return p[:i] + "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt709:range=tv"
	}),
	// (The file says it, and the picture data does not.)
	"says nothing of its colours": before("-fps_mode", "-bsf:v", "h264_metadata=colour_primaries=2:transfer_characteristics=2:matrix_coefficients=2"),
	"dots that are not square":    inPicture(func(p string) string { return p + ",setsar=4/3" }),
	"a level that phones refuse":  before("-fps_mode", "-level", "6.2"),
	"ten bits where eight will do": func(a []string) []string {
		return setting("-profile:v", "high10")(inPicture(func(p string) string { return p + ",format=yuv420p10le" })(a))
	},
}

// before puts more words in front of one.
func before(word string, more ...string) func([]string) []string {
	return func(a []string) []string { return slices.Insert(slices.Clone(a), slices.Index(a, word), more...) }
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

// smallFilms are the five films with very few dots, so that converting them takes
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

// unmeasured leaves out what the speeds and the waiting say: on a PC that does
// other things meanwhile, and with looks as short as here, they say nothing.
func unmeasured(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool { return w == notSpeed || w == notFaster || w == notPrompt })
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
				if c := g.like[path+"/hlg/whole:picture"]; path != software && (c == nil || !c.close()) {
					t.Errorf("%s with hlg: %+v", path, c)
				}
				continue
			}
			g.checks(path, film, func(w string) {
				if w != notPrompt {
					t.Errorf("against %s with %s stands: %s", path, film, w)
				}
			})
		}
	}
	if len(r.Stills) > 0 {
		t.Errorf("there are %d pictures of films that are the same", len(r.Stills))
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

// Now with mistakes, one after the other. The check that is there for a mistake
// has to notice it, and those that are there for something else have to stay
// quiet.
//
// All of them are made in one test, in an order of its own, so that the
// processor's films are made only once: it is the most work any test here does.
func TestMistakesAreNoticed(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	type mistake struct {
		name, path, film string
		want             []string // what has to stand against the path
		may              []string // and what may
		short            bool     // the whole film is enough to see it, and no jump is made
	}
	list := []mistake{
		{"no key frames asked for", nvidiaEncode, "sdr", []string{notKeys}, nil, false},
		{"the card counts for itself", nvidiaFull, "sdr", []string{notKeys}, nil, false},
		{"a key frame at every new scene", nvidiaEncode, "sdr", []string{notKeys}, nil, false},
		// (On so few dots another way of storing the same picture is already seen.)
		{"frames stored out of order", nvidiaFull, "sdr", []string{notOrder, notTimes}, []string{notSure}, false},
		{"a clock of its own", nvidiaEncode, "sdr", []string{notKeys, notTimes, notPicture}, nil, false},
		{"another size after a jump", nvidiaFull, "sdr", []string{notHeader, notMarks, notPicture, notJoin}, nil, false},
		{"the picture is one frame late", nvidiaEncode, "sdr", []string{notPicture, notJoin}, nil, false},
		{"two colours changed over", nvidiaFull, "sdr", []string{notPicture, notJoin}, nil, false},
		{"far too many bits", nvidiaEncode, "sdr", []string{notRate}, []string{notSure}, false},
		// The speed is measured for this one alone.
		{"far too slow", nvidiaFull, "sdr", []string{notSpeed}, []string{notFaster}, false},
		// (Its join is only just good enough.)
		{"wide colours left as they are", nvidiaFull, "hdr", []string{notSure}, []string{notJoin}, false},
		{"HDR not made normal", nvidiaFull, "hdr", []string{notPicture, notJoin}, nil, false},
		{"pale colours", nvidiaFull, "hdr", []string{notSure}, nil, true},
		// The pictures of these are as they should be.
		{"says that it is HDR", nvidiaFull, "hdr", []string{notMarks}, nil, true},
		{"says nothing of its colours", nvidiaFull, "sdr", []string{notSure}, nil, true},
		{"dots that are not square", nvidiaEncode, "sdr", []string{notMarks}, nil, true},
		{"a level that phones refuse", nvidiaEncode, "sdr", []string{notLevel}, nil, true},
		{"ten bits where eight will do", nvidiaFull, "sdr", []string{notMarks}, []string{notSure}, true},
	}
	twin := func(faults map[string]string) string {
		return standIn{How: "twin", Real: ffmpeg, Faults: faults}.use(t)
	}

	seen := 0
	look := func(r *Report, m mistake) {
		g := readingOf(r)
		if words := g.broken(m.film); len(words) > 0 {
			t.Errorf("%s: the processor's own film has something against it: %q", m.name, words)
		}
		words := g.against(m.path, m.film)
		if !slices.Contains(m.want, notSpeed) {
			// Without a look at its speed a path counts as not tried to the end.
			// Whether the rest was made is asked below.
			words = slices.DeleteFunc(unmeasured(words), func(w string) bool { return w == notMade })
		}
		for _, w := range m.want {
			if !slices.Contains(words, w) {
				t.Errorf("%s: %q does not stand against it, only %q", m.name, w, words)
			}
		}
		for _, w := range words {
			if !slices.Contains(m.want, w) && !slices.Contains(m.may, w) {
				t.Errorf("%s: %q stands against it, and that is not what is wrong", m.name, w)
			}
		}
		var figures []string
		base := m.path + "/" + m.film + "/"
		whole, jump := g.runs[base+"whole"], g.runs[base+"jump"]
		kinds := []string{"whole", "jump"}
		if m.short {
			kinds = kinds[:1]
		}
		if !well(whole) || !m.short && !well(jump) {
			t.Errorf("%s: its runs were not made, or not well", m.name)
			return
		}
		if !m.short && keysRight(whole) && keysRight(jump) && g.like[base+"jump:join"] == nil {
			t.Errorf("%s: its two runs were not put together", m.name)
		}
		for _, kind := range kinds {
			id := base + kind
			e := g.runs[id]
			if g.like[id+":picture"] == nil {
				t.Errorf("%s: the pictures of %s were not compared", m.name, kind)
			}
			figures = append(figures, fmt.Sprintf("%s: key frames %v, missing %v, extra %v, %d kbit", kind, e.KeysMs, e.MissingMs, e.ExtraMs, e.AverageKbit))
			for _, with := range []string{"picture", "join"} {
				if x := g.like[id+":"+with]; x != nil {
					figures = append(figures, fmt.Sprintf("%s:%s: %.1f, at worst %.1f (%.1f, %.1f and %.1f)", kind, with, x.Average, x.Lowest, x.Y, x.U, x.V))
				}
			}
		}
		// (Whatever is said of a picture, it is compared as it was stored.)
		if said := []string{"says that it is HDR", "says nothing of its colours", "dots that are not square", "a level that phones refuse"}; slices.Contains(said, m.name) {
			if x := g.like[base+"whole:picture"]; x == nil || x.worstPlane() < 60 {
				t.Errorf("%s: its picture is right, and was taken for another one", m.name)
			}
		}
		// Where the pictures differ there is one for a person to look at.
		differ := func(x *Comparison) bool { return x != nil && x.Frames > 0 && !x.close() }
		if differ(g.like[base+"whole:picture"]) || differ(g.like[base+"jump:picture"]) {
			card, processor := colours(t, r, m.path+"/"+m.film)
			figures = append(figures, fmt.Sprintf("the still: colours of %.1f beside %.1f", card, processor))
			if m.name == "pale colours" && card > 0.95*processor {
				t.Errorf("%s: the small picture does not show it", m.name)
			}
		} else if len(r.Stills) > 0 {
			t.Errorf("%s: there is a picture of what is the same", m.name)
		}
		t.Logf("%s: %q\n    %s", m.name, words, strings.Join(figures, "\n    "))
		seen++
	}

	b := twinBench()
	b.order = func(films map[string]*film) []step {
		sdr, hdr := films["sdr"], films["hdr"]
		tasks := slices.Concat(filmTask(sdr), group(software, sdr), []task{speedTask(software, sdr, "speed", way{})}, filmTask(hdr), group(software, hdr))
		for _, m := range list {
			f := films[m.film]
			tasks = append(tasks, task{do: func(x *test) {
				// What was made for the mistake before this one is not this one's.
				x.r.Runs = slices.DeleteFunc(x.r.Runs, func(e *Entry) bool { return strings.HasPrefix(e.ID, m.path+"/") })
				x.r.Comparisons = slices.DeleteFunc(x.r.Comparisons, func(c *Comparison) bool { return strings.HasPrefix(c.ID, m.path+"/") })
				x.r.Stills = nil
				twin(map[string]string{m.path: m.name})
			}})
			runs := group(m.path, f)
			if m.short {
				runs = runs[:1]
			}
			tasks = append(tasks, runs...)
			if slices.Contains(m.want, notSpeed) {
				tasks = append(tasks, speedTask(m.path, f, "speed", way{}))
			}
			tasks = append(tasks, task{do: func(x *test) {
				if f.light != ordinary && x.lacks("tonemapx") {
					t.Logf("%s: not with this converter", m.name)
					return
				}
				look(x.r, m)
			}})
		}
		return []step{{stageNvidiaCloser, tasks}}
	}
	o := options(t, twin(nil), ffprobe)
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	if r.State != stateFinished || seen < 13 {
		t.Errorf("it ended as %s, and %d mistakes were looked at", r.State, seen)
	}
	if left := filesIn(t, o.WorkDir); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

// colours looks at the small picture the report has of a path with a film, and
// says how strong the colours are in its two halves: the card's, and the
// processor's.
func colours(t *testing.T, r *Report, of string) (card, processor float64) {
	t.Helper()
	i := slices.IndexFunc(r.Stills, func(s Still) bool { return s.Of == of })
	if i < 0 {
		t.Errorf("there is no picture of %s", of)
		return 0, 0
	}
	picture, err := jpeg.Decode(bytes.NewReader(r.Stills[i].JPEG))
	if err != nil {
		t.Errorf("the picture of %s cannot be read: %v", of, err)
		return 0, 0
	}
	all := picture.Bounds()
	if all.Dx() != 960 || all.Dy() != 270 {
		t.Errorf("the picture of %s is %v", of, all)
	}
	for y := range all.Dy() {
		for x := range all.Dx() {
			r, g, b, _ := picture.At(x, y).RGBA()
			strong := math.Hypot(float64(r)-float64(g), float64(b)-float64(g)) / 257
			if x < all.Dx()/2 {
				card += strong
			} else {
				processor += strong
			}
		}
	}
	half := float64(all.Dx() / 2 * all.Dy())
	return card / half, processor / half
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
		g.checks(software, film, func(w string) { t.Errorf("against the processor with %s stands: %s", film, w) })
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
