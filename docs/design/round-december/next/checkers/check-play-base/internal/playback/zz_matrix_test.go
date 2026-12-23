package playback

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestZZMatrix(t *testing.T) {
	out, _ := os.Create(os.Getenv("ZZ_OUT"))
	defer out.Close()
	type pic struct {
		codec string
		bits  int
	}
	pics := []pic{{"h264", 8}, {"h264", 10}, {"hevc", 8}, {"hevc", 10}, {"mpeg4", 8}, {"mpeg2video", 8}, {"vp9", 8}, {"av1", 10}}
	sizes := [][2]int{{640, 480}, {720, 576}, {1280, 720}, {1280, 536}, {1920, 800}, {1920, 1080}, {1920, 1088}, {1080, 1920}, {1088, 1920}, {1440, 1080}, {1920, 1200}, {2560, 1440}, {3840, 2160}, {3840, 1600}, {2160, 3840}, {0, 0}}
	caps := map[string]func() *Caps{
		"chrome":        func() *Caps { return &Caps{Containers: map[string]bool{"mp4": true, "matroska": true, "webm": true, "mov": true}, Video: map[string]bool{"h264": true, "h264-10": true, "vp9": true, "av1": true, "dovi5": false}, Audio: map[string]bool{"aac": true, "mp3": true}, HLS: true, PageFullscreen: true} },
		"phone":         func() *Caps { return &Caps{Containers: map[string]bool{"mp4": true, "mov": true}, Video: map[string]bool{"h264": true, "hevc": true, "hevc10": true, "dovi5": true}, Audio: map[string]bool{"aac": true, "ac3": true, "eac3": true}, HLS: true} },
		"tv-no-dovi":    func() *Caps { return &Caps{Containers: map[string]bool{"mp4": true, "matroska": true}, Video: map[string]bool{"h264": true, "hevc": true, "hevc10": true, "hevc-hev1": true, "vp9": true, "av1": true, "dovi5": false}, Audio: map[string]bool{"aac": true, "ac3": true}, HLS: true, PageFullscreen: true} },
		"takes no list": func() *Caps { return &Caps{Containers: map[string]bool{"mp4": true}, Video: map[string]bool{"h264": true, "hevc": true}, Audio: map[string]bool{"aac": true}} },
	}
	limits := map[string]Limits{"no converter": {NoConverter: true}, "converts": {Convert: true}, "converts, busy 1": {Convert: true, Busy: 1}, "converts and tonemaps": {Convert: true, ToneMap: true, DoViTone: true}, "converter lacks": zzLacks()}
	n := 0
	for _, cn := range []string{"chrome", "phone", "tv-no-dovi", "takes no list"} {
		for _, smooth := range []bool{true, false} {
			for _, ln := range []string{"no converter", "converter lacks", "converts", "converts, busy 1", "converts and tonemaps"} {
				for _, p := range pics {
					for _, sz := range sizes {
						for _, hdr := range []string{"sdr", "pq", "dovi5", "dovi8"} {
							for _, cont := range []string{"mp4", "matroska", "mpegts", "avi"} {
								for _, a := range []string{"aac", "ac3", "dts", ""} {
									for _, lower := range []int{0, 4} {
										c := caps[cn]()
										c.Tall = map[string]bool{}
										for k, v := range c.Video {
											c.Tall[k] = v && smooth
										}
										v := Track{Codec: p.codec, BitDepth: p.bits, Width: sz[0], Height: sz[1], FrameRate: 25, Transfer: SDR}
										switch hdr {
										case "pq":
											v.Transfer = PQ
										case "dovi5":
											v.DoVi = 5
										case "dovi8":
											v.DoVi, v.Transfer = 8, PQ
										}
										if hdr != "sdr" && p.bits < 10 {
											continue
										}
										m := Media{Probed: true, Container: cont, Video: []Track{v}}
										if a != "" {
											m.Audio = []Track{{Codec: a, Channels: 6, Default: true}}
										}
										q := DecideFor(m, c, Want{Audio: -1, Subtitle: -1, Lower: lower}, limits[ln])
										n++
										fmt.Fprintf(out, "%s|smooth4k=%v|%s|%s%d %dx%d %s|%s|%s|lower=%d => %s/%s rung=%d h=%d copy=%v pc=%v lost=%s ## %s\n", cn, smooth, ln, p.codec, p.bits, sz[0], sz[1], hdr, cont, a, lower,
											q.Playable, q.Method, q.Video.Rung, q.Video.Height, q.AudioCopy, q.PCCannot, strings.Join(q.Lost, ";"), strings.Join(q.Reasons, " / "))
									}
								}
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d rows", n)
}
