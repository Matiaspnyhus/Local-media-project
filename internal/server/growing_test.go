package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// growing is a library with a programme in it that is still being recorded
// while it is played. It is MPEG-TS, the form recordings come in, which has
// to be read through to find its key frames. Those come every 2.8 seconds,
// so a list of cuts that goes by them has chunks of 8.4 seconds, and a plain
// one chunks of 6.
type growing struct {
	*env
	c     *http.Cookie
	film  string
	path  string
	whole []byte // the file when it is finished
	notes string // the folder in which the stand-in for ffprobe finds and leaves its notes
}

const exactChunk, plainChunk = 8.4, 6.0

// recorded makes such a programme, 60 seconds long, with key frames every so
// many pictures (of 25 a second).
func recorded(t *testing.T, path, keyEvery string) []byte {
	t.Helper()
	made(t, "make "+filepath.Base(path), "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=60", "-f", "lavfi", "-i", "sine=frequency=440:duration=60",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", keyEvery, "-keyint_min", keyEvery, "-sc_threshold", "0", "-pix_fmt", "yuv420p", "-c:a", "ac3", "-f", "mpegts", path)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// newGrowing has the library looked over when the first 30 percent of the
// programme are there.
func newGrowing(t *testing.T) *growing {
	t.Helper()
	g := &growing{env: newConvertEnv(t), notes: t.TempDir()}
	g.whole = recorded(t, filepath.Join(t.TempDir(), "whole.ts"), "70")
	g.path = filepath.Join(g.media, "Recorded Programme (2021).ts")
	g.upTo(30)
	g.c = g.setup()
	g.look()
	g.do("POST", "/api/capabilities", remote, g.c, chromeLike)
	g.film = g.firstItem(g.c, "Recorded Programme")
	// Every time the programme is read through is noted; while a file named
	// "hold" lies beside the notes that takes its time, and while there is
	// one named "fail" it fails.
	g.s.ffprobe = script(t, `n='`+g.notes+`'
case "$*" in
*-read_intervals*) ;;
*packet=pts_time,flags*Recorded*)
	echo "$*" >> "$n/read"
	while [ -e "$n/hold" ]; do sleep 0.05; done
	if [ -e "$n/fail" ]; then exit 1; fi ;;
esac
exec '`+g.s.ffprobe+`' "$@"`)
	return g
}

// upTo writes the programme's file as it is when so many percent of it have
// been recorded.
func (g *growing) upTo(percent int) {
	g.t.Helper()
	if err := os.WriteFile(g.path, g.whole[:len(g.whole)*percent/100], 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// dated gives the programme's file a date.
func (g *growing) dated(at time.Time) {
	g.t.Helper()
	if err := os.Chtimes(g.path, at, at); err != nil {
		g.t.Fatal(err)
	}
}

// date is the date its file has.
func (g *growing) date() time.Time {
	g.t.Helper()
	st, err := os.Stat(g.path)
	if err != nil {
		g.t.Fatal(err)
	}
	return st.ModTime()
}

// played presses Play and says what is wrong if the chunks are not as long as
// they should be, or the programme has not been read through this many times
// in all by then.
func (g *growing) played(when string, chunk float64, reads int) {
	g.t.Helper()
	if chunks := g.play(); !begins(chunks, chunk, 2) {
		g.t.Errorf("played %s its chunks are %v seconds long, want %v", when, chunks, chunk)
	}
	if n := g.reads(); n != reads {
		g.t.Errorf("played %s it has been read through %d times in all, want %d", when, n, reads)
	}
}

// look has the library looked over, as it is every quarter of an hour.
func (g *growing) look() {
	g.t.Helper()
	g.do("POST", "/api/libraries/scan", remote, g.c, nil)
	settled(g.t, g.env)
}

// reads is how many times the programme has been read through.
func (g *growing) reads() int {
	b, _ := os.ReadFile(filepath.Join(g.notes, "read"))
	return strings.Count(string(b), "\n")
}

func (g *growing) note(name string) {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.notes, name), nil, 0o600); err != nil {
		g.t.Fatal(err)
	}
}

func (g *growing) unnote(name string) {
	g.t.Helper()
	if err := os.Remove(filepath.Join(g.notes, name)); err != nil {
		g.t.Fatal(err)
	}
}

// play presses Play, and returns how long the chunks are that the film is
// sent in. Together they must be as long as what is there of it, and the
// last one must be there.
func (g *growing) play() []float64 {
	g.t.Helper()
	now, err := probe.Run(context.Background(), probe.Find(), g.path)
	if err != nil {
		g.t.Fatal(err)
	}
	var p struct {
		playAnswer
		DurationMs int64
	}
	w := g.do("POST", "/api/items/"+g.film+"/play", remote, g.c, nil)
	decode(g.t, w, &p)
	if p.Plan.Method != "audio" || p.HLS == "" {
		g.t.Errorf("play: %d %s", w.Code, w.Body)
		return nil
	}
	chunks := chunksOf(g.t, g.env, p.URL)
	total := 0.0
	for _, c := range chunks {
		total += c
	}
	if want := float64(now.DurationMs) / 1000; p.DurationMs != now.DurationMs || total < want-0.2 || total > want+0.2 {
		g.t.Errorf("%.1f s of the programme are there; Play says %d ms, and its chunks last %.1f s", want, p.DurationMs, total)
	}
	// (A plain list may end in a chunk with no key frame in it, which is
	// never made.)
	last := strings.TrimSuffix(p.URL, "index.m3u8") + chunkName(len(chunks)-1)
	if begins(chunks, exactChunk, 1) {
		if w := g.do("GET", last, remote, nil, nil); w.Code != 200 || w.Body.Len() == 0 {
			g.t.Errorf("the last of %d chunks: %d %s", len(chunks), w.Code, w.Body)
		}
	}
	g.do("POST", "/api/hls/"+p.HLS+"/stop", remote, g.c, nil)
	return chunks
}

// begins says whether a film's first chunks are all of the given length.
func begins(chunks []float64, how float64, many int) bool {
	if len(chunks) <= many {
		return false
	}
	for _, c := range chunks[:many] {
		if c < how-0.05 || c > how+0.05 {
			return false
		}
	}
	return true
}

// A film whose file is still being written has another size at every Play.
// The fault: for each of them it was read through once more, which takes
// minutes on a large file, with everybody waiting. It is read through again
// only when there is twice as much of it, and when it is finished.
func TestAFilmThatIsStillBeingWrittenIsNotReadThroughAtEveryPlay(t *testing.T) {
	g := newGrowing(t)
	steps := []struct {
		what    string
		percent int
		looked  bool // the library is looked over before Play is pressed
		reads   int  // in all, afterwards
	}{
		{"the first time", 30, false, 1},
		{"with a little more of it there", 35, false, 1},
		{"again", 40, false, 1},
		{"after the library was looked over, and it grew again", 45, true, 1},
		{"with twice as much of it there", 65, false, 2},
		{"when it is finished", 100, false, 2},
		{"when the library has seen that it is", 100, true, 3},
		{"one last time", 100, false, 3},
	}
	for _, step := range steps {
		if step.looked {
			g.look()
		}
		g.upTo(step.percent)
		if step.percent == 100 && step.looked {
			g.look()
		}
		chunks := g.play()
		if n := g.reads(); n != step.reads {
			t.Errorf("played %s it has been read through %d times in all, want %d", step.what, n, step.reads)
		}
		// Its key frames are gone by all the same.
		if !begins(chunks, exactChunk, 2) {
			t.Errorf("played %s its chunks are %v seconds long, want the first ones to go by its key frames, every %v", step.what, chunks, exactChunk)
		}
	}
}

// While a film's file is being searched, no other search is at it, however
// large the file has become meanwhile. The fault: two Plays of a programme
// that was being recorded took both of the places there are for searching,
// and no other film got its turn until they had finished.
func TestAGrowingFilmIsSearchedOnceAtATime(t *testing.T) {
	takes(t, &cutWait, 5*time.Minute)
	g := newGrowing(t)
	filmInMP4(t, g.env, "Other Film (2001).mp4")
	g.look()
	other := g.firstItem(g.c, "Other Film")
	g.note("hold")
	waiting := make(chan []float64, 2)
	for i, percent := range []int{30, 40} {
		g.upTo(percent)
		var p playAnswer
		go func() {
			decode(t, g.do("POST", "/api/items/"+g.film+"/play", remote, g.c, nil), &p)
			waiting <- chunksOf(t, g.env, p.URL)
		}()
		until(t, "the search to be asked for", func() bool {
			g.s.helpers.cutMu.Lock()
			defer g.s.helpers.cutMu.Unlock()
			return len(g.s.helpers.cutRuns) == i+1
		})
		until(t, "the programme to be read", func() bool { return g.reads() > 0 })
	}
	// Another film is searched meanwhile.
	played := make(chan bool)
	go func() {
		g.do("POST", "/api/items/"+other+"/play", remote, g.c, nil)
		close(played)
	}()
	until(t, "the other film's search to have its turn", func() bool {
		var n int
		g.s.db.QueryRow(`SELECT count(*) FROM cuts`).Scan(&n)
		return n == 1
	})
	// When the search has been going on for as long as anyone waits, nobody
	// waits for it again: not for the file as it was, nor as it is by now.
	g.s.helpers.cutMu.Lock()
	for _, run := range g.s.helpers.cutRuns {
		run.asked = run.asked.Add(-cutWait)
	}
	g.s.helpers.cutMu.Unlock()
	for _, percent := range []int{40, 50} {
		g.upTo(percent)
		began := time.Now()
		if chunks := g.play(); !begins(chunks, plainChunk, 2) {
			t.Errorf("with the search still going on the chunks are %v seconds long, want the plain ones, %v", chunks, plainChunk)
		}
		if took := time.Since(began); took > cutWait/2 {
			t.Errorf("Play waited %v for a search that had been going on for as long as anyone waits", took)
		}
	}
	g.unnote("hold")
	for i := 0; i < 2; i++ {
		if chunks := <-waiting; !begins(chunks, exactChunk, 2) {
			t.Errorf("whoever waited for the search got chunks of %v seconds, want them to go by the key frames, every %v", chunks, exactChunk)
		}
	}
	<-played
	if n := g.reads(); n != 1 {
		t.Errorf("the programme was read through %d times, want once", n)
	}
}

// Searches that take their time hold up only the films of their own library.
// Two on a disk that does not answer would otherwise keep every other film
// from being searched for as long as a search may take, 20 minutes.
func TestLongSearchesHoldUpOnlyTheirOwnLibrary(t *testing.T) {
	takes(t, &cutWait, 100*time.Millisecond) // nobody waits for the searches here
	g := newGrowing(t)
	if err := os.WriteFile(filepath.Join(g.media, "Recorded Too (2022).ts"), g.whole, 0o600); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	filmInMP4(t, &env{t: t, media: elsewhere}, "Other Film (2001).mp4")
	if w := g.do("POST", "/api/libraries", remote, g.c, map[string]string{"folder": elsewhere}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	g.look()
	g.note("hold")
	defer g.unnote("hold")
	for _, title := range []string{"Recorded Programme", "Recorded Too", "Other Film"} {
		if w := g.do("POST", "/api/items/"+g.firstItem(g.c, title)+"/play", remote, g.c, nil); w.Code != 200 {
			t.Fatalf("play of %s: %d %s", title, w.Code, w.Body)
		}
		if title == "Recorded Too" {
			until(t, "both recordings to be read", func() bool { return g.reads() == 2 })
		}
	}
	until(t, "the film in the other library to be searched", func() bool {
		var n int
		g.s.db.QueryRow(`SELECT count(*) FROM cuts`).Scan(&n)
		return n == 1
	})
}

// The program can be closed, and so be updated, while a disk does not
// answer. What a film begins with is read by the program itself, and unlike
// ffprobe such a read cannot be stopped.
func TestTheProgramClosesWhileADiskDoesNotAnswer(t *testing.T) {
	takes(t, &cutWait, 100*time.Millisecond)
	g := newGrowing(t)
	usual, asked, answer := readHead, make(chan bool, 10), make(chan bool)
	readHead = func(string) string {
		asked <- true
		<-answer
		return ""
	}
	t.Cleanup(func() { readHead = usual })
	defer close(answer)
	if chunks := g.play(); !begins(chunks, plainChunk, 2) {
		t.Errorf("while the disk does not answer the chunks are %v seconds long, want the plain ones, %v", chunks, plainChunk)
	}
	<-asked
	closed := make(chan bool)
	go func() {
		g.s.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(15 * time.Second):
		t.Error("the program was still not closed after 15 seconds")
	}
}

// A search that fails is not made again at every Play either, only because
// the film's file has grown. (That is what it does to most films that are
// being copied to the disk: the part that is missing has no key frames.)
func TestAFailedSearchOfAGrowingFilmIsNotRepeatedOnEveryPlay(t *testing.T) {
	g := newGrowing(t)
	g.note("fail")
	for _, percent := range []int{30, 35, 45, 55} {
		g.upTo(percent)
		if chunks := g.play(); !begins(chunks, plainChunk, 2) {
			t.Errorf("after a failed search the chunks are %v seconds long, want the plain ones, %v", chunks, plainChunk)
		}
		if n := g.reads(); n != 1 {
			t.Errorf("with %d percent of it there, the programme has been read through %d times in all, want once", percent, n)
		}
	}
	// It is tried again where there is reason to think it may go better.
	g.unnote("fail")
	g.upTo(65)
	if chunks := g.play(); !begins(chunks, exactChunk, 2) || g.reads() != 2 {
		t.Errorf("with twice as much of it there, it has been read through %d times in all, and its chunks are %v seconds long", g.reads(), chunks)
	}
}

// A film that was tried while it was being copied to the disk is searched as
// soon as it is there. The search made during the copying fails, since the part
// that is missing has no key frames. The fault: the plain list it left was used
// for the whole film too, until the library was next looked over. The end of
// such a list may never be made, and then the film was closed with an error
// just before it was over.
func TestAFilmTriedWhileItWasBeingCopiedIsSearchedWhenItIsThere(t *testing.T) {
	g := newGrowing(t)
	n := 0
	for _, c := range []struct {
		what    string
		percent int
	}{
		{"with a part of it there", 60},
		// Windows gives the file its whole size before anything is copied.
		{"with a file that has its size already", 100},
	} {
		g.s.db.Exec(`DELETE FROM cuts`)
		g.note("fail")
		g.upTo(c.percent)
		n++
		g.played(c.what, plainChunk, n)
		g.unnote("fail")
		// The copy is given the date of the original when it is done.
		g.upTo(100)
		g.dated(time.Now().AddDate(-3, 0, -c.percent))
		n++
		g.played("when it is there, after it was tried "+c.what, exactChunk, n)
		g.played("once more", exactChunk, n)
	}

	// The search made during the copying may still be going on when the film
	// is there: a disk that is being written to is slow to read from. It is
	// stopped, and what it finds in the end is not kept.
	g.s.db.Exec(`DELETE FROM cuts`)
	takes(t, &cutWait, 100*time.Millisecond)
	noting := g.s.ffprobe
	g.note("hold")
	g.upTo(60)
	n++
	g.played("with a search that takes its time", plainChunk, n)
	until(t, "the programme to be read", func() bool { return g.reads() == n })
	cutWait = time.Minute
	g.s.ffprobe = probe.Find() // the first one waits all the same
	g.upTo(100)
	g.dated(time.Now().AddDate(-3, 0, 0))
	g.played("when it is there, with the first search still going on", exactChunk, n)
	g.unnote("hold")
	until(t, "every search to end", func() bool {
		g.s.helpers.cutMu.Lock()
		defer g.s.helpers.cutMu.Unlock()
		return len(g.s.helpers.cutRuns) == 0
	})
	g.s.ffprobe = noting
	g.played("when the first search has ended too", exactChunk, n)

	// Windows may leave the date of a file as it was for as long as it is
	// being written. That it grew then says that it is not finished.
	g.s.db.Exec(`DELETE FROM cuts`)
	g.note("fail")
	begun := time.Now().Add(-10 * time.Minute)
	g.upTo(60)
	g.dated(begun)
	n++
	g.played("ten minutes after its file was made", plainChunk, n)
	g.upTo(70)
	g.dated(begun)
	g.played("with more of it there and no other date", plainChunk, n)
	g.unnote("fail")
	g.upTo(100)
	g.dated(begun.Add(5 * time.Minute))
	n++
	g.played("five minutes after the last of it was written", exactChunk, n)
}

// Of the searches for one film, those that were asked for while it was being
// copied give way to the one for the film that is there: the one that is going
// on, and one that waits for its turn. (That one would otherwise search the
// film last, and what it found would be kept.)
func TestSearchesForAFilmThatWasBeingCopiedGiveWay(t *testing.T) {
	h, now := newHelpers(), time.Now()
	search := func(size int64, date, asked time.Time) *cutSearch {
		run := &cutSearch{asked: asked, film: cutFilm{Head: "a film", Size: size, mtime: date.Unix()}, done: make(chan struct{})}
		run.ctx, run.stop = context.WithCancel(context.Background())
		return run
	}
	first, second := search(600, now, now), search(700, now, now.Add(time.Second))
	there := search(1000, now.AddDate(-3, 0, 0), now.Add(2*time.Second))
	if !h.aloneAt("film", first) {
		t.Fatal("the first search has to wait, and there is no other")
	}
	turn := make(chan bool, 1)
	go func() { turn <- h.aloneAt("film", second) }()
	select {
	case <-turn:
		t.Fatal("a second search does not wait for the first, with the film still being copied")
	case <-time.After(100 * time.Millisecond):
	}
	if !h.aloneAt("film", there) || first.ctx.Err() == nil {
		t.Errorf("the search for the film that is there has to wait for one from when it was being copied (stopped: %v)", first.ctx.Err())
	}
	close(first.done)
	select {
	case goesOn := <-turn:
		if goesOn {
			t.Error("the search that waited goes on, for a file that is no more")
		}
	case <-time.After(cutWait / 2):
		t.Error("the search that waited waits on, for its turn at a file that is no more")
	}
	if there.ctx.Err() != nil || h.cutting["film"] != there {
		t.Error("the search for the film that is there was stopped, or has lost its place")
	}
}

// What is known about where to cut a film is used for as long as it is about
// the film that is there, and no longer.
func TestWhenAFilmIsSearchedAnew(t *testing.T) {
	g := newGrowing(t)
	noted := g.date()
	g.upTo(40)
	g.played("the first time", exactChunk, 1)
	// The file has the date the library noted, and is not finished all the
	// same: its size is another. (Windows, see above.)
	g.upTo(50)
	g.dated(noted)
	g.played("with more of it there, and the date the library noted", exactChunk, 1)
	// A file that has become smaller has not grown.
	g.upTo(35)
	g.played("with less of it there than when it was searched", exactChunk, 2)

	// A search that failed is forgotten when a later one has not.
	g.note("fail")
	g.upTo(75)
	g.played("with a search that fails", plainChunk, 3)
	g.unnote("fail")
	g.upTo(80)
	g.look()
	g.played("when the library has seen that it is finished", exactChunk, 4)
	g.upTo(90)
	g.played("when it goes on after all", exactChunk, 4)

	// Another film of exactly the same size. (play compares its length with
	// what is there.)
	g.look()
	size := len(g.whole) * 90 / 100
	another := recorded(t, filepath.Join(t.TempDir(), "another.ts"), "10")
	if len(another) < size {
		t.Fatalf("the other film has %d bytes, and should have %d at least", len(another), size)
	}
	if err := os.WriteFile(g.path, another[:size], 0o600); err != nil {
		t.Fatal(err)
	}
	g.dated(noted.Add(-time.Hour))
	g.played("with another film of the same size in its place", 6, 5)
}

// Another film of the same name, a little larger, is not the first one
// having grown.
func TestALargerFilmInTheSamePlaceIsSearchedAnew(t *testing.T) {
	g := newGrowing(t)
	g.upTo(60)
	if chunks := g.play(); !begins(chunks, exactChunk, 2) {
		t.Fatalf("the first film's chunks are %v seconds long, want %v", chunks, exactChunk)
	}
	size := len(g.whole) * 60 / 100
	g.whole = recorded(t, filepath.Join(t.TempDir(), "another.ts"), "50") // key frames every 2 seconds
	g.upTo(75)
	if st, err := os.Stat(g.path); err != nil || st.Size() <= int64(size) || st.Size() >= int64(2*size) {
		t.Fatalf("the second film should be a little larger than the first, %d bytes: %+v %v", size, st, err)
	}
	if chunks := g.play(); !begins(chunks, 6, 2) || g.reads() != 2 {
		t.Errorf("the second film's chunks are %v seconds long, want 6, after reading %d times in all, want 2", chunks, g.reads())
	}
}

// A list of cuts for a film that has grown keeps the cuts there were, and
// is fit to play by.
func TestALongerListOfCuts(t *testing.T) {
	was := hls.Grid{StartMs: 1400, EndMs: 21_400, Cuts: []int64{1400, 9800, 18_200}, From: "read", LeadMs: 120}
	for _, c := range []struct {
		what   string
		from   hls.Grid
		length int64
		cuts   []int64
	}{
		{"as long as it was", was, 20_000, []int64{1400, 9800, 18_200}},
		{"longer by less than two chunks", was, 33_000, []int64{1400, 9800, 18_200}},
		{"longer", was, 50_000, []int64{1400, 9800, 18_200, 26_600, 35_000}},
		{"a little shorter", was, 16_000, []int64{1400, 9800}},
		{"after a search that failed", hls.Uniform(20_000), 40_000, []int64{0, 6000, 12_000, 18_000, 24_000, 30_000}},
		{"with its key frames far apart", hls.Grid{EndMs: 110_000, Cuts: []int64{0, 50_000, 100_000}, From: "read"}, 200_000, []int64{0, 50_000, 100_000, 130_000, 160_000}},
		{"when nothing is known about it", hls.Grid{}, 13_000, []int64{0, 6000, 12_000}},
	} {
		got := longer(c.from, c.length)
		if !usableGrid(got) || !reflect.DeepEqual(got.Cuts, c.cuts) || got.EndMs != got.StartMs+c.length {
			t.Errorf("%s: %+v, want the cuts %v", c.what, got, c.cuts)
		}
		if c.from.Valid() && (got.StartMs != c.from.StartMs || got.LeadMs != c.from.LeadMs || got.From != c.from.From) {
			t.Errorf("%s: %+v is on another clock than %+v, or of another kind", c.what, got, c.from)
		}
	}
	if len(was.Cuts) != 3 || was.EndMs != 21_400 {
		t.Errorf("the list it was made from has changed: %+v", was)
	}
}
