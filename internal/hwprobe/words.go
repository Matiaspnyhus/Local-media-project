package hwprobe

import (
	"fmt"
	"strconv"
	"strings"
)

// This file holds every command the test gives to ffmpeg and ffprobe, and
// nothing else in the package makes one. They are put together from fixed
// words and whole numbers only. Nothing that ffmpeg, Windows, the environment
// or the caller said ever becomes part of one, and no path of a file either:
// every process runs in the work folder and names its files by the fixed
// names in this package.
//
// Where the words come from and why each is there is in
// docs/design/M4-hardware.md, sections 1.2 to 1.4. The processor's own row is
// a copy of what internal/hls says for a play; a test holds the two together
// (pin_test.go). None of the card's words has been read by a card yet.

// The five ways a film can be converted.
const (
	software     = "software"
	nvidiaFull   = "nvidia-full"   // the card decodes, sizes and encodes
	nvidiaEncode = "nvidia-encode" // the card only encodes
	intelFull    = "intel-full"
	intelEncode  = "intel-encode"
)

const (
	nvidia = "nvidia"
	intel  = "intel"
)

// vendorOf says whose card a path uses; "" for the processor's.
func vendorOf(path string) string {
	switch path {
	case nvidiaFull, nvidiaEncode:
		return nvidia
	case intelFull, intelEncode:
		return intel
	}
	return ""
}

// parts are the encoder and the filters the converter must have for a path to
// be tried with a film. They are looked up in the lists it prints: what it says
// when something is missing differs from case to case.
func parts(path string, l light) []string {
	var need []string
	switch vendorOf(path) {
	case nvidia:
		need = append(need, "h264_nvenc")
	case intel:
		need = append(need, "h264_qsv")
	default:
		need = append(need, "libx264")
	}
	switch path {
	case nvidiaFull:
		need = append(need, "scale_cuda")
		if l != ordinary {
			need = append(need, "tonemap_cuda")
		}
		return need
	case intelFull:
		need = append(need, "hwmap", "vpp_qsv")
	default:
		if l == ordinary {
			need = append(need, "bwdif")
		}
	}
	if l != ordinary {
		need = append(need, "tonemapx") // made normal on the processor
	}
	return need
}

// global is what opens the card, and input what has a film decoded on it.
func global(path string) string {
	const direct3D = "-init_hw_device d3d11va=dx11:,vendor_id=0x8086 -init_hw_device qsv=qs@dx11"
	switch path {
	case nvidiaFull:
		return "-init_hw_device cuda=cu:0 -filter_hw_device cu"
	case intelEncode:
		return direct3D
	case intelFull:
		return direct3D + " -filter_hw_device qs"
	}
	return ""
}

func input(path string) string {
	switch path {
	case nvidiaFull:
		return "-hwaccel cuda -hwaccel_output_format cuda -noautorotate -threads 1"
	case intelFull:
		return "-hwaccel d3d11va -hwaccel_device dx11 -hwaccel_output_format d3d11 -noautorotate -threads 2"
	}
	return ""
}

// way is what a run does differently from the words a play would have.
type way struct {
	keys     int    // the number after -g, for NVIDIA; 0 for the usual one
	fast     bool   // the lighter setting
	inMemory bool   // nvidia-full with the picture brought down to memory at the end
	bits     string // other words for how many bits the picture may take
	// fullSpeed is not said to ffmpeg but to Windows (see proc).
	fullSpeed bool
}

// farApart is a distance between key frames longer than any film: with it the
// card has no reason to add one that nobody asked for. twoChunks is the
// processor's distance, and enoughHere one that is longer than every test film,
// for a driver that will not take the large number.
const (
	farApart   = 10000000
	twoChunks  = 146
	enoughHere = 500
)

// encoder is how the converted picture is stored.
func encoder(path string, maxK int, w way) string {
	switch vendorOf(path) {
	case nvidia:
		preset, bits, keys := "p4", w.bits, w.keys
		if w.fast {
			preset = "p1"
		}
		if bits == "" {
			bits = fmt.Sprintf("-cq 23 -maxrate %dk", maxK)
		}
		if keys == 0 {
			keys = farApart
		}
		return fmt.Sprintf("-c:v h264_nvenc -preset %s -tune hq -profile:v high -rc vbr %s -bf 0 -g %d -forced-idr 1 -rc-lookahead 0 -no-scenecut 1 -fps_mode vfr", preset, bits, keys)
	case intel:
		bits := w.bits
		if bits == "" {
			bits = target(maxK)
		}
		return fmt.Sprintf("-c:v h264_qsv -preset veryfast -profile:v high %s -bf 0 -g %d -forced_idr 1 -idr_interval 0 -adaptive_i 0 -adaptive_b 0 -look_ahead 0 -fps_mode vfr", bits, twoChunks)
	}
	bits := w.bits
	if bits == "" {
		bits = fmt.Sprintf("-crf 22 -maxrate %dk -bufsize %dk", maxK, 2*maxK)
	}
	return fmt.Sprintf("-c:v libx264 -preset veryfast %s -profile:v high -bf 0 -sc_threshold 0 -g %d -forced-idr 1 -fps_mode vfr", bits, twoChunks)
}

// target has an encoder aim at a number of bits: three fifths of the most it may
// take.
func target(maxK int) string {
	return fmt.Sprintf("-b:v %dk -maxrate %dk -bufsize %dk", maxK*3/5, maxK, 2*maxK)
}

// clock writes a time the way it is given to ffmpeg: seconds with three
// decimals.
func clock(ms int64) string {
	sign := ""
	if ms < 0 {
		sign, ms = "-", -ms
	}
	return fmt.Sprintf("%s%d.%03d", sign, ms/1000, ms%1000)
}

// wholeFilm stands for "no cut" where picture wants to know where a run begins.
const wholeFilm = -1

// trimMs is how long before its chunk the picture of a jump starts: three
// frames, which a play throws away again (it needs them for the sound around
// the cut). The test has no sound and keeps them, because its words are to be
// the ones a play has.
const trimMs = max(100, 3000*rateDen/rateNum)

// picture is what is done to every frame between decoding and encoding: one
// string without spaces. from is the first frame a jump lets through, on the
// film's own clock, or wholeFilm.
//
// The card's rows are the processor's, step for step (the table in 1.3).
func picture(path string, f *film, from int64, w way) string {
	const (
		whole      = "bwdif=mode=send_frame:parity=auto:deint=interlaced"
		noHDRNotes = "sidedata=mode=delete:type=MASTERING_DISPLAY_METADATA,sidedata=mode=delete:type=CONTENT_LIGHT_LEVEL"
		noNotes    = "sidedata=mode=delete"
	)
	// First every frame is told what the film's colours are, whatever it says of
	// itself: the steps that change colours go by that. Which frames there are
	// comes next, on every path. All this hands frames on without looking inside,
	// so it works on a card's frames too.
	steps := []string{f.light.colours()}
	add := func(s ...string) { steps = append(steps, s...) }
	counting := "fps=" + rate + ":start_time=" + clock(f.anchor)
	if from != wholeFilm {
		counting += ",trim=start=" + clock(from)
	}
	// curve is how HDR is brought into the range of an ordinary screen.
	curve := "tonemap=mobius:desat=0:peak=1000"
	if f.light == hlg {
		curve = "tonemap=reinhard:param=0.7:desat=0:peak=40"
	}
	curve += ":t=bt709:m=bt709:p=bt709:r=tv:apply_dovi=0"
	notes := noHDRNotes
	if f.light != ordinary {
		notes = noNotes
	}

	switch path {
	case nvidiaFull:
		size := fmt.Sprintf("scale_cuda=w=%d:h=%d:interp_algo=bicubic", f.w, f.h)
		if f.light == ordinary {
			add(counting, size+":format=yuv420p")
		} else {
			// Without the last two words the card's filter picks a newer method,
			// which gives other colours than the processor's.
			add(counting, size, "tonemap_cuda="+curve+":tonemap_mode=max:tradeoff=disabled:format=yuv420p")
		}
		if w.inMemory {
			add("hwdownload", "format=yuv420p", notes, "setsar=1", "format=yuv420p", inBT709)
		} else {
			add(notes, "setsar=1", inBT709)
		}
	case intelFull:
		size := fmt.Sprintf("vpp_qsv=w=%d:h=%d", f.w, f.h)
		add(counting, "hwmap=derive_device=qsv")
		if f.light == ordinary {
			add(size+":format=nv12:passthrough=0", notes, "setsar=1", inBT709)
		} else {
			add(size+":passthrough=0", "hwdownload", "format=p010le", "tonemapx="+curve+":format=nv12", notes, "setsar=1", "format=nv12", inBT709)
		}
	default:
		format := "yuv420p"
		if path == intelEncode {
			format = "nv12" // the only one Intel's encoder takes
		}
		// In memory a frame of another size is made as large as the others before
		// anything else. A recording may have some, where one programme ends and
		// the next begins; those of the test films all pass untouched.
		add(fmt.Sprintf("scale=%d:%d:flags=bicubic:interl=-1", f.width, f.height))
		if f.light == ordinary {
			add(whole)
		}
		add(counting, fmt.Sprintf("scale=%d:%d:flags=bicubic", f.w, f.h))
		if f.light != ordinary {
			add("format=yuv420p10le", "tonemapx="+curve+":format="+format)
		}
		add(notes, "setsar=1", "format="+format, inBT709)
	}
	return strings.Join(steps, ",")
}

// command puts a command together. A piece that begins with a bracket is one
// word, whatever is in it; every other piece is split at its spaces.
func command(pieces ...string) []string {
	var a []string
	for _, p := range pieces {
		if strings.HasPrefix(p, "[") {
			a = append(a, p)
		} else {
			a = append(a, strings.Fields(p)...)
		}
	}
	return a
}

// head begins every command that converts or compares. The level is written in
// front of each line, which is how the lines worth keeping are found. At the
// talkative level the drivers say what they really did.
func head(talkative bool) string {
	if talkative {
		return "-hide_banner -nostdin -nostats -loglevel level+verbose"
	}
	return "-hide_banner -nostdin -nostats -loglevel level+warning"
}

// ending is the program's own: a film in pieces, each of which can be sent as
// soon as it is there. It also moves every time a second later, away from zero.
const ending = "-sn -dn -map_metadata -1 -map_chapters -1 -copyts -avoid_negative_ts disabled -output_ts_offset 1.000 -max_muxing_queue_size 2048" +
	" -f mp4 -movflags +frag_keyframe+delay_moov+default_base_moof+frag_discont pipe:1"

// outputOffsetMs is that second.
const outputOffsetMs = 1000

// keyFrames asks for a key frame at each of the given whole seconds.
func keyFrames(targets []int64) string {
	if len(targets) == 0 {
		return ""
	}
	at := make([]string, len(targets))
	for i, t := range targets {
		at[i] = strconv.FormatInt(t, 10)
	}
	return "-force_key_frames " + strings.Join(at, ",")
}

// asTheyAre keeps ffmpeg from taking all the steps of picture down and putting
// them up again when a frame says something else of itself than the one before:
// the step that counts frames would then begin again at the start of the film.
// (When a card's frames change their size, ffmpeg does it all the same.)
const asTheyAre = "-reinit_filter:v 0"

// wholeWords converts a film from its beginning to its end.
func wholeWords(path string, f *film, w way) []string {
	return command(head(path != software), global(path), input(path), asTheyAre, "-i", f.file,
		"-filter_complex", "[0:v:0]"+picture(path, f, wholeFilm, w)+"[v]", "-map", "[v]",
		encoder(path, f.maxK, w), keyFrames(f.targets[1:]), ending)
}

// jumpWords converts it from the chunk f.jump on, as the program does when a
// viewer jumps there.
func jumpWords(path string, f *film, w way) []string {
	cut := f.cuts[f.jump]
	return command(head(false), global(path), input(path), "-ss", clock(cut-f.lead-f.clockStart), "-noaccurate_seek", asTheyAre, "-i", f.file,
		"-filter_complex", "[0:v:0]"+picture(path, f, cut-trimMs, w)+"[v]", "-map", "[v]",
		encoder(path, f.maxK, w), keyFrames(f.targets[f.jump:]), ending)
}

// speedWords converts it over and over, for the package to stop. A line comes
// out for every frame, so the speed is seen as it goes, and when nobody reads
// the lines any more ffmpeg ends by itself. (-t is there in case even that
// fails.)
func speedWords(path string, f *film, w way) []string {
	return command(head(false), global(path), input(path), asTheyAre, "-stream_loop -1 -i", f.file,
		"-filter_complex", "[0:v:0]"+picture(path, f, wholeFilm, w)+"[v]", "-map", "[v]",
		encoder(path, f.maxK, w), fmt.Sprintf("-force_key_frames expr:gte(t,n_forced*%d) -an -t 1800 -f framecrc pipe:1", keyEvery))
}

// keyEvery is how many seconds lie between the key frames of a speed run, which
// is what a play has.
const keyEvery = 3

// The opening run: two seconds of a drawn picture through the encoder, with one
// key frame asked for in the middle. It is the first thing any card is given.
const (
	openFrames = 48
	openKey    = 24 // the second key frame, counted from 0
	openMaxK   = 10000
)

// openWords opens a card and has it encode. plain leaves out every word that
// could be at fault.
func openWords(vendor string, w way, plain bool) []string {
	path, format := nvidiaEncode, "yuv420p"
	if vendor == intel {
		path, format = intelEncode, "nv12"
	}
	opens, stores := global(path), encoder(path, openMaxK, w)
	if plain {
		opens, stores = "", "-c:v "+parts(path, ordinary)[0]
	}
	return command(head(true), opens, "-f lavfi -i testsrc2=size=1920x1080:rate="+rate+":duration=2,format="+format,
		stores, "-force_key_frames 1 -an -f framecrc pipe:1")
}

// decodeWords has a card decode a sample and compares what comes out with what
// the processor makes of the same sample. The card's own filter is in the row
// on purpose: if ffmpeg decodes on the processor instead, the run fails.
func decodeWords(vendor string, s sample) []string {
	path, card := nvidiaFull, "scale_cuda=w=320:h=180:interp_algo=bicubic:format=yuv420p,hwdownload,format=yuv420p"
	if vendor == intel {
		path, card = intelFull, "hwmap=derive_device=qsv,vpp_qsv=w=320:h=180:format=nv12:passthrough=0,hwdownload,format=nv12,format=yuv420p"
	}
	return command(head(true), "-copyts", global(path), input(path), "-i", s.file(), "-i", s.file(),
		"-lavfi", "[0:v:0]"+card+"[a];[1:v:0]scale=320:180:flags=bicubic,format=yuv420p[b];[a][b]psnr=stats_file=-", "-an -f null -")
}

// makeWords draws a film and stores it.
func makeWords(source, encode, file string) []string {
	a := command("-hide_banner -nostdin -loglevel error -y -f lavfi -i")
	// (The quotes in the source belong to it, and there are no spaces.)
	return append(append(a, source), command(encode, file)...)
}

// timesWords and packetWords have ffprobe list what is in a file: when each
// frame of a film is shown, and for a converted one also when it is decoded,
// how large it is and whether it is a key frame.
func timesWords(file string) []string {
	return command("-v error -select_streams v:0 -show_entries packet=pts_time -of csv=p=0", file)
}

func packetWords(file string) []string {
	return command("-v error -select_streams v:0 -show_entries packet=pts_time,dts_time,size,flags -of csv=p=0", file)
}

// marksWords has ffprobe say what a converted film says of itself: the file, and
// the picture data of its first frame.
func marksWords(file string) []string {
	const look = "pix_fmt,width,height,sample_aspect_ratio,color_range,color_space,color_transfer,color_primaries"
	return command("-v error -select_streams v:0 -read_intervals %+#1 -show_entries stream=profile,level,has_b_frames,"+look+":frame="+look+" -of json", file)
}

// The comparisons. Each gives a line for every frame that says how far two
// pictures are apart.
//
// What the films say of their colours is overruled in all of them. If two films
// say different things, ffmpeg turns the colours of one into those of the other
// before it compares them, and then the same picture comes out as another one.
// (It did, when one of the two said nothing.) What they say is looked at by
// itself.

// samePictureWords compares a converted film with the processor's.
func samePictureWords(file, with string) []string {
	return command(head(false), "-copyts -i", file, "-i", with,
		"-lavfi", "[0:v:0]"+inBT709+"[a];[1:v:0]"+inBT709+"[b];[a][b]psnr=stats_file=-", "-an -f null -")
}

// stillWords makes one small picture of a moment in two converted films, the
// first on the left. at is on their own clock.
func stillWords(file, with string, at int64) []string {
	one := "trim=start=" + clock(at-20) + ":end=" + clock(at+20) + "," + inBT709 + ",scale=480:270:flags=area"
	return command("-hide_banner -nostdin -loglevel error -copyts -i", file, "-i", with,
		"-lavfi", "[0:v:0]"+one+"[a];[1:v:0]"+one+"[b];[a][b]hstack,scale=out_color_matrix=bt601:out_range=full,format=yuvj420p",
		"-frames:v 1 -an -c:v mjpeg -q:v 8 -f image2pipe pipe:1")
}

// joinWords compares two seconds of both: the last one before the cut that the
// jump begins with, and the first one after it.
func joinWords(file, with string, f *film) []string {
	from, to := joinSpan(f)
	two := "trim=start=" + clock(from) + ":end=" + clock(to) + "," + inBT709
	return command(head(false), "-copyts -i", file, "-i", with,
		"-lavfi", "[0:v:0]"+two+"[a];[1:v:0]"+two+"[b];[a][b]psnr=stats_file=-", "-an -f null -")
}

// joinSpan is those two seconds on the clock of the converted films, which is a
// second ahead of the film's own.
func joinSpan(f *film) (from, to int64) {
	cut := f.cuts[f.jump]
	return cut - 1000 + outputOffsetMs, cut + 1000 + outputOffsetMs
}

// sourceWords compares a converted film with the test film it was made from,
// taken through the processor's steps. This says how much storing it cost,
// which two converted films held against each other do not.
func sourceWords(file string, f *film) []string {
	return command(head(false), "-copyts -i", file, "-i", f.file,
		"-lavfi", "[0:v:0]"+inBT709+"[a];[1:v:0]"+picture(software, f, wholeFilm, way{})+",settb=1/24000,setpts=PTS+24000[b];[a][b]psnr=stats_file=-", "-an -f null -")
}

// What the converter is asked about itself.
var (
	askVersion   = command("-hide_banner -version")
	askHwaccels  = command("-hide_banner -loglevel error -hwaccels")
	askDevices   = command("-hide_banner -loglevel error -init_hw_device list")
	askEncoders  = command("-hide_banner -loglevel error -encoders")
	askFilters   = command("-hide_banner -loglevel error -filters")
	askNvidiaSmi = command("--query-gpu=name,driver_version,memory.total,memory.used,utilization.gpu,pstate,temperature.gpu --format=csv,noheader,nounits")
)
