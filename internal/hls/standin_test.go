package hls

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A stand-in for ffmpeg, which a test directs step by step. In ffmpeg's
// place the manager is given this test program itself: started the way the
// manager starts ffmpeg, it connects back to the test that is running and
// does what it is told. It sends the pieces of a stream the test made by
// hand, says something, falls silent, takes up memory, dies between two
// pieces. That gives a test what the real ffmpeg cannot be made to give,
// at the moment the test wants it, on a machine of any speed.
//
// The connection is also what ties it to the test program: when that is
// gone, however it ended, the connection breaks and the stand-in ends too.

// standInAt is where a stand-in finds the test that directs it, and
// standInSeen an address it also connects to, for a test that watches from
// outside whether it is still there. They are environment variables, which
// is how a test reaches a program the manager starts.
const (
	standInAt   = "LM_HLS_STAND_IN"
	standInSeen = "LM_HLS_STAND_IN_SEEN"
)

// What a stand-in can be told to do. Each is sent as one letter, the length
// of what goes with it, and that; and is answered when it is done.
const (
	toSend  = 'o' // write this to the output the manager reads
	toSay   = 'e' // write this to the error output, as ffmpeg does its complaints
	toQuit  = 'x' // end, with this exit status
	toGrow  = 'm' // take up this many megabytes of memory more
	toWork  = 'w' // keep the processor busy from now on
	toBreed = 'g' // start a program of its own that holds on to its outputs; it is not ended along with it, unless the order says so
	toShut  = 'c' // close its outputs, and stay
)

// This runs before anything else when the test program starts. The first
// thing the manager says to ffmpeg is always "-hide_banner", which nobody
// says to a test program: only then, and only with a test to be directed
// by, does it play the converter. Otherwise it is the test program it
// always was.
func init() {
	at := os.Getenv(standInAt)
	if at == "" || len(os.Args) < 2 || os.Args[1] != "-hide_banner" {
		return
	}
	test, err := net.Dial("tcp", at)
	if err != nil {
		os.Exit(3)
	}
	if seen := os.Getenv(standInSeen); seen != "" {
		if watcher, err := net.Dial("tcp", seen); err == nil {
			defer watcher.Close() // held open for as long as this program runs
		}
	}
	if os.Args[len(os.Args)-1] == "-offspring" {
		io.Copy(io.Discard, test)
		os.Exit(0)
	}
	json.NewEncoder(test).Encode(standInHello{os.Getpid(), os.Args[1:]})
	type order struct {
		what byte
		with []byte
	}
	orders := make(chan order)
	go func() {
		// Read apart from being carried out, so that the end of the test
		// program is noticed in the middle of an order too.
		in := bufio.NewReader(test)
		for {
			var head [5]byte
			if _, err := io.ReadFull(in, head[:]); err != nil {
				os.Exit(4)
			}
			with := make([]byte, binary.BigEndian.Uint32(head[1:]))
			if _, err := io.ReadFull(in, with); err != nil {
				os.Exit(4)
			}
			orders <- order{head[0], with}
		}
	}()
	var memory [][]byte
	for o := range orders {
		switch o.what {
		case toSend:
			os.Stdout.Write(o.with)
		case toSay:
			os.Stderr.Write(o.with)
		case toQuit:
			os.Exit(int(o.with[0]))
		case toGrow:
			more := make([]byte, int(o.with[0])<<20)
			takeUp(more)
			memory = append(memory, more)
		case toWork:
			go func() {
				for n := 0; ; n++ {
					if n == math.MaxInt {
						fmt.Fprint(io.Discard, len(memory))
					}
				}
			}()
		case toBreed:
			child := exec.Command(os.Args[0], "-hide_banner", "-offspring")
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if len(o.with) == 0 {
				outOfReach(child)
			}
			if err := child.Start(); err != nil {
				os.Exit(5)
			}
		case toShut:
			os.Stdout.Close()
			os.Stderr.Close()
		}
		test.Write([]byte{'.'})
	}
}

// takeUp uses all of this memory: what is only asked for is not taken up.
// (The race detector would take up several times as much to watch over it.)
//
//go:norace
func takeUp(memory []byte) {
	for i := 0; i < len(memory); i += 512 {
		memory[i] = 1
	}
}

type standInHello struct {
	Pid  int
	Args []string
}

// An actor is one stand-in that has been started, as the test sees it.
type actor struct {
	standInHello
	conn net.Conn
	gone chan struct{} // closed when the stand-in is no longer there

	mu             sync.Mutex
	news           *sync.Cond
	given, carried int // orders given, and carried out
	left           bool
}

// tell gives an order without waiting for it to be carried out, and says
// the how manieth it is.
func (a *actor) tell(what byte, with ...[]byte) int {
	b := bytes.Join(with, nil)
	head := append([]byte{what}, 0, 0, 0, 0)
	binary.BigEndian.PutUint32(head[1:], uint32(len(b)))
	a.mu.Lock()
	defer a.mu.Unlock()
	a.given++
	a.conn.Write(append(head, b...))
	return a.given
}

// do gives an order and waits until it has been carried out, or until the
// stand-in is no longer there.
func (a *actor) do(what byte, with ...[]byte) {
	n := a.tell(what, with...)
	a.mu.Lock()
	defer a.mu.Unlock()
	for a.carried < n && !a.left {
		a.news.Wait()
	}
}

func (a *actor) send(pieces ...[]byte) { a.do(toSend, pieces...) }
func (a *actor) say(text string)       { a.do(toSay, []byte(text)) }
func (a *actor) quit(status byte)      { a.do(toQuit, []byte{status}) }

// heard notes what comes back from the stand-in, until it is gone.
func (a *actor) heard(in io.Reader) {
	b := make([]byte, 256)
	for {
		n, err := in.Read(b)
		a.mu.Lock()
		a.carried += n
		a.left = err != nil
		a.news.Broadcast()
		a.mu.Unlock()
		if err != nil {
			close(a.gone)
			return
		}
	}
}

// after returns what follows an argument on the stand-in's command line. (A
// film is given with "file:" before its name, see package onefile; that is
// left out.)
func (a *actor) after(arg string) string {
	for i, x := range a.Args[:len(a.Args)-1] {
		if x == arg {
			return strings.TrimPrefix(a.Args[i+1], "file:")
		}
	}
	return ""
}

// up holds a beginning for every stand-in that has said that it is there, by
// its process number.
var up sync.Map

// A beginning is what is known of how a stand-in starts: a program goes on
// using the processor and memory for a moment after it has said its first
// word, and longer on a busy PC with Windows.
type beginning struct {
	mu    sync.Mutex
	said  time.Time // when it said that it is there
	last  usage
	still int // how many times in a row nothing more had been used
	over  bool
}

// isOver reports whether the stand-in with this process number has come to
// rest after its start. (One that has been told to work does not, and is not
// waited for longer than two seconds.)
func (b *beginning) isOver(pid int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.over {
		return true
	}
	now, err := used(pid)
	if err == nil && now.processor == b.last.processor && now.memory == b.last.memory {
		b.still++
	} else {
		b.last, b.still = now, 0
	}
	b.over = err != nil || b.still >= 10 || time.Since(b.said) > 2*time.Second
	return b.over
}

// stage has the manager's ffmpeg played by stand-ins: play is called with
// each one that is started, on a goroutine of its own, and says what it
// does. When play returns, the stand-in stays as it is, sending nothing,
// until it is ended. It also returns what the manager logs.
func stage(t *testing.T, play func(a *actor)) (*Manager, func() string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(standInAt, listen(t, func(conn net.Conn) {
		a := &actor{conn: conn, gone: make(chan struct{})}
		a.news = sync.NewCond(&a.mu)
		in := bufio.NewReader(conn)
		line, err := in.ReadBytes('\n')
		if err != nil || json.Unmarshal(line, &a.standInHello) != nil {
			return // a stand-in's own offspring, which is not directed
		}
		start := &beginning{said: time.Now()}
		up.Store(a.Pid, start)
		go func() {
			a.heard(in)
			up.CompareAndDelete(a.Pid, start)
		}()
		play(a)
	}))
	m, err := New(exe, filepath.Join(t.TempDir(), "chunks"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var logged strings.Builder
	m.Log = func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(&logged, format+"\n", a...)
	}
	t.Cleanup(m.Close)
	text := func() string { mu.Lock(); defer mu.Unlock(); return logged.String() }
	return m, func() string {
		// Whoever waits is told first, and the line about it is written right
		// after that (see Manager.flush). So the log is read when nothing has
		// come to it for a moment.
		for was := text(); ; {
			time.Sleep(20 * time.Millisecond)
			is := text()
			if is == was {
				return is
			}
			was = is
		}
	}
}

// listen calls met with every connection made to the address it returns,
// each on a goroutine of its own, and closes them all when the test ends.
func listen(t *testing.T, met func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var all []net.Conn
	t.Cleanup(func() {
		l.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range all {
			c.Close()
		}
	})
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			all = append(all, conn)
			mu.Unlock()
			go met(conn)
		}
	}()
	return l.Addr().String()
}

// standIn returns a manager whose "ffmpeg" writes out the stream given and
// ends, or, if it stays, is then alive and silent; and what the manager
// logs.
func standIn(t *testing.T, stays bool, stream ...[]byte) (*Manager, func() string) {
	t.Helper()
	return stage(t, func(a *actor) {
		a.send(stream...)
		if !stays {
			a.quit(0)
		}
	})
}

// handClock is a clock that only moves when it is told to. The manager
// measures by it how long something took, and how long nothing happened, so
// a test can let a minute go by in no time, and is not hurried by a slow
// machine.
type handClock struct{ at atomic.Int64 }

func (c *handClock) goOn(d time.Duration) { c.at.Add(int64(d)) }

// byHand gives the manager a clock that the test moves. It is for a manager
// that nothing has been asked of yet.
func byHand(m *Manager) *handClock {
	c := &handClock{}
	m.clock = func() time.Time { return time.Unix(1_800_000_000, c.at.Load()) }
	m.lookEvery = 10 * time.Millisecond // there is no waiting for this clock
	return c
}

// The stand-in's stream is of a film at 23.976 frames a second, whose
// picture ffmpeg counts in 24,000 ticks a second.
const standInScale = 24000

// standInHeader is a header with a sound track and a picture track.
func standInHeader() []byte {
	return bytes.Join([][]byte{
		box("ftyp", []byte("isom"), u32(512), []byte("isomiso6mp41")),
		box("moov", box("mvhd", make([]byte, 100)), standInTrack(2, 48000, "soun"), standInTrack(1, standInScale, "vide")),
	}, nil)
}

// standInMuteHeader is the header of the same film without its sound.
func standInMuteHeader() []byte {
	return bytes.Join([][]byte{
		box("ftyp", []byte("isom"), u32(512), []byte("isomiso6mp41")),
		box("moov", box("mvhd", make([]byte, 100)), standInTrack(1, standInScale, "vide")),
	}, nil)
}

func standInTrack(id, scale uint32, kind string) []byte {
	return box("trak",
		box("tkhd", u32(0, 0, 0, id), make([]byte, 68)),
		box("mdia", box("mdhd", u32(0, 0, 0, scale, 0)), box("hdlr", u32(0, 0), []byte(kind), make([]byte, 13))))
}

// standInFragment is a fragment whose picture begins at ms on the film's
// clock, with something to tell it by as its data.
func standInFragment(ms float64) []byte {
	return append(standInIndex(ms, true), standInData(ms)...)
}

// standInMute is the same fragment without the sound that goes with it.
func standInMute(ms float64) []byte {
	return append(standInIndex(ms, false), standInData(ms)...)
}

// standInPart is only the first second of what the chunk that begins at ms
// should hold, and what ffmpeg ends its output with: it sends that when it
// has to end there.
func standInPart(ms float64) []byte {
	part := append(standInIndexOf(span{ms, ms + 1000}, &span{ms, ms + 32}), standInData(ms)...)
	return append(part, box("mfra", make([]byte, 20))...)
}

// standInLate is a fragment with the picture from one moment to another, and
// 32 milliseconds of sound that begin at a third.
func standInLate(from, to, sound float64) []byte {
	return append(standInIndexOf(span{from, to}, &span{sound, sound + 32}), standInData(from)...)
}

// standInIndex is a fragment's index, and standInData the data it is of. The
// picture in it goes on up to the next cut.
func standInIndex(ms float64, sound bool) []byte {
	picture := span{from: ms}
	for second := int64(3); picture.to <= ms+1; second += 3 {
		picture.to = float64(tickMs(divCeil(second*24000, 1001), 24000, 1001)) // as Lattice does it
	}
	if !sound {
		return standInIndexOf(picture, nil)
	}
	return standInIndexOf(picture, &span{ms, ms + 32})
}

func standInIndexOf(picture span, sound *span) []byte {
	of := func(id, scale uint32, s span) []byte {
		ticks := func(ms float64) uint32 { return uint32(math.Round(ms * float64(scale) / 1000)) }
		at := ticks(s.from + clockShiftMs)
		return box("traf", box("tfhd", u32(0x020008, id, ticks(s.to+clockShiftMs)-at)), box("tfdt", u32(0x01000000, 0, at)), box("trun", u32(0x000201, 1, 0, 300)))
	}
	if sound == nil {
		return box("moof", box("mfhd", u32(0, 1)), of(1, standInScale, picture))
	}
	return box("moof", box("mfhd", u32(0, 1)), of(1, standInScale, picture), of(2, 48000, *sound))
}

func standInData(ms float64) []byte {
	return box("mdat", []byte(fmt.Sprintf("the picture from %.3f ms", ms)))
}

// standInSpec is the film the stand-in's streams are of: nine chunks, cut
// at 0, 3003, 6006, ... 24024 ms, its picture converted.
func standInSpec(t *testing.T) Spec {
	t.Helper()
	return standInFilm(t, 9)
}

// standInFilm is the same film, as long as is wanted.
func standInFilm(t *testing.T, chunks int) Spec {
	t.Helper()
	end := int64(chunks-1)*3003 + 1001
	g, c := Lattice(0, end-42, end, 24000, 1001)
	c.W, c.H, c.MaxRateK, c.LeadMs = 320, 180, 2500, 2000
	if err := c.fits(g); err != nil || len(g.Cuts) != chunks {
		t.Fatalf("the stand-in's film: %v %v", err, g.Cuts)
	}
	return Spec{Path: "film.mkv", Grid: g, AudioTrack: 0, Convert: &c}
}

// from says which chunk of the stand-in's film a stand-in was started for.
func (a *actor) from(spec Spec) int {
	at := a.after("-ss")
	if at == "" {
		return 0
	}
	var s, ms int64
	fmt.Sscanf(at, "%d.%d", &s, &ms)
	if spec.Convert != nil {
		return spec.Grid.index(float64(s*1000 + ms + spec.Convert.LeadMs))
	}
	return spec.Grid.index(float64(s*1000 + ms + 100))
}

// mute says whether a stand-in was started for the picture alone.
func (a *actor) mute() bool {
	sends, _, _ := strings.Cut(strings.Join(a.Args, " "), " pipe:1") // after that it may be told to listen for the sound
	return !strings.Contains(sends, " 0:a:")
}

// The stand-in of a test that is cut off, by a time limit or by whoever
// runs it, goes with it: it does not stay behind on the machine for good.
// This test is such a test program's outside: it starts one that has a
// stand-in running, ends it the hard way, and watches the stand-in.
func TestAStandInDoesNotOutliveTheTestProgram(t *testing.T) {
	const cutOff = "LM_HLS_CUT_OFF"
	if os.Getenv(cutOff) != "" {
		// Inside: a stand-in stays, waiting for its end; and so does this.
		m, _ := standIn(t, true, standInHeader(), standInFragment(0))
		m.Init(context.Background(), m.Open(standInSpec(t)))
		select {}
	}
	came, went := make(chan struct{}), make(chan struct{})
	seen := listen(t, func(conn net.Conn) {
		close(came)
		io.Copy(io.Discard, conn)
		close(went)
	})
	program := exec.Command(os.Args[0], "-test.run", "^TestAStandInDoesNotOutliveTheTestProgram$")
	// What it leaves behind, because it is cut off, goes with this test.
	left := t.TempDir()
	program.Env = append(os.Environ(), cutOff+"=yes", standInSeen+"="+seen, "TMPDIR="+left, "TMP="+left, "TEMP="+left)
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	defer program.Process.Kill()
	select {
	case <-came:
	case <-time.After(30 * time.Second):
		t.Fatal("the test program did not start its stand-in")
	}
	select {
	case <-went:
		t.Fatal("the stand-in ended before the test program did")
	default:
	}
	program.Process.Kill()
	program.Wait()
	select {
	case <-went:
	case <-time.After(30 * time.Second):
		t.Error("the stand-in is still there, though the test program that directed it is gone")
	}
}

// How a film is to be converted belongs to the session from the moment it
// is opened. Whoever opened it may go on to use what they passed for
// something else (the next film's, made out of this one's), and nothing a
// later run is told may change with it.
func TestASessionKeepsItsOwnCopyOfHowToConvert(t *testing.T) {
	told := make(chan []string, 1)
	m, _ := stage(t, func(a *actor) {
		told <- a.Args
		a.send(standInHeader(), standInFragment(0))
	})
	spec := standInSpec(t)
	token := m.Open(spec)
	want := strings.Join(reporting(args(spec, 0), spec), " ")
	spec.Convert.W, spec.Convert.Targets[3], spec.Grid.Cuts[3] = 640, 10, 10010
	if _, err := m.Init(context.Background(), token); err != nil {
		t.Fatalf("the film whose conversion was changed after it was opened: %v", err)
	}
	if got := strings.Join(<-told, " "); got != want {
		t.Errorf("the converter was told\n%s\nwant what the film was opened with:\n%s", got, want)
	}
}
