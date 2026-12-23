package hwprobe

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// The tests have no graphics card, and none of them pretends that a card did
// something. What they can show is that this package notices what it should and
// comes back whatever happens. For that the test program stands in as the
// converter, in one of four ways:
//
//   - "pretend" (this file) makes everything up: it answers every command at
//     once, with films that have the right shape and nothing in them, and says
//     what a test tells it to say. The words, exit codes and delays are those of
//     real failures as far as they are known. This needs no ffmpeg, so it runs
//     everywhere;
//   - "twin" (twin_test.go) turns a card's command into the processor's and has
//     the real ffmpeg do it: real films, real chunks, every check;
//   - "words" (pin_test.go) writes down the command it was given;
//   - "victim" (report_test.go) is not a converter but a program that runs a
//     test, for being killed in the middle of one.
const standInVar = "LM_HWPROBE_STANDIN"

// standIn is what a stand-in is told, as JSON in that variable.
type standIn struct {
	How     string
	Real    string            // the real ffmpeg, for the twin
	Faults  map[string]string // for the twin: what it does wrong in which path
	Log     string            // the file every command is added to
	Reports string            // where the reports are, for pretend to look what the newest says
	Missing []string          // what the converter does not have
	Rules   []answer          // for pretend: the first one that fits is followed
	Speeds  map[string]float64
	Dir     string // for the victim
	Talks   bool   // for the one that is left behind: it goes on writing
}

// answer is what the pretended converter does with some of its commands.
type answer struct {
	Has    []string // all of these are somewhere in the command
	Not    []string // and none of these
	From   int      // from the how-manieth such command on, counted from 1; 0 for all of them
	Only   int      // the how-manieth such command only
	Chat   int      // so many lines of no interest first
	Said   string   // what it says
	Exit   int
	WaitMs int    // how long it takes over it
	Hang   bool   // it says that and never ends
	Touch  string // a file it makes first, for a test that waits for it
	Leaves bool   // it ends, but leaves another program behind that has hold of its output
	Talks  bool   // and that one goes on writing into it
	Work   bool   // it says that, and then does what it was asked to do
	Out    string
	Flood  int     // so many bytes of output
	Like   float64 // how much alike two pictures are, in decibels; the worst frame has LikeLow
	Low    float64
	Extra  bool // where the speed is measured there is a key frame that nobody asked for
	Stands int  // there it also makes nothing at all for so many milliseconds, right after the first frame
}

func (a answer) fits(command string) bool {
	has := func(w string) bool { return strings.Contains(command, w) }
	return !slices.ContainsFunc(a.Has, func(w string) bool { return !has(w) }) && !slices.ContainsFunc(a.Not, has)
}

func TestMain(m *testing.M) {
	if set := os.Getenv(standInVar); set != "" {
		var s standIn
		if err := json.Unmarshal([]byte(set), &s); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(99)
		}
		switch s.How {
		case "pretend":
			s.pretend(os.Args[1:])
		case "twin":
			s.twin(os.Args[1:])
		case "words":
			b, _ := json.Marshal(os.Args[1:])
			s.note(string(b))
			os.Exit(1)
		case "victim":
			victim(s)
		case "left behind":
			for s.Talks {
				if _, err := os.Stat(s.Log); err != nil {
					break
				}
				fmt.Println("and another word")
				time.Sleep(100 * time.Millisecond)
			}
			hang(s.Log)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// use has every process that is started from now on in this test stand in as
// described, and returns where to find it.
func (s standIn) use(t *testing.T) (exe string) {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(standInVar, string(b))
	// A program built with the race detector waits a second before it ends. The
	// stand-ins are this very program, and there are hundreds of them.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	if exe, err = os.Executable(); err != nil {
		t.Fatal(err)
	}
	return exe
}

// tools finds the real converter.
func tools(t *testing.T) (ffmpeg, ffprobe string) {
	t.Helper()
	ffmpeg, ffprobe = probe.FindFFmpeg(), probe.Find()
	if ffmpeg == "" || ffprobe == "" {
		if os.Getenv("LM_REQUIRE_FFMPEG") != "" {
			t.Fatal("ffmpeg and ffprobe were not found, and LM_REQUIRE_FFMPEG says they must be")
		}
		t.Skip("ffmpeg and ffprobe are not installed here")
	}
	return ffmpeg, ffprobe
}

// The pretended converter. It keeps to one invention: a film's frames are listed
// in plain text where their pictures would be. So the pretended ffprobe can
// read what the pretended ffmpeg wrote, also when it was taken apart and put
// together again.

func (s standIn) pretend(args []string) {
	command := strings.Join(args, " ")
	before := s.note(command)
	for _, a := range s.Rules {
		if !a.fits(command) {
			continue
		}
		nth := 1
		for _, b := range before {
			if a.fits(b) {
				nth++
			}
		}
		if a.From > 0 && nth < a.From || a.Only > 0 && nth != a.Only {
			continue
		}
		if a.Touch != "" {
			os.WriteFile(a.Touch, nil, 0o600)
		}
		time.Sleep(time.Duration(a.WaitMs) * time.Millisecond)
		os.Stderr.WriteString(strings.Repeat("[verbose] and another thing\n", a.Chat))
		if a.Said != "" {
			fmt.Fprintln(os.Stderr, a.Said)
		}
		os.Stdout.WriteString(a.Out)
		for left := a.Flood; left > 0; left -= 1 << 16 {
			if _, err := os.Stdout.Write(make([]byte, 1<<16)); err != nil {
				os.Exit(1)
			}
		}
		if a.Leaves {
			set, _ := json.Marshal(standIn{How: "left behind", Log: a.Touch, Talks: a.Talks})
			other := exec.Command(os.Args[0])
			other.Env, other.Dir = append(os.Environ(), standInVar+"="+string(set)), os.TempDir()
			other.Stdout, other.Stderr = os.Stdout, os.Stderr
			if err := other.Start(); err != nil {
				os.Exit(97)
			}
		}
		switch {
		case a.Hang:
			hang(a.Touch)
		case a.Work:
			s.work(args, command, a)
			os.Exit(0)
		}
		os.Exit(a.Exit)
	}
	s.work(args, command, answer{})
}

// hang does not end by itself, as far as any test here can wait. But it must not
// be left behind for good when whoever started it is gone: so it ends when the
// test takes away the file it made, and after five minutes in any case.
func hang(file string) {
	for range 3000 {
		time.Sleep(100 * time.Millisecond)
		if _, err := os.Stat(file); file != "" && err != nil {
			os.Exit(1)
		}
	}
}

// note adds a command to the log and returns those before it.
func (s standIn) note(command string) (before []string) {
	if s.Log == "" {
		return nil
	}
	b, _ := os.ReadFile(s.Log)
	f, err := os.OpenFile(s.Log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(98)
	}
	if s.Reports != "" {
		// What the report on the disk says at this moment about what is going on.
		if r, err := read(s.Reports, reportNames[0]); err == nil && r.InFlight != nil {
			command += inFlight + r.InFlight.ID
		}
	}
	f.WriteString(command + "\n")
	f.Close()
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// inFlight stands in the log between a command and the run that the report on
// the disk names at that moment.
const inFlight = " <- "

// What a converter that has everything says of itself, cut down to a few names.
const (
	pretendedEncoders = ` V..... = Video
 ------
 V..... libsvtav1            SVT-AV1 encoder (codec av1)
 V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 (codec h264)
 V....D h264_nvenc           NVIDIA NVENC H.264 encoder (codec h264)
 V..... h264_qsv             H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 (Intel Quick Sync Video acceleration) (codec h264)
 V....D libx265              libx265 H.265 / HEVC (codec hevc)
 V.S..D mpeg2video           MPEG-2 video
 V.S..D mpeg4                MPEG-4 part 2
 V....D libvpx-vp9           libvpx VP9 (codec vp9)
 A....D aac                  AAC (Advanced Audio Coding)
`
	pretendedFilters = ` T. = Timeline support
  ------
 TS bwdif             V->V       Deinterlace the input image.
 .. fps               V->V       Force constant framerate.
 .. hwdownload        V->V       Download a hardware frame to a normal frame
 .. hwmap             V->V       Map hardware frames
 .. scale             V->V       Scale the input video size and/or convert the image format.
 .. scale_cuda        V->V       GPU accelerated video resizer
 .S tonemapx          V->V       SIMD optimized HDR to SDR tonemapping
 .. tonemap_cuda      V->V       GPU accelerated HDR to SDR tonemapping
 .. vpp_qsv           V->V       Quick Sync Video "VPP"
`
)

// frame is one frame of a pretended film: which one, whether it is a key frame,
// and its line for ffprobe.
type frame struct {
	n    int64
	key  bool
	line string
}

// work does what a command asks for.
func (s standIn) work(args []string, command string, a answer) {
	has := func(w string) bool { return strings.Contains(command, w) }
	after := func(word string) string {
		if i := slices.Index(args, word); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	last := args[len(args)-1]
	switch {
	case has("-version"):
		fmt.Println("ffmpeg version 8.1.3-Pretended Copyright (c) 2000-2026 the FFmpeg developers")
	case has("-hwaccels"):
		fmt.Print("Hardware acceleration methods:\ncuda\nqsv\nd3d11va\n\n")
	case has("-init_hw_device list"):
		fmt.Print("Supported hardware device types:\ncuda\nqsv\nd3d11va\n\n")
	case has("-encoders"):
		fmt.Print(without(pretendedEncoders, s.Missing))
	case has("-filters"):
		fmt.Print(without(pretendedFilters, s.Missing))
	case has("--query-gpu="):
		fmt.Print("NVIDIA GeForce RTX 3060 Laptop GPU, 560.94, 6144, 412, 3, P8, 41\r\n")
	case has(" -y -f lavfi"):
		if err := os.WriteFile(last, []byte("a pretended film"), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case has("packet=pts_time -of"):
		for _, f := range usualFilms() {
			if f.file == last {
				for i := range f.frames {
					fmt.Printf("%.6f\r\n", float64(f.first)/1000+float64(i)*float64(f.last-f.first)/1000/float64(f.frames-1))
				}
			}
		}
	case has("packet=pts_time,dts_time"):
		for _, f := range framesIn(last) {
			fmt.Print(f.line + "\r\n")
		}
	case has("stream=profile,level"):
		look := `"width": 1920, "height": 1080, "pix_fmt": "yuv420p", "color_range": "tv", "color_space": "bt709", "color_transfer": "bt709", "color_primaries": "bt709"`
		fmt.Printf(`{"frames": [{%s, "sample_aspect_ratio": "1:1"}], "programs": [], "streams": [{"profile": "High", "level": 40, "has_b_frames": 0, %s}]}`, look, look)
	case has("-f image2pipe"):
		os.Stdout.WriteString("\xff\xd8 a pretended picture")
	case has("psnr=stats_file=-"):
		n := 48
		if strings.HasSuffix(after("-i"), ".mp4") {
			all := framesIn(after("-i"))
			n = len(all)
			if _, span, cut := strings.Cut(command, "trim=start="); cut {
				from, rest, _ := strings.Cut(span, ":end=")
				to, _, _ := strings.Cut(rest, ",")
				n = 0
				for _, f := range all {
					if at, _, _ := strings.Cut(f.line, ","); inSpan(at, from, to) {
						n++
					}
				}
			}
		}
		like, low := a.Like, a.Low
		if like == 0 {
			like, low = 45, 40
		}
		for i := range n {
			v := like
			if i == n/2 {
				v = low
			}
			fmt.Printf("n:%d mse_avg:2.06 psnr_avg:%.2f psnr_y:%.2f psnr_u:inf psnr_v:48.00 \r\n", i+1, v, v)
		}
	case has("-f framecrc") && has("-stream_loop"):
		s.crawl(command, a)
	case has("-f framecrc"):
		fmt.Print("#software: Lavf62.12.103\n#tb 0: 1001/24000\n")
		for i := range int64(openFrames) {
			line := fmt.Sprintf("0, %10d, %10d,        1,     3782, 0x9cad76d4", i, i)
			if i != 0 && i != openKey {
				line += ", F=0x0"
			}
			fmt.Println(line)
		}
	case has("-f mp4"):
		s.film(command, after)
	default:
		fmt.Fprintln(os.Stderr, "the pretended converter does not know this command:", command)
		os.Exit(97)
	}
	os.Exit(0)
}

func without(list string, names []string) string {
	var kept []string
	for _, line := range strings.Split(list, "\n") {
		if f := strings.Fields(line); len(f) < 2 || !slices.Contains(names, f[1]) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func inSpan(at, from, to string) bool {
	a, _ := seconds(at)
	f, _ := seconds(from)
	t, _ := seconds(to)
	return a >= f && a < t
}

// film writes the pieces of a converted film.
func (s standIn) film(command string, after func(string) string) {
	var f *film
	for _, x := range usualFilms() {
		if x.file == after("-i") {
			f = x
		}
	}
	if f == nil {
		fmt.Fprintln(os.Stderr, "no such film")
		os.Exit(1)
	}
	at := func(n int64) string { return fmt.Sprintf("%.6f", float64(n)*rateDen/rateNum+1) }
	tick := func(ms int64) int64 { return (ms*rateNum/rateDen + 500) / 1000 }
	begin, first := tick(f.cuts[0]), tick(f.cuts[0])
	if _, trim, jump := strings.Cut(command, "trim=start="); jump {
		from, _, _ := strings.Cut(trim, ",")
		ms, _ := seconds(from)
		for begin = first; filmMs(begin) < ms; begin++ {
		}
	}
	key := map[int64]bool{begin: true}
	for _, word := range strings.Split(after("-force_key_frames"), ",") {
		for i, target := range f.targets {
			if strconv.FormatInt(target, 10) == word && i > 0 {
				key[tick(f.cuts[i])] = true
			}
		}
	}
	box := func(name string, content string) {
		b := binary.BigEndian.AppendUint32(nil, uint32(len(content)+8))
		os.Stdout.Write(append(append(b, name...), content...))
	}
	box("ftyp", "isom")
	box("moov", fmt.Sprintf("%dx%d", f.w, f.h))
	var part strings.Builder
	for n := begin; n < first+int64(f.frames); n++ {
		if key[n] && n > begin {
			box("moof", "")
			box("mdat", part.String())
			part.Reset()
		}
		flags := "___"
		if key[n] {
			flags = "K__"
		}
		fmt.Fprintf(&part, "%s,%s,%d,%s\n", at(n), at(n), 20000*f.maxK/10000, flags)
	}
	box("moof", "")
	box("mdat", part.String())
	box("mfra", "")
}

// framesIn lists the frames of a pretended film.
func framesIn(file string) (all []frame) {
	b, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for len(b) >= 8 {
		size := int(binary.BigEndian.Uint32(b))
		if string(b[4:8]) == "mdat" {
			for _, line := range strings.Split(strings.TrimSuffix(string(b[8:size]), "\n"), "\n") {
				all = append(all, frame{key: strings.HasSuffix(line, "K__"), line: line})
			}
		}
		b = b[size:]
	}
	return all
}

// extraKey is the frame that is a key frame too many.
const extraKey = 40

// crawl writes a line for every frame at the speed the test gave for this path
// and film, until nobody reads them any more.
func (s standIn) crawl(command string, a answer) {
	path, film := pathOf(command), "sdr"
	if strings.Contains(command, "-i hdr.mkv") {
		film = "hdr"
	}
	speed := s.Speeds[path+"/"+film]
	if speed == 0 {
		// Far apart, because what is measured in a tenth of a second on a busy PC
		// can be half of it, or twice.
		speed = map[string]float64{software: 4, intelEncode: 16, nvidiaEncode: 20, intelFull: 24, nvidiaFull: 30}[path]
	}
	began, key := time.Now(), int64(0)
	for n := int64(0); ; time.Sleep(3 * time.Millisecond) {
		var lines strings.Builder
		for ; float64(n) < time.Since(began).Seconds()*speed*rateNum/rateDen+1; n++ {
			flags := ", F=0x0"
			if n == (key*keyEvery*rateNum+rateDen-1)/rateDen {
				flags, key = "", key+1
			}
			if n == extraKey && a.Extra {
				flags = ""
			}
			fmt.Fprintf(&lines, "0, %10d, %10d,        1,     3782, 0x9cad76d4%s\n", n, n, flags)
		}
		if _, err := os.Stdout.WriteString(lines.String()); err != nil {
			os.Exit(0)
		}
		if a.Stands > 0 {
			still := time.Duration(a.Stands) * time.Millisecond
			time.Sleep(still)
			began, a.Stands = began.Add(still), 0
		}
	}
}

// quickBench is the test with short waits, for the pretended converter, on a PC
// with both cards.
func quickBench() *bench {
	b := usual()
	b.system = "windows" // so that Intel's path is tried as well
	b.settle, b.window, b.longWindow, b.ends, b.pause = 10*time.Millisecond, 60*time.Millisecond, 120*time.Millisecond, 40*time.Millisecond, 0
	b.busyPause, b.patience = 20*time.Millisecond, 200*time.Millisecond
	b.freeRoom = func(string) (int64, error) { return 1 << 40, nil }
	b.fullSpeed = func(*os.Process) error { return nil }
	b.look = func() (PC, []string) {
		return PC{Cores: 8, Adapters: []Adapter{
			{Vendor: nvidia, Name: "NVIDIA GeForce RTX 3060 Laptop GPU", Driver: "32.0.15.6094", DriverDate: "8-14-2024", Works: true},
			{Vendor: intel, Name: "Intel(R) UHD Graphics", Driver: "31.0.101.5333", Works: true}}}, nil
	}
	b.power = func() *Power { return &Power{Source: "mains"} }
	b.names = func() []string { return []string{} }
	b.smi = func() string { exe, _ := os.Executable(); return exe }
	return b
}

// options are for a test in folders of its own.
func options(t *testing.T, ffmpeg, ffprobe string) Options {
	dir := t.TempDir()
	return Options{FFmpeg: ffmpeg, FFprobe: ffprobe, WorkDir: filepath.Join(dir, "work"), Dir: filepath.Join(dir, "reports"), App: "v0.0.0-test"}
}

// find returns the last run of a name, or fails.
func find(t *testing.T, r *Report, id string) *Entry {
	t.Helper()
	if e := readingOf(r).runs[id]; e != nil {
		return e
	}
	t.Fatalf("there is no run %q in the report", id)
	return nil
}
