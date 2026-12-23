package hwprobe

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// leaveOut makes a shorter test of it. One that is whole starts more than two
// hundred programs, and there are many tests here.
func leaveOut(stages ...string) func(*Options, *bench) {
	return func(_ *Options, b *bench) {
		whole := b.order
		b.order = func(films map[string]*film) []step {
			return slices.DeleteFunc(whole(films), func(s step) bool { return slices.Contains(stages, s.stage) })
		}
	}
}

// decides leaves out everything that comes after the runs that decide about
// NVIDIA's card.
var decides = leaveOut(stageNvidiaCloser, stageIntel, stageOthers, stageWarm)

// tested makes a test on a PC with the pretended converter, which behaves as s
// says. change may alter anything about it. It returns the report and every
// command that was given, in order, each with the run that the report on the
// disk named at that moment.
func tested(t *testing.T, ctx context.Context, s standIn, change func(*Options, *bench)) (*Report, []string) {
	t.Helper()
	exe, _ := os.Executable()
	o, b := options(t, exe, exe), quickBench()
	s.How, s.Log, s.Reports = "pretend", filepath.Join(t.TempDir(), "commands"), o.Dir
	s.use(t)
	if change != nil {
		change(&o, b)
	}
	r, err := runTest(ctx, o, b)
	if err != nil {
		t.Fatal(err)
	}

	// Whatever happened, three things are so afterwards: the report on the disk
	// is this one, every run is in it or it says why not, and no film is left.
	onDisk, err := Latest(o.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := asJSON(t, r), asJSON(t, onDisk); a != b {
		t.Errorf("the report on the disk is another one:\n%s\n%s", a, b)
	}
	have, before := map[string]int{}, map[string]*Entry{}
	for _, e := range r.Runs {
		if b := before[e.ID]; b == nil || !b.Slept && b.Ended != notStarted {
			have[e.ID]++ // otherwise it was made again, and rightly so
		}
		before[e.ID] = e
	}
	for _, n := range r.NotTried {
		have[n.ID]++
	}
	planned := slices.Concat(openings()[:1], openings()[5:6])
	for _, s := range b.order(b.films()) {
		for _, k := range s.tasks {
			planned = append(planned, k.runs...)
		}
	}
	for _, k := range planned {
		if have[k.id] != 1 {
			t.Errorf("%s is %d times in the report", k.id, have[k.id])
		}
	}
	if left := filesIn(t, o.WorkDir); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
	log, _ := os.ReadFile(s.Log)
	return r, strings.Split(strings.TrimSpace(string(log)), "\n")
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func idsOf(r *Report) (ids []string) {
	for _, e := range r.Runs {
		ids = append(ids, e.ID)
	}
	return ids
}

// whyNot collects why runs were not made: for each reason, how often.
func whyNot(r *Report) map[string]int {
	all := map[string]int{}
	for _, n := range r.NotTried {
		all[n.Why]++
	}
	return all
}

// table is the order of the document (3.5), step by step.
var table = [][]string{
	{"nvidia-encode/open", "nvidia-encode/open-again", "intel-encode/open"},
	{"software/sdr/whole", "software/sdr/jump"},
	{"nvidia-encode/sdr/whole", "nvidia-encode/sdr/jump", "nvidia-full/sdr/whole", "nvidia-full/sdr/jump"},
	{"software/hdr/whole", "software/hdr/jump"},
	{"nvidia-full/hdr/whole", "nvidia-full/hdr/jump"},
	{"nvidia-full/sdr/speed", "nvidia-full/hdr/speed", "software/sdr/speed", "software/sdr/full-speed", "software/hdr/speed", "nvidia-encode/sdr/speed", "nvidia-encode/hdr/speed"},
	{"nvidia-encode/sdr/again", "nvidia-encode/sdr/count", "nvidia-full/hdr/pair-1", "nvidia-full/hdr/pair-2",
		"software/far/whole", "software/far/jump", "nvidia-full/far/whole", "nvidia-full/far/jump",
		"software/gaps/whole", "software/gaps/jump", "nvidia-encode/gaps/whole", "nvidia-encode/gaps/jump"},
	{"intel-encode/sdr/whole", "intel-encode/sdr/jump", "intel-full/sdr/whole", "intel-full/sdr/jump", "intel-full/hdr/whole", "intel-full/hdr/jump",
		"intel-full/sdr/speed", "intel-full/hdr/speed", "intel-encode/sdr/speed", "intel-encode/hdr/speed"},
	{"nvidia-full/hdr/download", "nvidia-full/hdr/download-speed", "nvidia-encode/sdr/fast", "nvidia-encode/sdr/fast-speed",
		"decode/nvidia/h264-8", "decode/nvidia/h264-10", "decode/nvidia/h264-i", "decode/nvidia/hevc-8", "decode/nvidia/hevc-10", "decode/nvidia/hevc-12",
		"decode/nvidia/vp9-8", "decode/nvidia/vp9-10", "decode/nvidia/av1-8", "decode/nvidia/av1-10", "decode/nvidia/mpeg2", "decode/nvidia/mpeg4",
		"decode/intel/h264-8", "decode/intel/h264-10", "decode/intel/h264-i", "decode/intel/hevc-8", "decode/intel/hevc-10", "decode/intel/hevc-12",
		"decode/intel/vp9-8", "decode/intel/vp9-10", "decode/intel/av1-8", "decode/intel/av1-10", "decode/intel/mpeg2", "decode/intel/mpeg4",
		"software/sdr/crf22", "nvidia-encode/sdr/cq20", "nvidia-encode/sdr/cq23", "nvidia-encode/sdr/cq26", "intel-encode/sdr/quality",
		"nvidia-encode/sdr/target", "intel-encode/sdr/quality-ceiling",
		"software/hlg/whole", "nvidia-full/hlg/whole"},
	{"nvidia-full/hdr/long", "software/hdr/long", "nvidia-encode/hdr/long", "intel-full/hdr/long", "intel-encode/hdr/long"},
}

// touches says whether a command opens a card.
var touches = regexp.MustCompile(`cuda|cuvid|nvenc|qsv|d3d11|--query-gpu`)

func TestWholeOrder(t *testing.T) {
	var steps []Progress
	r, commands := tested(t, context.Background(), standIn{}, func(o *Options, _ *bench) {
		o.Progress = func(p Progress) { steps = append(steps, p) }
	})
	if got, want := idsOf(r), slices.Concat(table...); !slices.Equal(got, want) {
		t.Errorf("the runs are\n%q\nand should be\n%q", got, want)
	}
	stages := []string{"looking", "processor-ordinary", "nvidia-ordinary", "processor-hdr", "nvidia-hdr", "speeds", "nvidia-closer", "intel", "others", "warm"}
	for i, stage := range stages {
		want := Progress{stage, i + 1, 10}
		if i == 0 {
			want.Steps = 0
		}
		if i >= len(steps) || steps[i] != want {
			t.Errorf("step %d of %v should be %v", i+1, steps, want)
			break
		}
	}
	if r.State != stateFinished || r.InFlight != nil || len(r.NotTried) != 0 {
		t.Errorf("it ended as %s, in flight %v, not tried %v", r.State, r.InFlight, r.NotTried)
	}
	if !slices.Equal(r.NotKnown, []string{"card-asleep-before-first-start", "vc1"}) {
		t.Errorf("not known: %q", r.NotKnown)
	}
	for _, e := range r.Runs {
		if e.Ended != endedOK || e.Class != "" || e.FirstOutputMs == nil {
			t.Errorf("%s ended as %s, %s", e.ID, e.Ended, e.Class)
		}
	}

	// Each converted film is held against what it has to be held against.
	var compared []string
	for _, c := range r.Comparisons {
		compared = append(compared, c.ID)
		if c.Frames != c.Wanted || c.Frames == 0 || c.Ended != endedOK {
			t.Errorf("%+v", c)
		}
	}
	slices.Sort(compared)
	var want []string
	for _, run := range slices.Concat(table...) {
		p := strings.Split(run, "/")
		switch kind := p[len(p)-1]; {
		case p[0] == software && kind == "jump":
			want = append(want, run+":join")
		case p[0] != software && kind == "jump":
			want = append(want, run+":join", run+":picture")
		case p[0] != software && slices.Contains([]string{"whole", "download", "fast"}, kind):
			want = append(want, run+":picture")
		case slices.Contains([]string{"crf22", "cq20", "cq23", "cq26", "quality", "target", "quality-ceiling"}, kind):
			want = append(want, run+":source")
		}
	}
	for _, run := range []string{"software/sdr", "nvidia-encode/sdr", "intel-encode/sdr", "software/hdr", "nvidia-full/hdr"} {
		want = append(want, run+"/whole:source")
	}
	if slices.Sort(want); !slices.Equal(compared, want) {
		t.Errorf("compared are\n%q\nand should be\n%q", compared, want)
	}
	if len(r.Decoding[nvidia]) != len(samples) || len(r.Decoding[intel]) != len(samples) {
		t.Errorf("the decoding tables have %d and %d lines", len(r.Decoding[nvidia]), len(r.Decoding[intel]))
	}
	var looks []string
	for _, n := range r.NvidiaSmi {
		looks = append(looks, n.When)
	}
	if !slices.Equal(looks, []string{"after opening", "during the long run", "at the end"}) || r.NvidiaSmi[0].Celsius != 41 || *r.NvidiaSmi[0].BusyPercent != 3 {
		t.Errorf("nvidia-smi: %+v", r.NvidiaSmi)
	}

	// Whatever opens a card was in the report on the disk before it began. And
	// NVIDIA's card is opened first, before anything could have woken it.
	first := ""
	for _, c := range commands {
		command, run, marked := strings.Cut(c, inFlight)
		if touches.MatchString(command) != marked {
			t.Errorf("a card is opened: %v. The report names a run: %v. The command: %s", !marked, marked, command)
		}
		if marked && first == "" {
			first = run
		}
	}
	if first != "nvidia-encode/open" {
		t.Errorf("the first to touch a card is %q", first)
	}

	// Nothing was asked of the converter that is not in the list of commands,
	// but for the name of a converted film, and that is a fixed one.
	name := regexp.MustCompile(`\b[a-z0-9-]+\.mp4\b`)
	known := map[string]bool{}
	for _, c := range written() {
		known[name.ReplaceAllString(c[1], "X")] = true
	}
	for id := range usualFilms() {
		known[strings.Replace(strings.Join(timesWords("sdr.mkv"), " "), "sdr.mkv", usualFilms()[id].file, 1)] = true
	}
	for _, c := range commands {
		command, _, _ := strings.Cut(c, inFlight)
		if !known[name.ReplaceAllString(command, "X")] {
			t.Errorf("a command that is not in the list: %s", command)
		}
	}

	v := Judge(r)
	n, i := v.Vendors[nvidia], v.Vendors[intel]
	if n.Word != wordPassed || i.Word != wordPassed || !n.Listed || !i.Listed || len(v.Notes) != 0 || v.State != stateFinished || v.DownWith != "" || v.AMD {
		t.Errorf("the judgement: %+v", v)
	}
	if n.Speeds.Ordinary == nil || n.Speeds.HDR == nil || v.Processor.Ordinary == nil || v.Processor.HDR == nil || *n.Speeds.HDR <= *v.Processor.HDR {
		t.Errorf("the speeds: %s", asJSON(t, v))
	}
}

// refusedCard is what a PC without a working NVIDIA driver says, and noIntel one
// without Intel graphics: the first was seen here, the second is from the
// source.
var (
	refusedCard = answer{Has: []string{"h264_nvenc"}, Exit: 255, Said: "[h264_nvenc @ 0x55d0c1a2b3c4] [error] Cannot load nvcuda.dll\n[vost#0:0/h264_nvenc @ 0x55d0c1a2b3c4] [error] Error while opening encoder"}
	noIntel     = answer{Has: []string{"vendor_id=0x8086"}, Exit: 1, Said: "[AVHWDeviceContext @ 0x55d0c1a2b3c4] [error] Failed to find d3d11va adapter by vendor id 0x8086\n[error] Device creation failed: -1313558101."}
	plainIntel  = answer{Has: []string{"testsrc2", "h264_qsv"}, Exit: 1, Said: "[h264_qsv @ 0x55d0c1a2b3c4] [error] Error creating a MFX session: -9."}
)

// On most PCs there is no such card. Then only what concerns the processor is
// left, and the owner sees four steps instead of ten.
func TestNoCard(t *testing.T) {
	var steps []Progress
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{refusedCard, noIntel}}, func(o *Options, b *bench) {
		o.Progress = func(p Progress) { steps = append(steps, p) }
		b.look = func() (PC, []string) {
			return PC{Adapters: []Adapter{{Vendor: "amd", Name: "AMD Radeon(TM) Graphics", Works: true}}}, nil
		}
		b.smi = func() string { return "" }
		// On a machine that is busy a shorter time can pass without a frame.
		b.window = 400 * time.Millisecond
	})
	want := []string{"nvidia-encode/open", "intel-encode/open", "software/sdr/whole", "software/sdr/jump", "software/hdr/whole", "software/hdr/jump",
		"software/sdr/speed", "software/sdr/full-speed", "software/hdr/speed"}
	if got := idsOf(r); !slices.Equal(got, want) {
		t.Errorf("the runs are %q", got)
	}
	if len(steps) != 4 || steps[3] != (Progress{"speeds", 4, 4}) {
		t.Errorf("the steps are %v", steps)
	}
	if why := whyNot(r); len(why) != 1 || why[noCard] == 0 {
		t.Errorf("not tried: %v", why)
	}
	v := Judge(r)
	if v.Vendors[nvidia].Word != wordNoCard || v.Vendors[intel].Word != wordNoCard || !v.AMD || v.Processor.HDR == nil || r.State != stateFinished {
		t.Errorf("the judgement: %+v", v)
	}
	// The same with a card in Windows' list, which then has no driver.
	r.PC.Adapters = []Adapter{{Vendor: nvidia}, {Vendor: intel, Works: true}}
	v = Judge(r)
	if v.Vendors[nvidia].Word != wordNoDriver || v.Vendors[intel].Word != wordNoCard {
		t.Errorf("with a card that has no driver: %+v", v)
	}
}

// The large distance between key frames may be too large for the driver. Then a
// smaller one is tried, and if that works it is used everywhere.
func TestSecondChance(t *testing.T) {
	tooLarge := answer{Has: []string{"h264_nvenc", "-g 10000000"}, Exit: 1, Said: "[h264_nvenc @ 0x1] [error] InitializeEncoder failed: invalid param (8): Invalid GOP Length."}
	r, commands := tested(t, context.Background(), standIn{Rules: []answer{tooLarge}}, nil)
	if ids := idsOf(r); !slices.Equal(ids[:4], []string{"nvidia-encode/open", "nvidia-encode/open-500", "nvidia-encode/open-again", "intel-encode/open"}) || !slices.Equal(ids[4:], slices.Concat(table[1:]...)) {
		t.Errorf("the runs are %q", ids)
	}
	seen := 0
	for _, c := range commands[1:] {
		_, run, _ := strings.Cut(c, inFlight)
		if !strings.Contains(c, "h264_nvenc") || run == "nvidia-encode/open" {
			continue
		}
		seen++
		want := " -g 500 "
		if run == "nvidia-encode/sdr/count" {
			want = " -g 146 "
		}
		if !strings.Contains(c, want) {
			t.Errorf("%s has not%s", run, want)
		}
	}
	if seen < 20 {
		t.Errorf("only %d runs had NVIDIA's encoder", seen)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordPassed {
		t.Errorf("the judgement: %+v", v.Vendors[nvidia])
	}

	// When that does not help either, the card is opened without a word that
	// could be at fault. This is only for the report: it goes no further.
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	until := func(stage string) func(*Options, *bench) {
		return func(o *Options, _ *bench) {
			o.Progress = func(p Progress) {
				if p.Stage == stage {
					cancel(ErrStopped)
				}
			}
		}
	}
	never := answer{Has: []string{"h264_nvenc", "-preset"}, Exit: 1, Said: "[h264_nvenc @ 0x1] [error] InitializeEncoder failed: invalid param (8): Invalid Level."}
	never2 := answer{Has: []string{"h264_qsv", "-preset"}, Exit: 1, Said: "[h264_qsv @ 0x1] [error] Error initializing the encoder: invalid video parameters (-15)"}
	r, _ = tested(t, stop, standIn{Rules: []answer{never, never2}}, until(stageProcessorHDR))
	if ids := idsOf(r); !slices.Equal(ids, []string{"nvidia-encode/open", "nvidia-encode/open-500", "nvidia-encode/open-plain", "intel-encode/open", "intel-encode/open-plain", "software/sdr/whole", "software/sdr/jump"}) {
		t.Errorf("the runs are %q", ids)
	}
	if e := find(t, r, "nvidia-encode/open-plain"); e.Ended != endedOK || e.Frames != 48 {
		t.Errorf("the plain opening: %+v", e)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordFailed || v.Vendors[intel].Word != wordFailed {
		t.Errorf("the judgement: %+v", v.Vendors)
	}
}

// Intel's words are Windows' own, and a converter does not have everything.
func TestWhatIsMissing(t *testing.T) {
	r, _ := tested(t, context.Background(), standIn{Missing: []string{"tonemapx", "h264_nvenc"}}, func(_ *Options, b *bench) { b.system = "linux" })
	if ids := idsOf(r); !slices.Equal(ids, []string{"software/sdr/whole", "software/sdr/jump", "software/sdr/speed"}) {
		t.Errorf("the runs are %q", ids)
	}
	if len(r.Films) != 1 || r.Films[0].ID != "sdr" {
		t.Errorf("films nobody needs were made: %+v", r.Films)
	}
	if why := whyNot(r); len(why) != 2 || why[notHere] == 0 || why[onlyWindows] == 0 {
		t.Errorf("not tried: %v", why)
	}
	v := Judge(r)
	if v.Vendors[nvidia].Word != wordNotTried || v.Vendors[intel].Word != wordNotTried || v.Processor.Ordinary == nil || v.Processor.HDR != nil {
		t.Errorf("the judgement: %+v", v)
	}

	// When it does not say what it has, that is no reason to believe it has
	// nothing.
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	r, _ = tested(t, stop, standIn{Rules: []answer{{Has: []string{"-encoders"}, Exit: 1}, {Has: []string{"-filters"}, Exit: 1}}}, func(o *Options, _ *bench) {
		o.Progress = func(p Progress) {
			if p.Stage == stageProcessorHDR {
				cancel(ErrStopped)
			}
		}
	})
	if ids := idsOf(r); !slices.Contains(ids, "nvidia-full/sdr/jump") || !slices.Contains(r.NotKnown, "encoders") || !slices.Contains(r.NotKnown, "filters") {
		t.Errorf("the runs are %q, not known %q", ids, r.NotKnown)
	}

	// Without the card's own filters it can still encode.
	r, _ = tested(t, context.Background(), standIn{Missing: []string{"scale_cuda", "vpp_qsv", "libsvtav1"}}, nil)
	v = Judge(r)
	if n := v.Vendors[nvidia]; n.Word != wordPassed || !slices.Equal(n.Against[nvidiaFull]["sdr"], []string{notMade}) || len(n.Against[nvidiaEncode]["hdr"]) != 0 {
		t.Errorf("the judgement: %+v", n)
	}
	if why := whyNot(r); len(why) != 1 || why[notHere] == 0 || len(r.Decoding) != 0 {
		t.Errorf("not tried: %v, decoding %v", why, r.Decoding)
	}
}

// When something goes wrong with a card it is asked whether it still answers.
func TestTrouble(t *testing.T) {
	// The way everything stays on the card fails again and again, for a reason
	// nobody knows, and the card itself is well: so only that way is given up.
	odd := answer{Has: []string{"scale_cuda"}, Not: []string{"psnr"}, Exit: 1, Said: "[error] something nobody has seen"}
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{odd}}, nil)
	ids := idsOf(r)
	i := slices.Index(ids, "nvidia-full/sdr/whole")
	if i < 0 || !slices.Equal(ids[i:i+4], []string{"nvidia-full/sdr/whole", "nvidia-encode/open-check", "nvidia-full/sdr/jump", "nvidia-encode/open-check-2"}) ||
		!slices.Contains(ids, "nvidia-encode/open-check-3") || slices.Contains(ids, "nvidia-encode/open-check-4") || slices.Contains(ids, "nvidia-full/hdr/jump") {
		t.Errorf("the runs are %q", ids)
	}
	if why := whyNot(r); len(why) != 1 || why[pathGone] == 0 {
		t.Errorf("not tried: %v", why)
	}
	if !slices.Contains(ids, "decode/nvidia/av1-8") || !slices.Contains(ids, "nvidia-encode/hdr/long") {
		t.Error("the rest of what the card can do was given up as well")
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordPassed || v.Vendors[nvidia].Against[nvidiaFull]["sdr"][0] != notRan {
		t.Errorf("the judgement: %+v", v.Vendors[nvidia])
	}
	if len(r.NvidiaSmi) != 3 {
		t.Error("nobody looked at the card during the other path's long run")
	}

	// The card is lost altogether: after the first failure it does not open any
	// more.
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	lost := answer{Has: []string{"h264_nvenc"}, From: 4, Exit: 1, Said: "[h264_nvenc @ 0x1] [error] dl_fn->cuda_dl->cuCtxPushCurrent(ctx->cu_context) failed -> CUDA_ERROR_UNKNOWN: unknown error"}
	r, _ = tested(t, stop, standIn{Rules: []answer{lost}}, func(o *Options, _ *bench) {
		o.Progress = func(p Progress) {
			if p.Stage == stageOthers {
				cancel(ErrStopped)
			}
		}
	})
	if e := find(t, r, "nvidia-encode/open-check"); e.Class != badState {
		t.Errorf("%+v", e)
	}
	if ids := idsOf(r); slices.Contains(ids, "nvidia-full/sdr/whole") || !slices.Contains(ids, "intel-full/hdr/speed") {
		t.Errorf("the runs are %q", ids)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordNoAnswer || v.Vendors[intel].Word != wordPassed || whyNot(r)[cardGone] == 0 {
		t.Errorf("the judgement: %+v; not tried %v", v.Vendors, whyNot(r))
	}
}

// A card that cannot decode a format says so, and is none the worse for it.
func TestDecodingTable(t *testing.T) {
	no := answer{Has: []string{"psnr", "scale_cuda", "d-av1"}, Exit: 1, Said: "[av1 @ 0x1] [error] Your platform doesn't support hardware accelerated AV1 decoding."}
	odd := answer{Has: []string{"psnr", "scale_cuda", "d-vp9"}, Exit: 1, Said: "[error] something nobody has seen"}
	other := answer{Has: []string{"psnr", "scale_cuda", "d-hevc-12"}, Work: true, Like: 14, Low: 12}
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{no, odd, other}}, nil)
	got := map[string]Decoded{}
	for _, d := range r.Decoding[nvidia] {
		got[d.Sample] = d
	}
	if d := got["av1-8"]; d.OnCard || d.Class != thisFilm {
		t.Errorf("AV1: %+v", d)
	}
	if d := got["vp9-10"]; d.OnCard || d.Class != unknownClass {
		t.Errorf("VP9: %+v", d)
	}
	if d := got["hevc-12"]; d.OnCard || d.Frames != 48 || d.Average > 14.1 {
		t.Errorf("HEVC with 12 bits: %+v", d)
	}
	if d := got["h264-8"]; !d.OnCard || d.Average < 40 {
		t.Errorf("H.264: %+v", d)
	}
	for _, d := range r.Decoding[intel] {
		if !d.OnCard {
			t.Errorf("Intel's: %+v", d)
		}
	}
	if ids := idsOf(r); slices.Contains(ids, "nvidia-encode/open-check") || len(got) != len(samples) {
		t.Errorf("the runs are %q", ids)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordPassed {
		t.Errorf("the judgement: %+v", v.Vendors[nvidia])
	}
}

// A run that says nothing is ended, and the card asked again. One that cannot be
// ended is left alone, and so is its card.
func TestHangs(t *testing.T) {
	silent := answer{Has: []string{"h264_nvenc", "-i sdr.mkv", "-force_key_frames 3,6,9"}, Not: []string{"scale_cuda"}, Only: 1, Hang: true}
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	untilHDR := func(o *Options, b *bench) {
		b.early = 3 * time.Second // the good runs have to manage that too, on any PC
		o.Progress = func(p Progress) {
			if p.Stage == stageProcessorHDR {
				cancel(ErrStopped)
			}
		}
	}
	r, _ := tested(t, stop, standIn{Rules: []answer{silent}}, untilHDR)
	if e := find(t, r, "nvidia-encode/sdr/whole"); e.Ended != noOutput || e.Exit != nil {
		t.Errorf("%+v", e)
	}
	if e := find(t, r, "nvidia-encode/open-check"); e.Ended != endedOK {
		t.Errorf("%+v", e)
	}
	if e := find(t, r, "nvidia-encode/sdr/jump"); e.Ended != endedOK {
		t.Errorf("the test did not go on: %+v", e)
	}

	// Now one that no killing ends. It is a real process, so it is ended here,
	// afterwards.
	stop, cancel2 := context.WithCancelCause(context.Background())
	defer cancel2(nil)
	var left []*os.Process
	r, _ = tested(t, stop, standIn{Rules: []answer{silent}}, func(o *Options, b *bench) {
		b.early, b.stopLimit = 3*time.Second, 2*time.Second
		b.kill = func(p *os.Process) error {
			if len(left) == 0 {
				left = append(left, p)
				return nil
			}
			return p.Kill()
		}
		o.Progress = func(p Progress) {
			if p.Stage == stageOthers {
				cancel2(ErrStopped)
			}
		}
	})
	for _, p := range left {
		p.Kill()
	}
	if e := find(t, r, "nvidia-encode/sdr/whole"); e.Ended != wasStuck {
		t.Errorf("%+v", e)
	}
	ids := idsOf(r)
	for _, id := range ids[slices.Index(ids, "nvidia-encode/sdr/whole")+1:] {
		if vendorOfRun(id) == nvidia {
			t.Errorf("%s was tried although a run with that card is stuck", id)
		}
	}
	if !slices.Contains(ids, "intel-full/hdr/jump") || whyNot(r)[cardStuck] == 0 || len(r.NvidiaSmi) != 1 {
		t.Errorf("the runs are %q, not tried %v, nvidia-smi %d", ids, whyNot(r), len(r.NvidiaSmi))
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordStuck || v.Vendors[intel].Word != wordPassed {
		t.Errorf("the judgement: %+v", v.Vendors)
	}
}

// NVIDIA's own small program can fail and hang like any other.
func TestNvidiaSmi(t *testing.T) {
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	until := func(o *Options, _ *bench) {
		o.Progress = func(p Progress) {
			if p.Stage == stageProcessorHDR {
				cancel(ErrStopped)
			}
		}
	}
	r, _ := tested(t, stop, standIn{Rules: []answer{{Has: []string{"--query-gpu"}, Exit: 9, Out: "NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n"}}}, until)
	e := find(t, r, "nvidia-smi")
	if e.Ended != endedFailed || *e.Exit != 9 || len(e.Said) != 1 || !strings.HasPrefix(e.Said[0], "NVIDIA-SMI has failed") || !slices.Contains(r.NotKnown, "nvidia-smi") {
		t.Errorf("%+v, not known %q", e, r.NotKnown)
	}
	if !slices.Contains(idsOf(r), "nvidia-full/sdr/jump") {
		t.Error("the card was given up because of it")
	}

	stop, cancel = context.WithCancelCause(context.Background())
	defer cancel(nil)
	var left []*os.Process
	r, _ = tested(t, stop, standIn{Rules: []answer{{Has: []string{"--query-gpu"}, Hang: true}}}, func(o *Options, b *bench) {
		until(o, b)
		b.limits.smi, b.stopLimit = 300*time.Millisecond, 200*time.Millisecond
		b.kill = func(p *os.Process) error { left = append(left, p); return nil }
	})
	for _, p := range left {
		p.Kill()
	}
	if e := find(t, r, "nvidia-smi"); e.Ended != wasStuck {
		t.Errorf("%+v", e)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordStuck || slices.Contains(idsOf(r), "nvidia-encode/sdr/whole") {
		t.Errorf("the judgement: %+v, runs %q", v.Vendors[nvidia], idsOf(r))
	}

	// Or not be there. That is said, and nothing without a name is started: not
	// at the beginning, not in the middle of the long run, not at the end.
	r, _ = tested(t, context.Background(), standIn{}, func(_ *Options, b *bench) { b.smi = func() string { return "" } })
	if slices.Contains(idsOf(r), "nvidia-smi") || len(r.NvidiaSmi) > 0 || !slices.Contains(r.NotKnown, "nvidia-smi") {
		t.Errorf("runs %q, not known %q", idsOf(r), r.NotKnown)
	}
	if find(t, r, "nvidia-full/hdr/long").Ended != endedOK || Judge(r).Vendors[nvidia].Word != wordPassed {
		t.Errorf("the judgement: %+v", Judge(r).Vendors[nvidia])
	}
}

// A run in the middle of which the PC slept says nothing, and is made again.
func TestSleepInTheMiddle(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "asleep")
	slow := answer{Has: []string{"h264_nvenc", "-i sdr.mkv", "-force_key_frames 3,6,9"}, Not: []string{"scale_cuda"}, Only: 1, Touch: mark, WaitMs: 1500, Exit: 1, Said: "[error] something nobody has seen"}
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	var ahead atomic.Int64
	go func() {
		for range 3000 {
			if _, err := os.Stat(mark); err == nil {
				ahead.Store(int64(3 * time.Hour))
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	r, _ := tested(t, stop, standIn{Rules: []answer{slow}}, func(o *Options, b *bench) {
		b.now = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
		o.Progress = func(p Progress) {
			if p.Stage == stageProcessorHDR {
				cancel(ErrStopped)
			}
		}
	})
	ids := idsOf(r)
	i := slices.Index(ids, "nvidia-encode/sdr/whole")
	if i < 0 || ids[i+1] != ids[i] || !r.Runs[i].Slept || r.Runs[i+1].Slept || r.Runs[i+1].Ended != endedOK || slices.Contains(ids, "nvidia-encode/open-check") {
		t.Errorf("the runs are %q", ids)
	}
	v := Judge(r)
	if !slices.Contains(v.Notes, "slept") || len(v.Vendors[nvidia].Against[nvidiaEncode]["sdr"]) != 1 {
		t.Errorf("the judgement: %+v", v)
	}
	if r.TookMs < (3 * time.Hour).Milliseconds() {
		t.Errorf("the clock was not moved: %d ms", r.TookMs)
	}
	if why := whyNot(r); why[noTime] != 0 {
		t.Error("the time the PC slept was counted as time the test took")
	}
}

// After the time is up nothing new begins. What decides about the cards has been
// done by then, because it comes first.
func TestOutOfTime(t *testing.T) {
	decided := len(slices.Concat(table[:6]...))
	r, commands := tested(t, context.Background(), standIn{}, func(_ *Options, b *bench) {
		b.used = func(t *test) time.Duration {
			if len(t.r.Runs) >= decided {
				return usualBudget
			}
			return usualBudget - time.Second
		}
	})
	if got, want := idsOf(r), slices.Concat(table[:6]...); !slices.Equal(got, want) {
		t.Errorf("the runs are %q", got)
	}
	if why := whyNot(r); r.State != stateOutOfTime || len(why) != 1 || why[noTime] == 0 {
		t.Errorf("%s, not tried %v", r.State, why)
	}
	v := Judge(r)
	if v.Vendors[nvidia].Word != wordPassed || v.Vendors[intel].Word != wordNotFinished || !slices.Equal(v.Notes, []string{"out-of-time"}) {
		t.Errorf("the judgement: %+v", v)
	}

	// In the middle of what decides: the checks of the last run are still made.
	r, commands = tested(t, context.Background(), standIn{}, func(_ *Options, b *bench) {
		b.used = func(t *test) time.Duration {
			if n := len(t.r.Runs); n > 0 && t.r.Runs[n-1].ID == "nvidia-full/hdr/jump" {
				return usualBudget
			}
			return 0
		}
	})
	if c := readingOf(r).like["nvidia-full/hdr/jump:join"]; c == nil || c.Frames != 47 {
		t.Errorf("the last run was not looked at: %+v, %s", c, commands[len(commands)-1])
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordNotFinished {
		t.Errorf("the judgement: %+v", v.Vendors[nvidia])
	}
}

// A test is stopped by a film, by the owner, or because the program closes. It
// comes back at once, and says which.
func TestStopped(t *testing.T) {
	for _, c := range []struct {
		cause       error
		word, noted string
	}{{ErrFilmStarted, "film", "film-started"}, {ErrStopped, "owner", "stopped"}, {ErrClosing, "closing", "closed"}, {nil, "closing", "closed"}} {
		mark := filepath.Join(t.TempDir(), "in-flight")
		hangs := answer{Has: []string{"h264_nvenc", "-i sdr.mkv"}, Not: []string{"scale_cuda"}, Hang: true, Touch: mark}
		ctx, cancel := context.WithCancelCause(context.Background())
		var at time.Time
		go func() {
			for range 3000 {
				if _, err := os.Stat(mark); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			at = time.Now()
			cancel(c.cause)
		}()
		r, _ := tested(t, ctx, standIn{Rules: []answer{hangs}}, nil)
		if took := time.Since(at); took > 5*time.Second {
			t.Errorf("%v: it came back after %v", c.cause, took)
		}
		if e := r.Runs[len(r.Runs)-1]; e.ID != "nvidia-encode/sdr/whole" || e.Ended != wasCancelled {
			t.Errorf("%v: the last run is %+v", c.cause, e)
		}
		v := Judge(r)
		if r.State != stateCancelled || r.Cause != c.word || !slices.Equal(v.Notes, []string{c.noted}) || v.Vendors[nvidia].Word != wordNotFinished {
			t.Errorf("%v: %s, %q, %+v", c.cause, r.State, r.Cause, v)
		}
	}

	// Stopped before it began: a report that says so, and nothing was opened.
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(ErrFilmStarted)
	r, commands := tested(t, ctx, standIn{}, nil)
	if len(r.Runs) != 0 || r.State != stateCancelled || r.Cause != "film" || commands[0] != "" {
		t.Errorf("%d runs, %s, %s, %q", len(r.Runs), r.State, r.Cause, commands)
	}
	if v := Judge(r); v.Vendors[nvidia].Word != wordNothingYet || v.Vendors[intel].Word != wordNothingYet {
		t.Errorf("the judgement: %+v", v.Vendors)
	}
}

// What a PC says of its people must not be in the file, wherever it is said.
func TestNothingPrivate(t *testing.T) {
	planted := "[h264_nvenc @ 0x55d0c1a2b3c4] [error] Cannot open C:\\Users\\Ingeborg\\Films\\Our Holiday\\settings.ini\n" +
		"[error] greetings from INGEBORG-PC to Ingeborg\n[error] at 192.168.1.77, 0x7ffd12345678\nand /home/ingeborg/films/x\n[warning] of no interest"
	r, _ := tested(t, context.Background(), standIn{Rules: []answer{
		{Has: []string{"-version"}, Out: "ffmpeg version 8.1.3-Ingeborg Copyright\n"},
		{Has: []string{"--query-gpu"}, Out: "Ingeborg's own card, 560.94, 6144, 412, [N/A], P8, 41\n"},
		{Has: []string{"-force_key_frames"}, Said: planted, Work: true},
		{Has: []string{"psnr", "scale_cuda"}, Said: planted, Exit: 1},
		{Has: []string{"psnr"}, Said: planted, Work: true},
		{Has: []string{"-y -f lavfi"}, Said: planted, Work: true},
	}}, func(o *Options, b *bench) {
		o.App, o.Private = "v1 of Kasimir", []string{"Kasimir the Great", "Max"}
		b.names = func() []string { return []string{"INGEBORG-PC", "Ingeborg", "User"} }
		b.look = func() (PC, []string) {
			return PC{Processor: "Ingeborg's CPU", Adapters: []Adapter{{Vendor: nvidia, Name: "Kasimir RTX", Driver: "C:\\Users"}, {Vendor: "other", Name: "A screen of somebody"}}}, nil
		}
	})
	text := asJSON(t, r)
	for _, bad := range []string{"ngeborg", "NGEBORG", "asimir", "Holiday", "Users", "home", "192.168", "7ffd12345678", "55d0c1a2b3c4", "somebody"} {
		if i := strings.Index(text, bad); i >= 0 {
			t.Errorf("%q is in the report: ...%s...", bad, text[max(0, i-100):min(len(text), i+100)])
		}
	}
	e := find(t, r, "nvidia-encode/open")
	if e.Removed != 1 || !slices.Contains(e.Said, "[h264_nvenc] [error] Cannot open [path]") || !slices.Contains(e.Said, "[error] at [address], [address]") {
		t.Errorf("%d removed, kept %q", e.Removed, e.Said)
	}
	if r.PrivateWordsNotSearchable != 4 { // Max, User, "the" and "PC"
		t.Errorf("%d words could not be looked for", r.PrivateWordsNotSearchable)
	}
	if n := r.NvidiaSmi[0]; n.Name != "" || n.BusyPercent != nil || n.Driver != "560.94" {
		t.Errorf("nvidia-smi: %+v", n)
	}
}

func TestNoConverter(t *testing.T) {
	exe := standIn{How: "pretend", Rules: []answer{{Has: []string{"-version"}, Out: "this is something else\n"}}}.use(t)
	for name, o := range map[string]Options{
		"nothing given":      options(t, "", ""),
		"no such file":       options(t, exe+"-not-there", exe+"-not-there"),
		"no ffprobe":         options(t, exe, ""),
		"some other program": options(t, exe, exe),
	} {
		if r, err := runTest(context.Background(), o, quickBench()); r != nil || !errors.Is(err, ErrNoConverter) {
			t.Errorf("%s: %v, %v", name, r, err)
		}
		if _, err := os.Stat(filepath.Join(o.Dir, reportNames[0])); err == nil {
			t.Errorf("%s: a report was written", name)
		}
	}
}

// There is one card, so there is one test at a time.
func TestOneAtATime(t *testing.T) {
	exe := standIn{How: "pretend"}.use(t)
	ctx, cancel := context.WithCancel(context.Background())
	o := options(t, exe, exe)
	var second error
	o.Progress = func(Progress) {
		if second == nil {
			_, second = runTest(context.Background(), options(t, exe, exe), quickBench())
			cancel()
		}
	}
	if _, err := runTest(ctx, o, quickBench()); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(second, ErrRunning) {
		t.Errorf("a second test at the same time: %v", second)
	}
	// And after the first is over, another may begin. It knows when the last was.
	b := quickBench()
	b.now = func() time.Time { return time.Now().Add(time.Hour) }
	o.Progress = nil
	r, err := runTest(ctx, o, b)
	if err != nil || r.SinceLastTestSec < 3500 || r.SinceLastTestSec > 3700 {
		t.Errorf("%v, %v", r, err)
	}
	if got := filesIn(t, o.Dir); !reflect.DeepEqual(got, []string{"hardware-report-1.json", "hardware-report.json"}) {
		t.Errorf("the reports are %q", got)
	}
}
