package hwprobe

// Written by the independent checker, in a copy of its own. Not part of the branch.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

const goodTags = "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"

// lastTags changes the last setparams, which is what the file says of itself.
func lastTags(to string) func([]string) []string {
	return inPicture(func(p string) string {
		i := strings.LastIndex(p, goodTags)
		if i < 0 {
			panic("no tags at the end: " + p)
		}
		return p[:i] + to + p[i+len(goodTags):]
	})
}

func after(what string) func([]string) []string {
	return inPicture(func(p string) string { return p + "," + what })
}

func onlyJump(f func([]string) []string) func([]string) []string {
	return func(a []string) []string {
		if !slices.Contains(a, "-ss") {
			return a
		}
		return f(a)
	}
}

func onlyWhole(f func([]string) []string) func([]string) []string {
	return func(a []string) []string {
		if slices.Contains(a, "-ss") {
			return a
		}
		return f(a)
	}
}

func addBefore(word string, more ...string) func([]string) []string {
	return func(a []string) []string { return slices.Insert(slices.Clone(a), slices.Index(a, word), more...) }
}

func init() {
	for name, f := range map[string]func([]string) []string{
		"T1 says HDR (primaries, curve)":    lastTags("setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt709:range=tv"),
		"T2 says HDR (all three)":           lastTags("setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv"),
		"T3 says nothing of its colours":    lastTags("setparams=color_primaries=unknown:color_trc=unknown:colorspace=unknown:range=unknown"),
		"T4 says full range":                lastTags("setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=pc"),
		"T5 wrong shape (4:3 dots)":         after("setsar=4/3"),
		"T6 says level 6.2":                 addBefore("-fps_mode", "-level", "6.2"),
		"T7 ten bits, High 10":              func(a []string) []string { return setting("-profile:v", "high10")(after("format=yuv420p10le")(a)) },
		"P1 one frame missing (nr 100)":     after("select='not(eq(n,100))'"),
		"P2 one frame shown twice (nr 101)": after("select='not(eq(n,101))',fps=24000/1001:start_time=0"),
		"P3 stands still from frame 150 on": after("select='lt(n,150)',tpad=stop_mode=clone:stop=90"),
		"P4 the last four frames missing":   after("trim=end=9.85"),
		"P5 the first frame missing":        after("select='gt(n,0)'"),
		"P6 only the jump is a frame late":  onlyJump(inPicture(func(p string) string { return strings.Replace(p, "fps=", "setpts=PTS+1001/24000/TB,fps=", 1) })),
		"P7 colour half a dot to the side":  after("scale=in_h_chr_pos=0:out_h_chr_pos=128:flags=bicubic+accurate_rnd"),
		"P8 colours the older way (601)":    after("scale=in_color_matrix=bt709:out_color_matrix=bt601,format=yuv420p"),
		"P9 brighter by 2 in 100":           after("lutyuv=y=val*1.02"),
		"P10 a dark picture (0.9)":          after("lutyuv=y=16+(val-16)*0.9"),
		"P11 two rows at the bottom green":  after("drawbox=y=ih-2:h=2:color=green:t=fill"),
		"P12 grey, no colour at all":        after("lutyuv=u=128:v=128"),
		"P14 colour strength 90 %":          after("lutyuv=u=128+(val-128)*0.9:v=128+(val-128)*0.9"),
		"P15 colour strength 110 %":         after("lutyuv=u=128+(val-128)*1.1:v=128+(val-128)*1.1"),
		"P16 a green cast (4 of 255)":       after("lutyuv=u=val-4:v=val-4"),
		"P17 a rougher curve (gamma 1.1)":   after("eq=gamma=1.1,format=yuv420p"),
		"P13 pale colours (0.8)":            after("lutyuv=u=128+(val-128)*0.8:v=128+(val-128)*0.8"),
		"K1 key frame not standing alone": func(a []string) []string {
			return addBefore("-fps_mode", "-x264-params", "intra-refresh=1:keyint=48")(setting("-forced-idr", "0")(a))
		},
		"K2 key frames a frame late": func(a []string) []string {
			i := slices.Index(a, "-force_key_frames")
			if i < 0 {
				return a
			}
			b := slices.Clone(a)
			var l []string
			for _, x := range strings.Split(b[i+1], ",") {
				l = append(l, x+".020")
			}
			b[i+1] = strings.Join(l, ",")
			return b
		},
		"B1 broken bytes now and then":    addBefore("-fps_mode", "-bsf:v", "noise=amount=60000"),
		"B2 half the pictures lost bytes": addBefore("-fps_mode", "-bsf:v", "noise=drop=0:amount=2000"),
	} {
		mistakes[name] = f
	}
	mistakes["C1 fine, but a quarter of the bits"] = setting("-crf", "34")
}

type extra struct{ name, path, film string }

func TestZZExtraMistakes(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	list := []extra{
		{"T1 says HDR (primaries, curve)", nvidiaFull, "hdr"},
		{"T2 says HDR (all three)", nvidiaFull, "hdr"},
		{"T3 says nothing of its colours", nvidiaFull, "hdr"},
		{"T1 says HDR (primaries, curve)", nvidiaFull, "sdr"},
		{"T4 says full range", nvidiaFull, "sdr"},
		{"T5 wrong shape (4:3 dots)", nvidiaFull, "sdr"},
		{"T6 says level 6.2", nvidiaFull, "sdr"},
		{"T7 ten bits, High 10", nvidiaFull, "sdr"},
		{"P1 one frame missing (nr 100)", nvidiaFull, "sdr"},
		{"P2 one frame shown twice (nr 101)", nvidiaFull, "sdr"},
		{"P3 stands still from frame 150 on", nvidiaFull, "sdr"},
		{"P4 the last four frames missing", nvidiaFull, "sdr"},
		{"P5 the first frame missing", nvidiaFull, "sdr"},
		{"P6 only the jump is a frame late", nvidiaFull, "sdr"},
		{"P7 colour half a dot to the side", nvidiaFull, "sdr"},
		{"P8 colours the older way (601)", nvidiaFull, "sdr"},
		{"P9 brighter by 2 in 100", nvidiaFull, "sdr"},
		{"P10 a dark picture (0.9)", nvidiaFull, "sdr"},
		{"P11 two rows at the bottom green", nvidiaFull, "sdr"},
		{"P12 grey, no colour at all", nvidiaFull, "sdr"},
		{"P13 pale colours (0.8)", nvidiaFull, "sdr"},
		{"P12 grey, no colour at all", nvidiaFull, "hdr"},
		{"P13 pale colours (0.8)", nvidiaFull, "hdr"},
		{"P8 colours the older way (601)", nvidiaFull, "hdr"},
		{"P9 brighter by 2 in 100", nvidiaFull, "hdr"},
		{"P14 colour strength 90 %", nvidiaFull, "sdr"},
		{"P14 colour strength 90 %", nvidiaFull, "hdr"},
		{"P15 colour strength 110 %", nvidiaFull, "sdr"},
		{"P16 a green cast (4 of 255)", nvidiaFull, "sdr"},
		{"P16 a green cast (4 of 255)", nvidiaFull, "hdr"},
		{"P17 a rougher curve (gamma 1.1)", nvidiaFull, "sdr"},
		{"wide colours left as they are", nvidiaFull, "hdr"},
		{"HDR not made normal", nvidiaFull, "hdr"},
		{"K1 key frame not standing alone", nvidiaFull, "sdr"},
		{"K2 key frames a frame late", nvidiaFull, "sdr"},
		{"B1 broken bytes now and then", nvidiaFull, "sdr"},
		{"B2 half the pictures lost bytes", nvidiaFull, "sdr"},
		{"C1 fine, but a quarter of the bits", nvidiaFull, "sdr"},
	}
	if only := os.Getenv("ZZ_ONLY"); only != "" {
		list = slices.DeleteFunc(list, func(x extra) bool {
			return !slices.ContainsFunc(strings.Split(only, ","), func(p string) bool { return strings.HasPrefix(x.name, p+" ") })
		})
	}
	twin := func(faults map[string]string) string {
		return standIn{How: "twin", Real: ffmpeg, Faults: faults}.use(t)
	}
	look := func(r *Report, m extra) {
		g := readingOf(r)
		words := slices.DeleteFunc(g.against(m.path, m.film), func(w string) bool { return w == notMade })
		if b := g.broken(m.film); len(b) > 0 {
			t.Logf("the processor's own has against it %q", b)
		}
		var fig []string
		base := m.path + "/" + m.film + "/"
		for _, kind := range []string{"whole", "jump"} {
			e := g.runs[base+kind]
			if e == nil {
				continue
			}
			s := fmt.Sprintf("%s: %s %s frames %d keys %v missing %v extra %v", kind, e.Ended, e.Class, e.Frames, e.KeysMs, e.MissingMs, e.ExtraMs)
			for _, with := range []string{"picture", "join"} {
				if x := g.like[base+kind+":"+with]; x != nil {
					s += fmt.Sprintf("; %s %s %d/%d avg %.1f worst %.1f (y %.1f u %.1f v %.1f)", with, x.Ended, x.Frames, x.Wanted, x.Average, x.Lowest, x.Y, x.U, x.V)
				}
			}
			fig = append(fig, s)
		}
		if os.Getenv("ZZ_JSON") != "" {
			for _, id := range []string{software + "/" + m.film + "/whole", base + "whole", base + "jump"} {
				j, _ := json.Marshal(g.runs[id])
				t.Logf("ENTRY %s", j)
			}
		}
		t.Logf("RESULT %-38s %-11s %s  against it: %q\n      %s", m.name, m.path, m.film, words, strings.Join(fig, "\n      "))
	}
	b := twinBench()
	b.order = func(films map[string]*film) []step {
		sdr, hdr := films["sdr"], films["hdr"]
		var tasks []task
		need := map[string]bool{}
		for _, m := range list {
			need[m.film] = true
		}
		if need["sdr"] {
			tasks = append(tasks, slices.Concat(filmTask(sdr), group(software, sdr))...)
		}
		if need["hdr"] {
			tasks = append(tasks, slices.Concat(filmTask(hdr), group(software, hdr))...)
		}
		for _, m := range list {
			f := films[m.film]
			tasks = append(tasks, task{do: func(x *test) {
				x.r.Comparisons = slices.DeleteFunc(x.r.Comparisons, func(c *Comparison) bool { return strings.HasPrefix(c.ID, m.path+"/") })
				x.r.Runs = slices.DeleteFunc(x.r.Runs, func(e *Entry) bool { return strings.HasPrefix(e.ID, m.path+"/") })
				x.failing = map[string]int{}
				x.cards[nvidia].why, x.cards[intel].why = "", ""
				twin(map[string]string{m.path: m.name})
			}})
			tasks = append(tasks, group(m.path, f)...)
			tasks = append(tasks, task{do: func(x *test) { look(x.r, m) }})
		}
		return []step{{stageNvidiaCloser, tasks}}
	}
	o := options(t, twin(nil), ffprobe)
	r, err := runTest(context.Background(), o, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ended as %s after %d ms", r.State, r.TookMs)
}
