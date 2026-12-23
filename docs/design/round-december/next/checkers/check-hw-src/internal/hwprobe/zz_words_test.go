package hwprobe

import "testing"

func TestZZNvencLines(t *testing.T) {
	for _, l := range []string{
		"[h264_nvenc] [error] Failed to query nvenc max version: generic error (20): ",
		"[h264_nvenc] [error] Failed to create nvenc instance: invalid version (15): ",
		"[h264_nvenc] [error] Cannot get the preset configuration: unsupported param (12): ",
		"[h264_nvenc] [error] SetIOCudaStreams failed: invalid param (8): ",
		"[h264_nvenc] [error] EncodePicture failed!: invalid param (8): ",
		"[h264_nvenc] [error] EncodePicture failed!: out of memory (10): ",
		"[h264_nvenc] [error] Failed locking bitstream buffer: generic error (20): ",
	} {
		t.Logf("RESULT %-90s %s", l, classOf(endedFailed, [][]byte{[]byte(l)}))
	}
}
