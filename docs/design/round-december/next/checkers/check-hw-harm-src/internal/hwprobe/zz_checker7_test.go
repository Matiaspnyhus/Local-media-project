package hwprobe

import (
	"strings"
	"testing"
)

// Private texts in every shape they can come in. The names are invented.
func TestZZPrivateTexts(t *testing.T) {
	c := newCleaner([]string{"Ingeborg Tangerås", "ingebo", "GAMMELSTUA-7", "Bjørn-Åge", "Łukasz", "Max", "Иван"})
	t.Logf("looked for: %q, not looked for: %d", c.private, c.unsearchable)
	for _, x := range []string{
		`fork/exec C:\Users\Ingeborg Tangerås\AppData\Local\Local Media\ffmpeg.exe: Access is denied.`,
		`C:\Users\Someone Else\Videos\Holiday in Rome.mkv: No such file or directory`,
		`Error opening input file C:/Users/Someone Else/Videos/Holiday in Rome.mkv.`,
		`Error opening input file file:C:/Users/Someone Else/Videos/Holiday in Rome.mkv.`,
		`Failed loading "D:\Family photos\2019\Aunt Petra.jpg"`,
		`cannot open \\NAS-OF-PETRA\films\x.mkv`,
		`cannot open //nas-of-petra/films/x.mkv`,
		`cannot open \\?\C:\Users\Someone Else\x`,
		`cannot open \\.\pipe\petra-pipe`,
		`cannot open \Device\HarddiskVolume3\Users\Petra Someone\x.dll`,
		`cannot open \Users\Petra Someone\x`,
		`cannot open Users\Petra Someone\x`,
		`cannot open C:\Users\INGEBO~1\AppData\Local\Temp\x.tmp`,
		`cannot open INGEBO~1`,
		`cannot open %USERPROFILE%\x`,
		`/home/petra/films/x.mkv`,
		`/home/petra`,
		`~petra/films/x`,
		`connect to 192.168.1.23:8200 failed`,
		`connect to fe80::1c2b:3d4e:5f60:7a8b failed`,
		`connect to 2001:db8:85a3:8d3:1319:8a2e:370:7348 failed`,
		`adapter 3C-52-82-AA-BB-CC`,
		`adapter 3c:52:82:aa:bb:cc`,
		`GPU-5d3f2c1a-9b8e-4c7d-a6f5-0123456789ab`,
		`serial 1424720012345`,
		`mail petra@example.com`,
		`http://petra.example.com/x`,
		`the PC GAMMELSTUA-7 says no`,
		`the PC GAMMELSTUA7 says no`,
		`the PC gammelstua.local says no`,
		`by Ingeborg`,
		`by INGEBORG TANGERÅS`,
		`by Ingeborg_Tangerås`,
		`by Tangeras`,
		"by Tanger\xe5s",      // Windows' western letters
		"by Tanger\x86s",      // the letters of the black window
		`by Lukasz`,           // as Windows writes it where it has no such letter
		`by ?ukasz`,
		"by \xc8\xe2\xe0\xed", // Windows' Russian letters
		`by Max`,
	} {
		s, ok := c.line([]byte(x))
		if !ok {
			s = "(the line is removed)"
		}
		t.Logf("%-95q -> %s", x, s)
	}
}

// And what a driver says, on PCs with names that people give to PCs.
func TestZZDriverWords(t *testing.T) {
	lines := []string{
		`[h264_nvenc @ 000001f2ab3c4d50] [verbose] Loaded Nvenc version 12.1`,
		`[h264_nvenc @ 000001f2ab3c4d50] [verbose] 1 CUDA capable devices found`,
		`[h264_nvenc @ 000001f2ab3c4d50] [verbose] [ GPU #0 - < NVIDIA GeForce RTX 3060 Laptop GPU > has Compute SM 8.6 ]`,
		`[h264_nvenc @ 000001f2ab3c4d50] [verbose] supports NVENC`,
		`[h264_nvenc @ 000001f2ab3c4d50] [error] OpenEncodeSessionEx failed: out of memory (10): (no details)`,
		`[h264_nvenc @ 000001f2ab3c4d50] [error] InitializeEncoder failed: invalid param (8): Invalid Level.`,
		`[h264_nvenc @ 000001f2ab3c4d50] [error] Driver does not support the required nvenc API version. Required: 13.0 Found: 12.1`,
		`[h264_nvenc @ 000001f2ab3c4d50] [error] The minimum required Nvidia driver for nvenc is 570.0 or newer`,
		`[AVHWDeviceContext @ 000001f2ab3c4d50] [error] cu->cuInit(0) failed -> CUDA_ERROR_NO_DEVICE: no CUDA-capable device is detected`,
		`[h264_qsv @ 000001f2ab3c4d50] [error] Error initializing the encoder: invalid video parameters (-15)`,
		`[h264_qsv @ 000001f2ab3c4d50] [error] Error during encoding: device failed (-17)`,
		`[AVHWDeviceContext @ 000001f2ab3c4d50] [verbose] Using device 8086:46a6 (Intel(R) Iris(R) Xe Graphics).`,
		`[AVHWDeviceContext @ 000001f2ab3c4d50] [verbose] Initialize MFX session: API version is 2.9, implementation version is 2.9`,
		`[hevc @ 000001f2ab3c4d50] [error] Failed setup for format cuda: hwaccel initialisation returned error.`,
		`[hevc @ 000001f2ab3c4d50] [error] Hardware is lacking required capabilities`,
		`[error] Error while opening encoder - maybe incorrect parameters such as bit_rate, rate, width or height.`,
	}
	for _, pc := range []string{"DESKTOP-7Q2MF4K", "LAPTOP-9ABCDE12", "OMEN-15", "MSI-17", "RTX-3060", "ROG-STRIX", "LEGION-5-PRO", "PC-10", "WIN-11", "NITRO-5", "GAMING-PC", "HOME-SERVER", "MEDIA-PC", "ERROR-404", "Device", "Required", "Found", "HP-OMEN-16", "Dell-XPS-15-9520", "Rate", "MEMORY", "Failed", "NoName", "Studio-12", "PC-2023", "ASUS-TUF-F15"} {
		c := newCleaner([]string{pc})
		var gone []string
		for _, l := range lines {
			if _, ok := c.line([]byte(l)); !ok {
				_, l, _ = strings.Cut(l, "] ")
				gone = append(gone, l)
			}
		}
		name := c.name("NVIDIA GeForce RTX 3060 Laptop GPU")
		cpu := c.name("12th Gen Intel(R) Core(TM) i7-12700H")
		t.Logf("%-18s looks for %-22q loses %d of %d lines; the card's name becomes %q, the processor's %q", pc, c.private, len(gone), len(lines), name, cpu)
		for _, g := range gone {
			t.Logf("        lost: %s", g)
		}
	}
}
