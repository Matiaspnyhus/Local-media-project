package hwprobe

import (
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func box(name, content string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(content)))
	return append(append(b, name...), content...)
}

// A film comes in through a pipe, in pieces that have nothing to do with where
// its boxes begin.
func TestArriving(t *testing.T) {
	header := string(box("ftyp", "isom")) + string(box("moov", "sizes and so on"))
	large := binary.BigEndian.AppendUint32(nil, 1) // a box whose length did not fit
	large = append(large, "mdat"...)
	large = binary.BigEndian.AppendUint64(large, 16+5)
	large = append(large, "large"...)
	one := string(box("moof", "a")) + string(box("mdat", "first"))
	two := string(box("moof", "bb")) + string(large)
	open := string(box("moof", "c"))
	last := string([]byte{0, 0, 0, 0}) + "mdat" + "to the end"
	film := header + one + string(box("free", "")) + two + open + last

	for _, step := range []int{1, 3, 7, 1000} {
		a := newArriving()
		for i := 0; i < len(film); i += step {
			a.add(time.Duration(i), []byte(film[i:min(i+step, len(film))]))
		}
		a.finish(time.Hour)
		if a.header != len(header) || a.broken {
			t.Fatalf("in pieces of %d: the header is %d bytes, broken %v", step, a.header, a.broken)
		}
		var got []string
		for _, p := range a.parts {
			got = append(got, film[p.from:p.to])
		}
		if want := []string{one, two, open + last}; !reflect.DeepEqual(got, want) {
			t.Errorf("in pieces of %d: %q", step, got)
		}
		if step == 1 && a.parts[0].at != time.Duration(len(header)+len(one)-1) {
			t.Errorf("the first chunk was whole at %d", a.parts[0].at)
		}
		if a.parts[2].at != time.Hour {
			t.Error("a last box without a length is whole when the run is over")
		}
	}

	// What is no film at all does no harm.
	for _, b := range []string{"", "x", "\x00\x00\x00\x05moovx", "\x00\x00\x00\x01moov\x00\x00\x00\x00\x00\x00\x00\x03", strings.Repeat("no film", 100)} {
		a := newArriving()
		a.add(0, []byte(b))
		a.finish(0)
		if len(a.parts) != 0 || a.headerSum() != "" {
			t.Errorf("%q was taken for a film", b)
		}
	}
}

func TestLines(t *testing.T) {
	var l liner
	var got []string
	for _, piece := range []string{"on", "e\r", "\ntwo\n\nth", "ree"} {
		l.add([]byte(piece), func(s string) { got = append(got, s) })
	}
	if want := []string{"one", "two", ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}

	for line, want := range map[string]struct {
		at      int64
		key, ok bool
	}{
		// As ffmpeg 8.1.3 and 6.1.1 write them.
		"0,          0,          0,        1,     3782, 0x9cad76d4":                                   {0, true, true},
		"0,         24,         24,        1,     3731, 0x1ef83d17, F=0x0":                            {24, false, true},
		"0,         24,         24,        1,     3731, 0x1ef83d17, F=0x1, S=1, [CPB properties], 24": {24, true, true},
		"#tb 0: 1001/24000": {}, "": {}, "0, 1": {}, "0, x, y, 1, 5, 0x0": {},
	} {
		if at, key, ok := frameLine(line); at != want.at || key != want.key || ok != want.ok {
			t.Errorf("%q: %d %v %v", line, at, key, ok)
		}
	}
}

func TestWhatFfprobeLists(t *testing.T) {
	want := []packet{{"1.000000", "1.000000", 0, 7892, true}, {"1.041708", "1.041708", 42, 310, false}}
	for name, out := range map[string]string{
		"as it is":             "1.000000,1.000000,7892,K__\n1.041708,1.041708,310,___\n",
		"on Windows":           "1.000000,1.000000,7892,K__\r\n1.041708,1.041708,310,___\r\n",
		"by an older version":  "1.000000,1.000000,7892,K_,\n1.041708,1.041708,310,__,\n",
		"with an empty line":   "1.000000,1.000000,7892,K__\n\n1.041708,1.041708,310,___\n\n",
		"without the last end": "1.000000,1.000000,7892,K__\n1.041708,1.041708,310,___",
	} {
		if got, ok := readPackets([]byte(out)); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v", name, got, ok)
		}
	}
	for _, out := range []string{"", "N/A,1.000000,7892,K__\n", "1.000000,1.000000\n", "1.0,1.0,many,K__\n"} {
		if got, ok := readPackets([]byte(out)); ok {
			t.Errorf("%q was read as %v", out, got)
		}
	}
	if got, ok := readTimes([]byte("1.483000,\r\n1.525000\n\n1.566000,\n")); !ok || !reflect.DeepEqual(got, []int64{1483, 1525, 1566}) {
		t.Errorf("%v %v", got, ok)
	}
	if _, ok := readTimes([]byte("N/A\n")); ok {
		t.Error("a film without times was read")
	}
}

func TestLikenessLine(t *testing.T) {
	line := "n:3 mse_avg:0.52 mse_y:0.63 mse_u:0.31 mse_v:0.32 psnr_avg:50.95 psnr_y:50.10 psnr_u:53.21 psnr_v:inf \r"
	if l, ok := likenessLine(line); !ok || l != (likeness{50.95, 50.10, 53.21, 100}) {
		t.Errorf("%v %v", l, ok)
	}
	for _, line := range []string{"", "[Parsed_psnr_0] PSNR y:50.1 average:50.9", "n:3 psnr_avg:nan psnr_y:1", "n:3 psnr_avg:-nan(ind)", "n:3 psnr_y:50.10"} {
		if l, ok := likenessLine(line); ok {
			t.Errorf("%q was read as %v", line, l)
		}
	}
	average, _, _, _, lowest, at := summary([]likeness{{all: 40}, {all: 30.5}, {all: 100}})
	if average != 56.83 || lowest != 30.5 || at != 1 {
		t.Errorf("average %v, lowest %v at %d", average, lowest, at)
	}
	if average, _, _, _, lowest, _ := summary(nil); average != 0 || lowest != 0 {
		t.Error("a comparison without a frame came to something")
	}
}

// list makes a converted film's frames: one for each number, on the film's
// clock.
func list(from, to int64, keys ...int64) (all []packet) {
	for n := from; n < to; n++ {
		at := fmt.Sprintf("%.6f", float64(n)*rateDen/rateNum+1)
		p := packet{pts: at, dts: at, ms: filmMs(n), size: 5000}
		for _, k := range keys {
			p.key = p.key || k == n
		}
		all = append(all, p)
	}
	return all
}

func TestKeyFrameCheck(t *testing.T) {
	f := usualFilms()["sdr"] // cuts at frames 0, 72, 144 and 216; the jump is to the third
	yes, no := true, false
	for _, c := range []struct {
		name                 string
		jump                 bool
		all                  []packet
		keys, missing, extra []int64
		lead                 *bool
	}{
		{"as it should be", false, list(0, 240, 0, 72, 144, 216), []int64{0, 3003, 6006, 9009}, nil, nil, nil},
		{"one missing", false, list(0, 240, 0, 72, 216), []int64{0, 3003, 9009}, []int64{6006}, nil, nil},
		{"the encoder counts for itself", false, list(0, 240, 0, 146), []int64{0, 6089}, []int64{3003, 6006, 9009}, []int64{6089}, nil},
		{"one more, right after a cut", false, list(0, 240, 0, 72, 73, 144, 216), []int64{0, 3003, 3045, 6006, 9009}, nil, []int64{3045}, nil},
		{"a jump", true, list(141, 240, 141, 144, 216), []int64{5881, 6006, 9009}, nil, nil, &yes},
		{"a jump that begins on the cut", true, list(144, 240, 144, 216), []int64{6006, 9009}, nil, nil, &no},
		{"a jump that begins far too early", true, list(0, 240, 0, 144, 216), []int64{0, 6006, 9009}, nil, []int64{0}, &no},
		{"a jump that does not begin with a key frame", true, list(141, 240, 144, 216), []int64{6006, 9009}, nil, nil, &no},
		{"a jump without a key frame at the cut", true, list(141, 240, 141, 216), []int64{5881, 9009}, []int64{6006}, nil, &yes},
		{"nothing at all", true, nil, nil, []int64{6006, 9009}, nil, &no},
	} {
		keys, missing, extra, lead := keyFrameCheck(f, c.jump, c.all)
		if !reflect.DeepEqual(keys, c.keys) || !reflect.DeepEqual(missing, c.missing) || !reflect.DeepEqual(extra, c.extra) || !reflect.DeepEqual(lead, c.lead) {
			t.Errorf("%s: key frames %v, missing %v, extra %v, lead %v", c.name, keys, missing, extra, lead)
		}
	}
	if n := leadFrames(f, list(141, 240, 141, 144)); n != 3 {
		t.Errorf("a jump has %d frames before its cut", n)
	}
	from, to := joinSpan(f)
	if n := between(list(0, 240), from, to); n != 47 {
		t.Errorf("%d frames around the cut", n)
	}
}

func TestOrderAndTimes(t *testing.T) {
	a, b := list(0, 100, 0), list(0, 100, 0)
	if !inOrder(a) {
		t.Error("frames in order were found out of order")
	}
	if same, _ := sameTimes(a, b); !same {
		t.Error("the same times differ")
	}
	b[7].pts = "1.291959" // a hair later than 1.291958
	if same, at := sameTimes(a, b); same || at != a[7].ms {
		t.Errorf("%v at %d", same, at)
	}
	if inOrder(b) {
		t.Error("a frame that is shown later than it is decoded was not seen")
	}
	if same, at := sameTimes(a, a[:90]); same || at != a[90].ms {
		t.Errorf("one too long: %v at %d", same, at)
	}
	if same, at := sameTimes(a[:90], a); same || at != a[90].ms {
		t.Errorf("one too short: %v at %d", same, at)
	}
}

func TestBitRates(t *testing.T) {
	all := list(0, 240)
	for i := range all[48:96] {
		all[48+i].size = 50000
	}
	average, highest := bitRates(all)
	// 192 frames of 5000 bytes and 48 of 50000, in 10.01 seconds.
	if want := (192*5000 + 48*50000) * 8 / 10010; average < want-1 || average > want+1 {
		t.Errorf("%d on average, not %d", average, want)
	}
	if highest != 24*50000*8/1000 {
		t.Errorf("%d in the fullest second", highest)
	}
	if a, h := bitRates(nil); a != 0 || h != 0 {
		t.Error("nothing takes something")
	}
}

func TestSpeedOver(t *testing.T) {
	// Six times playing speed: 143.856 frames a second, coming in batches.
	var all []arrival
	for n := range int64(1000) {
		at := 500 + math.Ceil(float64(n)*rateDen/rateNum*1000/6/10)*10
		all = append(all, arrival{frame: n, atMs: at})
	}
	v := speedOver(all, 1500, 5500)
	if v == nil || math.Abs(*v-6) > 0.05 {
		t.Errorf("%v", v)
	}
	// The beginning of a run is slower and is not to be counted.
	slow := []arrival{{frame: 0}, {frame: 1, atMs: 900}}
	for n, a := range all {
		slow = append(slow, arrival{frame: int64(n) + 2, atMs: a.atMs + 900})
	}
	if v := speedOver(slow, 2400, 6400); v == nil || math.Abs(*v-6) > 0.05 {
		t.Errorf("%v with a slow beginning", v)
	}
	for name, few := range map[string][]arrival{"nothing": nil, "one line": all[300:301], "one batch": {{1, 2000, true}, {2, 2000, false}, {3, 2000, false}}, "too early": all[:50]} {
		if v := speedOver(few, 1500, 5500); v != nil {
			t.Errorf("%s: %v", name, *v)
		}
	}
}
