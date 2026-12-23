package hwprobe

import (
	"regexp"
	"strings"
)

// Why a run failed, in one word. The words below are looked for in everything
// the run said, in this order, and the first that is there gives the run its
// class. A failed run without any of them is "unknown".
//
// They explain a failure, they never decide that there was one: that is for the
// exit code, for what came out, and for the checks. The one exception is
// ourWords: an option that ffmpeg did not know what to do with is a fault of
// this package, also in a run that ended well.
//
// The order matters. A card that is full says "OpenEncodeSessionEx failed: out
// of memory" and right after it "No capable devices found".
//
// The Linux words about missing drivers were seen here. All others were read in
// the source of the converter that ships; none has been seen on a real card.
//
// (NVIDIA's encoder says first what was to be done, and then why it was not:
// "EncodePicture failed!: out of memory (10): ...". Any of its steps can fail for
// any of the reasons, so where the reason says enough it alone is looked for.)
const (
	ourWords     = "our-words"
	driverTooOld = "driver-too-old"
	busyCard     = "busy"
	badState     = "bad-state" // the card is in trouble, not the film
	thisFilm     = "this-kind-of-film"
	refused      = "settings-refused"
	noDriver     = "no-driver"
	noDevice     = "no-card"
	didNotOpen   = "did-not-open"
	diskFull     = "disk-full"
	unknownClass = "unknown"
)

type failure struct {
	class string
	words []string
}

var failures = []failure{
	{ourWords, []string{"Unrecognized option", "Option not found", "Error setting option", "Error applying encoder options", "Error applying option",
		"has not been used for any stream", "Unable to parse"}},
	{driverTooOld, []string{"does not support the required nvenc API version", "minimum required Nvidia driver"}},
	{busyCard, []string{": out of memory (", ": encoder busy (", ": lock busy (", "OpenEncodeSessionEx failed: incompatible client key",
		"CUDA_ERROR_OUT_OF_MEMORY"}},
	{badState, []string{"CUDA_ERROR_UNKNOWN", "CUDA_ERROR_LAUNCH_", "CUDA_ERROR_ILLEGAL_ADDRESS", "CUDA_ERROR_SYSTEM_NOT_READY",
		"CUDA_ERROR_CONTEXT_IS_DESTROYED", ": device does not exist (", ": invalid encoder device (", ": generic error (",
		"device lost (-13)", "device failed (-17)", "GPU Hang (-21)", "Failed to execute: 0x", "Failed to begin frame: 0x", "Failed to end frame: 0x"}},
	{thisFilm, []string{"doesn't support hardware accelerated AV1 decoding", "Hardware is lacking required capabilities", "not within range from",
		"exceeds maximum of", "Unsupported bit depth", "Unsupported chroma format", "No decoder device for codec found", "Failed setup for format",
		"Impossible to convert between the formats", "No decoder surfaces left", "Static surface pool size exceeded",
		"Mapping requires a hardware context"}},
	{refused, []string{"doesn't support required NVENC features", "10 bit encode not supported", "InitializeEncoder failed", "OpenEncodeSessionEx failed",
		"SetIOCudaStreams failed", "Cannot get the preset configuration", "Failed to create nvenc instance", "Failed to query nvenc max version",
		": invalid param (", ": unsupported param (", ": invalid version (", ": unimplemented (", " is unsupported", "Error querying encoder params", "Error querying (IOSurf) the encoding parameters", "Error initializing the encoder",
		"Error initializing an encoder"}},
	{noDriver, []string{"Cannot load nvcuda.dll", "Cannot load nvEncodeAPI64.dll", "Cannot load nvcuvid.dll", "Cannot load libcuda.so.1",
		"Cannot load libnvidia-encode.so.1", "Cannot load libnvcuvid.so.1", "Could not dynamically load CUDA", "Failed loading nvcuvid",
		"CUDA_ERROR_SYSTEM_DRIVER_MISMATCH"}},
	{noDevice, []string{"CUDA_ERROR_NO_DEVICE", "No CUDA capable devices found", "No capable devices found",
		"Failed to find d3d11va adapter by vendor id"}},
	{didNotOpen, []string{"Error creating a MFX session", "Error initializing a MFX session", "Error initializing an MFX session",
		"Failed to create Direct3D device", "Failed to load D3D11 library", "CreateDXGIFactory returned error", "Device creation failed"}},
	// Only the runs that make the test films write to the disk themselves.
	{diskFull, []string{"No space left on device"}},
}

// classOf gives a run its class, from how it ended and what it said. A run that
// ran into a limit has one only when it said something that explains it.
func classOf(how string, said [][]byte) string {
	switch how {
	case wasCancelled, notStarted:
		return ""
	}
	for _, f := range failures {
		for _, w := range f.words {
			for _, line := range said {
				if strings.Contains(string(line), w) {
					return f.class
				}
			}
		}
		if how == endedOK {
			return "" // only ourWords counts then, which is the first
		}
	}
	if how == endedFailed {
		return unknownClass
	}
	return ""
}

// neededDriver is ffmpeg's own line about the driver it needs, as far as it says
// which.
var neededDriver = regexp.MustCompile(`minimum required Nvidia driver for nvenc is ([0-9][0-9.]*)`)
