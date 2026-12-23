package hwprobe

import (
	"strings"
	"testing"
)

func said(text string) (lines [][]byte) {
	for _, l := range strings.Split(text, "\n") {
		lines = append(lines, []byte(l))
	}
	return lines
}

// What the converter says when something is wrong. The first group was said
// here, by the converter that ships or by the older one. The second is put
// together from the source of the one that ships, which nobody here can make say
// it: it takes a card.
func TestClassOf(t *testing.T) {
	for _, c := range []struct{ want, said string }{
		{noDriver, "[h264_nvenc @ 0x1] [error] Cannot load libcuda.so.1\n[vost#0:0/h264_nvenc @ 0x1] [enc:h264_nvenc @ 0x1] [error] Error while opening encoder - maybe incorrect parameters such as bit_rate, rate, width or height."},
		{noDriver, "[AVHWDeviceContext @ 0x1] [error] Cannot load libcuda.so.1\n[AVHWDeviceContext @ 0x1] [error] Could not dynamically load CUDA\n[error] Device creation failed: -1.\n[error] Failed to set value 'cuda=cu:0' for option 'init_hw_device': Operation not permitted\n[error] Error parsing global options: Operation not permitted"},
		{didNotOpen, "[h264_qsv @ 0x1] [error] Error creating a MFX session: -9.\n[h264_qsv @ 0x1] [error] Error initializing a MFX session: unsupported (-3)"},
		{didNotOpen, "[error] Device creation failed: -12.\n[error] Failed to set value 'd3d11va=dx11:,vendor_id=0x8086' for option 'init_hw_device': Cannot allocate memory"},
		{thisFilm, "[graph] [error] Impossible to convert between the formats supported by the filter 'Parsed_fps_0' and the filter 'auto_scale_0'\n[error] Error reinitializing filters!"},
		{thisFilm, "[Parsed_hwmap_1 @ 0x1] [error] Mapping requires a hardware context to be provided, either on input or with derive_device."},
		{ourWords, "[error] Unrecognized option 'rc-lookahed'.\n[fatal] Error splitting the argument list: Option not found"},
		{ourWords, "[warning] Codec AVOption forced-idr (If forcing keyframes, force them as IDR frames.) has not been used for any stream."},

		{busyCard, "[h264_nvenc] [error] OpenEncodeSessionEx failed: out of memory (10): (no details)\n[h264_nvenc] [fatal] No capable devices found"},
		{busyCard, "[h264_cuvid] [error] cuvidCreateDecoder failed -> CUDA_ERROR_OUT_OF_MEMORY: out of memory\n[h264] [error] Failed setup for format cuda: hwaccel initialisation returned error.\n[error] Impossible to convert between the formats"},
		{busyCard, "[h264_nvenc] [error] EncodePicture failed!: out of memory (10): \n[vost#0:0/h264_nvenc] [error] Error submitting video frame to the encoder"},
		{busyCard, "[h264_nvenc] [error] CreateBitstreamBuffer failed: out of memory (10): "},
		{busyCard, "[h264_nvenc] [error] InitializeEncoder failed: encoder busy (18): "},
		{badState, "[h264_nvenc] [error] Failed locking bitstream buffer: generic error (20): "},
		{busyCard, "[h264_nvenc] [error] Failed locking bitstream buffer: lock busy (13): "},
		{refused, "[h264_nvenc] [error] SetIOCudaStreams failed: invalid call (9): "},
		{refused, "[h264_nvenc] [error] Cannot get the preset configuration: invalid ptr (6): "},
		{refused, "[h264_nvenc] [error] Failed to create nvenc instance: invalid ptr (6): "},
		{refused, "[h264_nvenc] [error] Failed to query nvenc max version: invalid ptr (6): "},
		{refused, "[h264_nvenc] [error] EncodePicture failed!: invalid param (8): "},
		{refused, "[h264_nvenc] [error] EncodePicture failed!: unsupported param (12): "},
		{refused, "[h264_nvenc] [error] Failed unlocking input buffer!: invalid version (15): "},
		{refused, "[h264_nvenc] [error] Failed locking bitstream buffer: unimplemented (22): "},
		{unknownClass, "[h264_nvenc] [error] EncodePicture failed!: resource not mapped (25): "},
		{refused, "[h264_nvenc] [fatal] Provided device doesn't support required NVENC features"},
		{refused, "[h264_nvenc] [error] InitializeEncoder failed: invalid param (8): Invalid Level."},
		{driverTooOld, "[h264_nvenc] [error] Driver does not support the required nvenc API version. Required: 13.0 Found: 11.0\n[h264_nvenc] [error] The minimum required Nvidia driver for nvenc is 522.25 or newer"},
		{noDevice, "[h264_nvenc] [error] dl_fn->cuda_dl->cuInit(0) failed -> CUDA_ERROR_NO_DEVICE: no CUDA-capable device is detected"},
		{noDevice, "[AVHWDeviceContext] [error] Failed to find d3d11va adapter by vendor id 0x8086\n[error] Device creation failed: -1313558101."},
		{badState, "[AVHWFramesContext] [error] cuMemcpy2DAsync failed -> CUDA_ERROR_LAUNCH_FAILED: launch failed"},
		{badState, "[h264_qsv] [error] Error during encoding: device failed (-17)"},
		{diskFull, "[out#0/matroska] [error] Error writing trailer: No space left on device"},
		{unknownClass, "[error] something nobody has seen"},
		{unknownClass, ""},
	} {
		if got := classOf(endedFailed, said(c.said)); got != c.want {
			t.Errorf("%s, not %s: %s", got, c.want, c.said)
		}
	}
	// Every word gives the class it stands under, unless an earlier one is part
	// of it: the order is what makes "busy" and "refused" different.
	for i, f := range failures {
	words:
		for _, w := range f.words {
			for _, earlier := range failures[:i] {
				for _, e := range earlier.words {
					if strings.Contains(w, e) {
						t.Errorf("%q can never be found: %q comes before it", w, e)
						continue words
					}
				}
			}
			if got := classOf(endedFailed, said("something "+w+" something")); got != f.class {
				t.Errorf("%q gives %s, not %s", w, got, f.class)
			}
		}
	}
	// A run that ended well has no class, with one exception: an option that
	// went nowhere is a fault of the test.
	if got := classOf(endedOK, said("[error] Error creating a MFX session: -9.")); got != "" {
		t.Errorf("a run that ended well is called %s", got)
	}
	if got := classOf(endedOK, said("Codec AVOption x has not been used for any stream.")); got != ourWords {
		t.Errorf("an option that went nowhere is called %q", got)
	}
	// One that hung may still have said why.
	if got := classOf(noOutput, said("CUDA_ERROR_UNKNOWN")); got != badState {
		t.Errorf("a run that hung after an error is called %q", got)
	}
	for _, how := range []string{noOutput, timeLimit, wasStuck, tooMuch, wasCancelled, notStarted} {
		if got := classOf(how, said("nothing to go by")); got != "" {
			t.Errorf("a run that ended as %q is called %s", how, got)
		}
	}
}

func TestNeededDriver(t *testing.T) {
	for line, want := range map[string]string{
		"[h264_nvenc] [error] The minimum required Nvidia driver for nvenc is 522.25 or newer":           "522.25",
		"[h264_nvenc] [error] The minimum required Nvidia driver for nvenc is (unknown) 522.25 or newer": "",
	} {
		m := neededDriver.FindStringSubmatch(line)
		if want == "" && m != nil || want != "" && (m == nil || m[1] != want) {
			t.Errorf("%q: %q", line, m)
		}
	}
}
