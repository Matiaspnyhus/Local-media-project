package hls

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Stretches of a film that have no sound.

// hushed directs the stand-in for a film whose sound ends before chunk
// from. Started there or later with the sound, ffmpeg reads to the end of
// the film, and what it then sends depends on the sound; see dryEnds.
func hushed(spec Spec, from int, atTheEnd func(a *actor, spec Spec)) func(a *actor) {
	return func(a *actor) {
		n := a.from(spec)
		switch {
		case a.mute():
			a.send(standInMuteHeader())
			for k := n; k < len(spec.Grid.Cuts); k++ {
				a.send(standInMute(float64(spec.Grid.Cuts[k])))
			}
		case n < from:
			a.send(chunksFrom(spec, n)...)
		default:
			atTheEnd(a, spec)
		}
		a.quit(0)
	}
}

// dryEnds is what ffmpeg has been seen to do when it was started with the
// sound where there is none any more, once it has read to the end.
var dryEnds = map[string]func(a *actor, spec Spec){
	"it sends nothing": func(*actor, Spec) {},
	// With sound it converts: all the rest as one fragment, and a header.
	"it sends the picture in one piece": func(a *actor, spec Spec) {
		a.send(standInHeader(), standInMute(float64(spec.Grid.Cuts[a.from(spec)])-100))
	},
	// With AC-3 sound it passes on: the beginning of a header.
	"it cannot write the header": func(a *actor, _ Spec) {
		a.say("[mp4 @ 0x5581] Cannot write moov atom before AC3 packets. Set the delay_moov flag to fix this.\n")
		a.send(box("ftyp", []byte("isom"), u32(512), []byte("isomiso6mp41")), u32(0), []byte("moov"))
	},
	// If a lot is left: one piece again, with an index that is so long that
	// how long it is cannot be written.
	"it sends an index without a length": func(a *actor, _ Spec) {
		a.send(standInHeader(), u32(0), []byte("moof"), make([]byte, 40000))
	},
}

// straggler is one thing more that it does, if whoever wrote the film kept
// the last bit of its sound back until all of the picture was written: all
// the rest as one fragment, and with it that bit of sound, of long before.
func straggler(a *actor, spec Spec) {
	a.send(standInHeader(), standInLate(float64(spec.Grid.Cuts[a.from(spec)])-100, float64(spec.Grid.EndMs), 16000))
}

// Somebody opens a film at a place where its sound has already ended: the
// player asks for the header and for one chunk, or two, at the same moment.
// All of it is given: the chunks, with the picture alone, and the header of
// the film as it is, with the sound in it, for when the viewer goes back.
func TestAFilmOpenedWhereItsSoundHasEnded(t *testing.T) {
	film := standInSpec(t)
	const stray = "there is a bit of sound from before"
	ends := maps.Clone(dryEnds)
	ends[stray] = straggler
	for how, atTheEnd := range ends {
		for _, spec := range []Spec{untouched(film), film} {
			for _, order := range [][]int{{-1, 7, 8}, {8, 7, -1}, {7, -1}, {-1, 7}} {
				early := make(chan int, 99) // where before that a converter with the sound was started
				does := hushed(spec, 6, atTheEnd)
				m, logged := stage(t, func(a *actor) {
					if n := a.from(spec); n < 7 && !a.mute() {
						early <- n
					}
					does(a)
				})
				token := m.Open(spec)
				got := map[int]<-chan answer{}
				for _, n := range order {
					got[n], _ = asking(t, m, token, n)
				}
				for _, n := range order {
					a := <-got[n]
					switch {
					case a.err != nil:
						t.Errorf("%s; asked for %v at once: %d: %v", how, order, n, a.err)
					case n < 0 && !bytes.Equal(a.b, standInHeader()):
						t.Errorf("%s; asked for %v at once: the header is not the one with the sound in it", how, order)
					case n >= 0 && !bytes.Equal(a.b, standInMute(float64(spec.Grid.Cuts[n]))):
						t.Errorf("%s; asked for %v at once: chunk %d is not that chunk without the sound", how, order, n)
					}
				}
				if text := logged(); text != "" {
					t.Errorf("%s; logged: %s", how, text)
				}
				// The header comes from the start of the film. If the picture
				// is converted, that is chunk 1: a bit of the time before it is
				// made first, and the header is sent with that. (Unless it has
				// come already, with that bit of sound. And when more is asked
				// for, before or after, it is tried there first, for both.)
				var from []int
				for len(early) > 0 {
					from = append(from, <-early)
				}
				want := []int{0}
				if spec.Convert != nil {
					want = []int{1}
				}
				if how == stray {
					want = nil
				}
				if order[0] == 7 && !slices.Equal(from, want) {
					t.Errorf("%s; asked for %v at once: for the header the converter was started at %v, want %v", how, order, from, want)
				}
			}
		}
	}
}

// listens says whether a stand-in was told to say when there is sound.
func (a *actor) listens() bool {
	return a.after("-f") == "mp4" && strings.HasSuffix(strings.Join(a.Args, " "), "-f framecrc pipe:2")
}

// sounds has a stand-in say, as ffmpeg does, that there is sound at these
// milliseconds of the film.
func (a *actor) sounds(ms ...int) {
	text := "#software: Lavf60.16.100\n#tb 0: 1/1000\n#media_type 0: audio\n"
	for _, at := range ms {
		text += fmt.Sprintf("0, %10d, %10d, %8d, %8d, 0x532bc638\n", at, at, 32, 418)
	}
	a.say(text)
}

// attentive keeps the one who cuts the chunks of a converter that listens
// from chunk n until the sound has been heard. The two read from different
// ends, and a stand-in cannot say which of them is the first.
func attentive(m *Manager, n int) {
	m.inChunk = func(r *run, at int) {
		if r.listens && at >= n {
			eventually(func() bool { return r.heard.Load() > 0 })
		}
	}
}

// inOrder asks for these chunks one after the other, as somebody who
// watches does, and says which of them came with sound: "3+ 4- 5-".
func inOrder(t *testing.T, m *Manager, token string, spec Spec, ns ...int) string {
	t.Helper()
	var got []string
	for _, n := range ns {
		b, err := m.Segment(patient(t), token, n)
		at := float64(spec.Grid.Cuts[n])
		switch {
		case err != nil:
			got = append(got, fmt.Sprintf("%d: %v", n, err))
		case bytes.Equal(b, standInFragment(at)):
			got = append(got, fmt.Sprintf("%d+", n))
		case bytes.Equal(b, standInMute(at)):
			got = append(got, fmt.Sprintf("%d-", n))
		default:
			got = append(got, fmt.Sprintf("%d: not that chunk", n))
		}
	}
	return strings.Join(got, " ")
}

// The sound of a film pauses, and a viewer jumps into the pause. ffmpeg
// waits for the sound to come back, and then sends the picture up to there
// in one piece. That piece is of no use: what belongs to the chunk that was
// asked for cannot be cut out of it. The viewer gets the picture of the
// pause chunk by chunk, and the sound is back with the chunk after the one
// it begins in, without anybody having to jump.
func TestAJumpIntoAPauseOfTheSound(t *testing.T) {
	film := standInSpec(t)
	for _, spec := range []Spec{untouched(film), film} {
		cuts := spec.Grid.Cuts
		m, logged := stage(t, func(a *actor) {
			n := a.from(spec)
			switch {
			case a.mute():
				a.send(standInMuteHeader())
			case n >= 3 && n < 7:
				// The sound is back at 19 seconds, in chunk 6.
				a.send(standInHeader(), standInLate(float64(cuts[n])-100, float64(cuts[7]), 19000))
				n = 7
			default:
				a.send(standInHeader())
			}
			for k := n; k < len(cuts); k++ {
				if a.mute() || k >= 3 && k < 7 {
					a.send(standInMute(float64(cuts[k])))
				} else {
					a.send(standInFragment(float64(cuts[k])))
				}
			}
			a.quit(0)
		})
		m.Ahead, m.ConvertAhead = 1, 3 // the converter stays by the viewer, so that a jump is one
		token := m.Open(spec)
		if got := inOrder(t, m, token, spec, 3, 4, 5, 6, 7, 8); got != "3- 4- 5- 6- 7+ 8+" {
			t.Errorf("after a jump into the pause: %s", got)
		}
		if n := startsOf(m, token); n != 3 {
			t.Errorf("the converter was started %d times, want 3: with the sound, without, and with it again", n)
		}
		if got := inOrder(t, m, token, spec, 0, 1); got != "0+ 1+" {
			t.Errorf("back at the start: %s", got)
		}
		// The pause is known now.
		before := startsOf(m, token)
		if got := inOrder(t, m, token, spec, 5, 6, 7); got != "5- 6- 7+" || startsOf(m, token) != before+2 {
			t.Errorf("a second jump into the pause: %s, with %d starts, want 2", got, startsOf(m, token)-before)
		}
		if header, err := m.Init(patient(t), token); err != nil || !bytes.Equal(header, standInHeader()) {
			t.Errorf("the header is not the one with the sound in it (%v)", err)
		}
		if text := logged(); text != "" {
			t.Errorf("logged: %s", text)
		}
	}
}

// ffmpeg, started where there is no sound for a long while, keeps all it
// reads in memory until there is some. It is not left to fill the PC's
// memory with a film: long before that the picture is sent without the
// sound, by a converter that also listens. When there is sound again, it is
// back too. The header that was asked for at the same moment comes as well.
func TestAConverterThatWaitsForSoundDoesNotFillTheMemory(t *testing.T) {
	const mb = 1 << 20
	spec := untouched(standInFilm(t, 20))
	cuts := spec.Grid.Cuts
	grew, heard := make(chan *actor, 9), make(chan struct{})
	m, logged := stage(t, func(a *actor) {
		n := a.from(spec)
		switch {
		case a.listens() && n == 12:
			a.send(standInMuteHeader(), standInMute(float64(cuts[12])), standInMute(float64(cuts[13])))
			a.sounds(36000, 42500, 42532)
			<-heard
			for k := 14; k < len(cuts); k++ {
				a.send(standInMute(float64(cuts[k])))
			}
		case a.mute():
			t.Errorf("a converter was started at chunk %d without the sound, and does not listen for it", n)
		case n == 12:
			a.do(toGrow, []byte{50})
			a.do(toGrow, []byte{50})
			grew <- a
		default:
			a.send(chunksFrom(spec, n)...)
		}
	})
	m.Memory = 80 * mb
	byHand(m)
	token := m.Open(spec)
	chunk, _ := asking(t, m, token, 12)
	header, _ := asking(t, m, token, -1)
	if a := <-chunk; a.err != nil || !bytes.Equal(a.b, standInMute(float64(cuts[12]))) {
		t.Fatalf("the chunk that was asked for: %d bytes, %v", len(a.b), a.err)
	}
	if a := <-header; a.err != nil || !bytes.Equal(a.b, standInHeader()) {
		t.Errorf("the header that was asked for with it: %d bytes, %v", len(a.b), a.err)
	}
	select {
	case <-(<-grew).gone:
	case <-time.After(30 * time.Second):
		t.Error("the converter that takes up more and more memory is still there")
	}
	if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "no sound came of film.mkv from 0:00:36 on") {
		t.Errorf("logged: %q", text)
	}
	running(t, m, token, "it has heard the sound", func(s *session, r *run) bool { return r.heard.Load() == 42500 })
	close(heard)
	if got := inOrder(t, m, token, spec, 13, 14, 15, 16); got != "13- 14- 15+ 16+" {
		t.Errorf("going on from there, with sound from 42.5 seconds on, in chunk 14: %s", got)
	}
}

// On a slow disk it takes long until that much has been read. After fifteen
// seconds a third of it is enough: the part that was asked for was among it.
func TestAConverterThatWaitsForSoundOnASlowDisk(t *testing.T) {
	const mb = 1 << 20
	spec := untouched(standInFilm(t, 20))
	cuts := spec.Grid.Cuts
	grew := make(chan *actor, 9)
	m, _ := stage(t, func(a *actor) {
		n := a.from(spec)
		switch {
		case a.mute():
			a.send(standInMuteHeader(), standInMute(float64(cuts[n])), standInMute(float64(cuts[n+1])))
		case n == 12:
			a.do(toGrow, []byte{40})
			grew <- a
		default:
			a.send(chunksFrom(spec, n)...)
		}
	})
	m.Memory = 110 * mb
	clock := byHand(m)
	token := m.Open(spec)
	got, _ := asking(t, m, token, 12)
	<-grew
	pass(t, m, clock, 14*time.Second)
	waiting(t, m, token, 1, got, "it has read too little, and not for long enough")
	pass(t, m, clock, 2*time.Second)
	if a := <-got; a.err != nil || !bytes.Equal(a.b, standInMute(float64(cuts[12]))) {
		t.Errorf("the chunk that was asked for: %d bytes, %v", len(a.b), a.err)
	}
}

// With a picture that is converted it is not memory that runs out, but
// time: all of it would be converted before any is sent. ffmpeg says how
// far it is, and more than a second past the chunk that was asked for is too
// far: the first of it would have been sent when that chunk began.
func TestAConvertedPictureIsNotKeptWaitingForSound(t *testing.T) {
	spec := standInFilm(t, 20)
	cuts := spec.Grid.Cuts
	far := make(chan *actor, 9)
	m, logged := stage(t, func(a *actor) {
		n := a.from(spec)
		switch {
		case a.mute():
			a.send(standInMuteHeader())
			for k := n; k < len(cuts); k++ {
				a.send(standInMute(float64(cuts[k])))
			}
			a.quit(0)
		case n >= 12:
			a.say("made:40.007\n") // the chunk ends at 39.039
			far <- a
		default:
			a.send(chunksFrom(spec, n)...)
		}
	})
	m.ConvertAhead = 3
	clock := byHand(m)
	token := m.Open(spec)
	got, _ := asking(t, m, token, 12)
	a := <-far
	running(t, m, token, "it has said how far it is", func(s *session, r *run) bool { return r.made.Load() == 40007 })
	pass(t, m, clock, time.Second)
	waiting(t, m, token, 1, got, "not a second past the chunk yet")
	a.say("made:40.049\n")
	if a := <-got; a.err != nil || !bytes.Equal(a.b, standInMute(float64(cuts[12]))) {
		t.Fatalf("the chunk that was asked for: %d bytes, %v", len(a.b), a.err)
	}
	if n := startsOf(m, token); n != 3 {
		t.Errorf("the converter was started %d times, want 3: with the sound, for the header, and without the sound", n)
	}
	if text := logged(); strings.Count(text, "\n") != 1 {
		t.Errorf("logged: %q", text)
	}
	if got := inOrder(t, m, token, spec, 13, 14, 15, 16, 17, 18, 19); got != "13- 14- 15- 16- 17- 18- 19-" {
		t.Errorf("going on from there: %s", got)
	}
	// Back to where there is sound, and there again: nobody waits for it
	// once more.
	before := startsOf(m, token)
	if got := inOrder(t, m, token, spec, 2, 16); got != "2+ 16-" || startsOf(m, token) != before+2 {
		t.Errorf("back, and there again: %s, with %d starts, want 2", got, startsOf(m, token)-before)
	}
}

// The same when nobody has jumped: the film is played through, and its sound
// pauses for minutes. Beside a sound track that lasts to the end of the film,
// ffmpeg waits for that, however long it is (see convertArgs). It has sent
// chunks before; so it is given ten seconds of film and two more, as it would
// give itself, before the pause is taken for what it is. The sound stops in
// the middle of a chunk; that it is heard once more at the start of that one
// does not mean that it goes on.
func TestAConvertedFilmGoesOnWhereItsSoundPauses(t *testing.T) {
	spec := standInFilm(t, 20)
	cuts := spec.Grid.Cuts
	begun := make(chan *actor, 9)
	m, logged := stage(t, func(a *actor) {
		n := a.from(spec)
		switch {
		case a.mute():
			a.sounds(int(cuts[n])+17, int(cuts[n])+900, int(cuts[7])+1500)
			a.send(standInMuteHeader())
			for k := n; k < len(cuts); k++ {
				a.send(standInMute(float64(cuts[k])))
			}
		case n < 8:
			a.send(standInHeader(), standInFragment(float64(cuts[0])), standInFragment(float64(cuts[1])))
			a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[3]+11900)/1000))
			begun <- a
			return
		default:
			a.send(chunksFrom(spec, n)...)
		}
		a.quit(0)
	})
	attentive(m, 8)
	clock := byHand(m)
	token := m.Open(spec)
	if got := inOrder(t, m, token, spec, 0, 1); got != "0+ 1+" {
		t.Fatalf("the start of the film: %s", got)
	}
	got, _ := asking(t, m, token, 2)
	a := <-begun
	pass(t, m, clock, 8*time.Second)
	waiting(t, m, token, 1, got, "less than twelve seconds past the chunk")
	a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[3]+12100)/1000))
	pass(t, m, clock, 2*time.Second)
	if a := <-got; a.err != nil || !bytes.Equal(a.b, standInMute(float64(cuts[2]))) {
		t.Fatalf("the chunk after the sound has stopped: %d bytes, %v", len(a.b), a.err)
	}
	if got := inOrder(t, m, token, spec, 3, 4, 5, 6, 7, 8, 9); got != "3- 4- 5- 6- 7- 8+ 9+" {
		t.Errorf("going on, with sound from 1.5 seconds after the start of chunk 7: %s", got)
	}
	if n := startsOf(m, token); n != 3 {
		t.Errorf("the converter was started %d times, want 3: with the sound, without, and with it again", n)
	}
	if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "from 0:00:06 on") {
		t.Errorf("logged: %q", text)
	}
}

// A disk that is slow to take the chunks keeps the converter waiting. That
// it has made more of the picture meanwhile than has come out of it says
// nothing about the sound.
func TestADiskThatIsSlowToTakeTheChunksCostsNoSound(t *testing.T) {
	spec := standInFilm(t, 20)
	m, logged := stage(t, func(a *actor) {
		a.send(chunks(spec)...)
		a.say("made:60.000\n")
	})
	clock := byHand(m)
	busy, goOn := make(chan struct{}, 9), make(chan struct{})
	m.inChunk = func(r *run, n int) {
		if n == 2 {
			busy <- struct{}{}
			<-goOn
		}
	}
	token := m.Open(spec)
	got, _ := asking(t, m, token, 2)
	<-busy
	running(t, m, token, "it has said how far it is", func(s *session, r *run) bool { return r.made.Load() == 60000 })
	pass(t, m, clock, 5*time.Second)
	close(goOn)
	if a := <-got; a.err != nil || !bytes.Equal(a.b, standInFragment(float64(spec.Grid.Cuts[2]))) {
		t.Errorf("the chunk that was asked for: %d bytes, %v", len(a.b), a.err)
	}
	if n := startsOf(m, token); n != 1 || logged() != "" {
		t.Errorf("the converter was started %d times, want once; logged: %q", n, logged())
	}
}

// 6.1.1 keeps so much of the picture and no more. Then it throws away the
// rest, and says so for each frame. That is not waited with, nor is it for
// the log.
func TestAConverterThatThrowsThePictureAway(t *testing.T) {
	spec := untouched(standInSpec(t))
	m, logged := stage(t, func(a *actor) {
		switch n := a.from(spec); {
		case a.mute():
			a.send(standInMuteHeader(), standInMute(float64(spec.Grid.Cuts[n])), standInMute(float64(spec.Grid.Cuts[n+1])))
		case n >= 6:
			a.say(strings.Repeat("[vost#0:0/copy @ 0x5581] Too many packets buffered for output stream 0:0.\n[vost#0:0/copy @ 0x5581] Error submitting a packet to the muxer\n", 100))
		default:
			a.send(chunksFrom(spec, n)...)
		}
	})
	m.Ahead = 1 // the converter stays by the viewer, so that a jump is one
	token := m.Open(spec)
	if got := inOrder(t, m, token, spec, 0, 7); got != "0+ 7-" {
		t.Errorf("a jump to where there is no sound: %s", got)
	}
	if text := logged(); strings.Count(text, "\n") != 1 || strings.Contains(text, "Too many") {
		t.Errorf("logged: %q", text)
	}
}

// Nobody saw the silence end, so it is taken to go on: a viewer who jumps
// further into it does not wait again for sound that does not come. And if
// there is sound at that place, it is heard before anything is given out, and
// the viewer gets it. From there on there is sound, as far as anybody knows.
func TestAJumpFurtherIntoASilence(t *testing.T) {
	spec := standInFilm(t, 20)
	cuts := spec.Grid.Cuts
	m, logged := stage(t, func(a *actor) {
		n := a.from(spec)
		switch {
		case a.mute():
			if n >= 16 && a.listens() {
				a.sounds(int(cuts[n]) + 20)
				return
			}
			a.send(standInMuteHeader())
			for k := n; k < len(cuts); k++ {
				a.send(standInMute(float64(cuts[k])))
			}
		case n >= 4 && n < 16:
			a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[n]+15000)/1000))
			return
		default:
			a.send(chunksFrom(spec, n)...)
		}
		a.quit(0)
	})
	m.ConvertAhead = 3 // the converter stays by the viewer, so that a jump is one
	token := m.Open(spec)
	starts := 0
	for _, jump := range []struct {
		to     int
		got    string
		starts int
	}{
		{0, "0+", 1},
		{5, "5-", 2},   // with the sound, and without
		{12, "12-", 1}, // without
		{17, "17+", 2}, // without, and with
		{10, "10-", 1}, // without
		{18, "18+", 1}, // with
		{2, "2+", 1},   // with
	} {
		if got := inOrder(t, m, token, spec, jump.to); got != jump.got {
			t.Errorf("a jump to chunk %d: %s, want %s", jump.to, got, jump.got)
		}
		if n := startsOf(m, token) - starts; n != jump.starts {
			t.Errorf("a jump to chunk %d: the converter was started %d times, want %d", jump.to, n, jump.starts)
		}
		starts = startsOf(m, token)
	}
	m.mu.Lock()
	patient := m.sessions[token].patient
	m.mu.Unlock()
	if patient {
		t.Error("the sound of this film is taken to be slow to come")
	}
	if text := logged(); strings.Count(text, "\n") != 1 {
		t.Errorf("logged: %q", text)
	}
}

// A film that has no sound at its start, and the player asks for the header
// and the first two chunks at once. The header comes from further on, where
// there is sound. That there is some there does not mean that anybody has to
// wait for it at the start.
func TestAFilmWhoseSoundBeginsLate(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		cuts := spec.Grid.Cuts
		jumped := make(chan struct{})
		m, _ := stage(t, func(a *actor) {
			n := a.from(spec)
			switch {
			case a.mute():
				select {
				case <-jumped:
					a.sounds(int(cuts[6]) + 1500)
				default: // it has not got that far yet
				}
				a.send(standInMuteHeader())
				for k := n; k < len(cuts); k++ {
					a.send(standInMute(float64(cuts[k])))
				}
			case n < 6 && spec.Convert != nil:
				a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[n]+15000)/1000))
				return
			case n < 6:
				a.do(toGrow, []byte{90})
				return
			default:
				a.send(chunksFrom(spec, n)...)
			}
			a.quit(0)
		})
		attentive(m, 7)
		m.Memory = 80 << 20
		m.Ahead, m.ConvertAhead = 1, 3 // the converter stays by the viewer, so that a jump is one
		token := m.Open(spec)
		got := map[int]<-chan answer{}
		for _, n := range []int{-1, 0, 1} {
			got[n], _ = asking(t, m, token, n)
		}
		for n, want := range map[int][]byte{-1: standInHeader(), 0: standInMute(float64(cuts[0])), 1: standInMute(float64(cuts[1]))} {
			if a := <-got[n]; a.err != nil || !bytes.Equal(a.b, want) {
				t.Errorf("%d: %d bytes that are not what was asked for, or %v", n, len(a.b), a.err)
			}
		}
		if n := startsOf(m, token); n != 3 {
			t.Errorf("the converter was started %d times, want 3: with the sound, in the middle for the header, and without the sound", n)
		}
		// Where the header came from there is sound, and so there is further on.
		close(jumped)
		if got := inOrder(t, m, token, spec, 15); got != "15+" || startsOf(m, token) != 4 {
			t.Errorf("a jump to beyond the middle: %s, with %d starts, want 4", got, startsOf(m, token))
		}
		if got := inOrder(t, m, token, spec, 2, 3, 4, 5, 6, 7, 8); got != "2- 3- 4- 5- 6- 7+ 8+" {
			t.Errorf("back near the start, with sound from chunk 6 on: %s", got)
		}
	}
}

// The sound is there after all, only far behind its picture in the file.
// The converter that listens finds out, and from then on the ones that
// carry the sound are given the time they need: up to a minute of film. If
// nothing has come of it by then, the film goes on without the sound.
func TestSoundThatIsStoredFarBehindItsPicture(t *testing.T) {
	spec := standInFilm(t, 20)
	cuts := spec.Grid.Cuts
	for _, comes := range []bool{true, false} {
		carrier := make(chan *actor, 9)
		m, _ := stage(t, func(a *actor) {
			n := a.from(spec)
			switch {
			case a.mute():
				if a.listens() {
					a.sounds(int(cuts[n])-15, int(cuts[n])+17)
				}
				a.send(standInMuteHeader(), standInMute(float64(cuts[n])))
			case n >= 12:
				a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[13]+12000)/1000))
				carrier <- a
			default:
				a.send(chunksFrom(spec, n)...)
			}
		})
		attentive(m, 12)
		clock := byHand(m)
		token := m.Open(spec)
		got, _ := asking(t, m, token, 12)
		first, second := <-carrier, <-carrier
		if from := second.from(spec); first == second || from != 12 || second.mute() {
			t.Errorf("a converter was started at chunk %d after the sound was heard (without the sound: %v), want 12", from, second.mute())
		}
		pass(t, m, clock, 10*time.Second)
		// (It is the fourth: the second was for the header, the third listened.)
		waiting(t, m, token, 4, got, "twelve seconds past the chunk")
		if comes {
			second.send(chunksFrom(spec, 12)...)
			if a := <-got; a.err != nil || !bytes.Equal(a.b, standInFragment(float64(cuts[12]))) {
				t.Fatalf("the chunk that was asked for: %d bytes, %v", len(a.b), a.err)
			}
			if got := inOrder(t, m, token, spec, 13, 14, 15); got != "13+ 14+ 15+" {
				t.Errorf("going on from there: %s", got)
			}
			continue
		}
		second.say(fmt.Sprintf("made:%.3f\n", float64(cuts[13]+59900)/1000))
		pass(t, m, clock, 2*time.Second)
		waiting(t, m, token, 4, got, "less than a minute past the chunk")
		second.say(fmt.Sprintf("made:%.3f\n", float64(cuts[13]+60100)/1000))
		if a := <-got; a.err != nil || !bytes.Equal(a.b, standInMute(float64(cuts[12]))) {
			t.Fatalf("the chunk that was asked for, without the sound: %d bytes, %v", len(a.b), a.err)
		}
		if got := inOrder(t, m, token, spec, 17); got != "17-" || startsOf(m, token) != 6 {
			t.Errorf("further on: %s, with %d starts, want 6: nobody waits for the sound again", got, startsOf(m, token))
		}
		running(t, m, token, "nobody listens for it", func(s *session, r *run) bool { return !r.listens })
	}
}

// A disk fails for a moment, and ffmpeg takes that for the end of the film:
// it ends as after a job done, having sent nothing that is of any use. That
// is what it does where there is no more sound, too. Which of the two it was
// is found out by the converter that listens. If it happens again, the film
// goes on without the sound, and nobody goes back and forth for ever.
func TestAConverterThatEndsTooSoonDoesNotCostTheSound(t *testing.T) {
	film := standInFilm(t, 20)
	try := func(spec Spec, how string, fails int, want string) {
		cuts := spec.Grid.Cuts
		var tried takes
		m, _ := stage(t, func(a *actor) {
			n := a.from(spec)
			switch {
			case a.mute():
				if a.listens() {
					a.sounds(int(cuts[n]) + 17)
				}
				a.send(standInMuteHeader())
				for k := n; k < len(cuts); k++ {
					a.send(standInMute(float64(cuts[k])))
				}
			case n >= 12 && tried.next("") <= fails:
				dryEnds[how](a, spec)
			default:
				a.send(chunksFrom(spec, n)...)
			}
			a.quit(0)
		})
		attentive(m, 12)
		token := m.Open(spec)
		if got := inOrder(t, m, token, spec, 12, 13, 17); got != want {
			t.Errorf("a converter ends too soon, and %s, %d times: %s, want %s", how, fails, got, want)
		}
		if n := startsOf(m, token); n > 6 {
			t.Errorf("a converter ends too soon, and %s, %d times: %d starts", how, fails, n)
		}
	}
	for _, spec := range []Spec{untouched(film), film} {
		for how := range dryEnds {
			try(spec, how, 1, "12+ 13+ 17+")
		}
		try(spec, "it sends nothing", 99, "12- 13- 17-")
	}
}

// The disk fails for a moment just as the viewer jumps, and ffmpeg ends as
// after a job done, having sent nothing or the picture alone. It also says
// that it could not read on: that has nothing to do with the sound, and the
// film goes on with it. If the disk fails again, the viewer is told so, and
// is not given the picture without the sound.
func TestADiskThatFailsAtAJumpCostsNoSound(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		for how, atTheEnd := range dryEnds {
			var tried takes
			var bad atomic.Bool
			m, _ := stage(t, func(a *actor) {
				n := a.from(spec)
				if n >= 12 && (tried.next("") == 1 || bad.Load()) {
					a.say(unreadable)
					atTheEnd(a, spec)
				} else if a.mute() {
					a.sounds(int(spec.Grid.Cuts[n]) + 17)
					a.send(standInMuteHeader())
					return
				} else {
					a.send(chunksFrom(spec, n)...)
				}
				a.quit(0)
			})
			m.Ahead, m.ConvertAhead = 1, 3 // the converter stays by the viewer, so that a jump is one
			token := m.Open(spec)
			if got := inOrder(t, m, token, spec, 0, 12, 13, 17); got != "0+ 12+ 13+ 17+" {
				t.Errorf("the disk fails for a moment at a jump, and %s: %s", how, got)
			}
			bad.Store(true)
			var told *Trouble
			if b, err := m.Segment(patient(t), token, 14); !errors.As(err, &told) && !bytes.Equal(b, standInFragment(float64(spec.Grid.Cuts[14]))) {
				t.Errorf("the disk fails for good, and %s: %d bytes, %v", how, len(b), err)
			}
		}
	}
}

// That the sound of a film was missed once, where there was some, says
// nothing about the rest of it. Where it pauses later on, it is back after
// the pause.
func TestAPauseAfterTheSoundWasMissedOnce(t *testing.T) {
	film := standInFilm(t, 24)
	for _, spec := range []Spec{untouched(film), film} {
		cuts := spec.Grid.Cuts
		var tried takes
		m, _ := stage(t, func(a *actor) {
			n := a.from(spec)
			pause := n >= 14 && n < 18
			switch {
			case a.mute():
				if pause {
					a.sounds(int(cuts[18]) + 1500)
				} else {
					a.sounds(int(cuts[n]) + 17)
				}
				a.send(standInMuteHeader())
				for k := n; k < len(cuts); k++ {
					a.send(standInMute(float64(cuts[k])))
				}
			case n == 5 && tried.next("") == 1:
			case pause && spec.Convert != nil:
				a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[n+1]+61000)/1000))
				return
			case pause:
				a.do(toGrow, []byte{90})
				return
			default:
				a.send(chunksFrom(spec, n)...)
			}
			a.quit(0)
		})
		attentive(m, 5)
		m.Memory = 80 << 20
		m.Ahead, m.ConvertAhead = 1, 3 // the converter stays by the viewer, so that a jump is one
		token := m.Open(spec)
		if got := inOrder(t, m, token, spec, 5, 15, 16, 17, 18, 19, 20); got != "5+ 15- 16- 17- 18- 19+ 20+" {
			t.Errorf("with a pause from chunk 14 on, and sound again in the middle of chunk 18: %s", got)
		}
	}
}

// Everywhere in this film the sound is stored so far behind its picture that
// a converter with the sound is given up before it comes, as long as nobody
// knows. At one place that has been found out, and not at another where the
// viewer has been before: there it is tried again too.
func TestAPlaceGivenUpInHasteIsTriedAgain(t *testing.T) {
	spec := standInFilm(t, 20)
	cuts := spec.Grid.Cuts
	var carried takes
	m, _ := stage(t, func(a *actor) {
		n := a.from(spec)
		switch {
		case a.listens() && n == 12 && carried.next("listener at 12") == 1:
			a.send(standInMuteHeader(), standInMute(float64(cuts[12])))
		case a.listens():
			a.sounds(int(cuts[n]) + 17)
		case n < 5 || carried.next(fmt.Sprint(n)) > 1:
			a.send(chunksFrom(spec, n)...)
		default:
			a.say(fmt.Sprintf("made:%.3f\n", float64(cuts[n+1]+5000)/1000))
		}
	})
	m.ConvertAhead = 3 // the converter stays by the viewer, so that a jump is one
	token := m.Open(spec)
	if got := inOrder(t, m, token, spec, 12, 5, 6, 12, 13); got != "12- 5+ 6+ 12+ 13+" {
		t.Errorf("a jump, one back, and there again: %s", got)
	}
}

// A chunk that is whole when the sound of its place has just been heard is
// not given out without it. (Here nobody but the one who cuts the chunks
// looks: the other is on its rounds once an hour.)
func TestNoChunkIsGivenWithoutTheSoundThatIsThere(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		cuts := spec.Grid.Cuts
		listener := make(chan *actor, 9)
		var carried takes
		m, _ := stage(t, func(a *actor) {
			n := a.from(spec)
			switch {
			case a.listens():
				a.send(standInMuteHeader(), standInIndex(float64(cuts[n]), false))
				listener <- a
			case n == 12 && carried.next("") == 1:
				straggler(a, spec)
			default:
				a.send(chunksFrom(spec, n)...)
			}
		})
		m.lookEvery = time.Hour
		begun := make(chan struct{}, 99)
		m.inChunk = func(r *run, n int) {
			if r.listens {
				begun <- struct{}{}
			}
		}
		token := m.Open(spec)
		got, _ := asking(t, m, token, 12)
		a := <-listener
		<-begun // the chunk has, and its sound has not been heard yet
		a.sounds(int(cuts[12]) + 17)
		running(t, m, token, "it has heard the sound", func(s *session, r *run) bool { return r.heard.Load() == cuts[12]+17 })
		a.send(standInData(float64(cuts[12])), standInMute(float64(cuts[13])))
		if a := <-got; a.err != nil || !bytes.Equal(a.b, standInFragment(float64(cuts[12]))) {
			t.Errorf("the chunk that was asked for: %d bytes, %v; as it is without the sound: %v", len(a.b), a.err, bytes.Equal(a.b, standInMute(float64(cuts[12]))))
		}
	}
}

// Sound that is said to be in the film, and is found nowhere, or cannot be
// made anything of: the film is played without it, and the log says so.
// Nobody waits for it again and again.
func TestAFilmWhoseSoundIsFoundNowhere(t *testing.T) {
	film := standInSpec(t)
	for how, atTheEnd := range dryEnds {
		for _, spec := range []Spec{untouched(film), film} {
			m, logged := stage(t, hushed(spec, 0, atTheEnd))
			token := m.Open(spec)
			chunk, _ := asking(t, m, token, 6)
			header, _ := asking(t, m, token, -1)
			if a := <-chunk; a.err != nil || !bytes.Equal(a.b, standInMute(float64(spec.Grid.Cuts[6]))) {
				t.Errorf("%s: the chunk that was asked for: %d bytes, %v", how, len(a.b), a.err)
			}
			if a := <-header; a.err != nil || !bytes.Equal(a.b, standInMuteHeader()) {
				t.Errorf("%s: the header is not that of a film without sound: %d bytes, %v", how, len(a.b), a.err)
			}
			if n := startsOf(m, token); n > 4 {
				t.Errorf("%s: the converter was started %d times", how, n)
			}
			before := startsOf(m, token)
			if got := inOrder(t, m, token, spec, 0, 1, 2); got != "0- 1- 2-" || startsOf(m, token) != before+1 {
				t.Errorf("%s: at the start of the film: %s, with %d more starts", how, got, startsOf(m, token)-before)
			}
			if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "no sound was found in film.mkv") {
				t.Errorf("%s: logged: %q", how, text)
			}
		}
	}
}

// putAway waits until everything a stand-in has sent has been put away and
// more is waited for. Only then does the manager ask what it takes up, and on
// a slow disk that can be several looks later.
func putAway(t *testing.T, m *Manager, token string, sent ...[]byte) {
	t.Helper()
	all := int64(len(bytes.Join(sent, nil)))
	running(t, m, token, "what it sent has been put away", func(s *session, r *run) bool {
		return r.took.Load() == all && r.waits.Load()
	})
}

// A film whose picture has next to no key frames is one piece, and ffmpeg
// keeps a piece in memory until it is whole. It is ended before it fills
// the PC's memory, and whoever waits is told.
func TestAFilmThatWouldFillTheMemoryIsGivenUp(t *testing.T) {
	const mb = 1 << 20
	spec := untouched(standInSpec(t))
	spec.AudioTrack = -1
	came := make(chan *actor, 9)
	m, logged := stage(t, func(a *actor) {
		a.send(standInMuteHeader(), standInMute(3003))
		came <- a
	})
	m.Memory = 80 * mb
	byHand(m)
	token := m.Open(spec)
	got, _ := asking(t, m, token, 1)
	a := <-came
	putAway(t, m, token, standInMuteHeader(), standInMute(3003))
	looked(t, m)
	a.do(toGrow, []byte{50})
	looked(t, m)
	waiting(t, m, token, 1, got, "it may take up 80 MB, and has taken 50")
	a.do(toGrow, []byte{50})
	var told *Trouble
	if a := <-got; !errors.As(a.err, &told) || !strings.Contains(told.Say, `"film"`) || !strings.Contains(told.Say, "in its memory") {
		t.Errorf("who waits is told %v (%+v)", a.err, told)
	}
	if text := logged(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "MB of memory") {
		t.Errorf("logged: %q", text)
	}
	if !eventually(func() bool { return m.Running() == 0 }) {
		t.Error("the converter is still there")
	}
}

// What counts is what a converter has taken up since it last sent something,
// not what it needs anyway: also when it sent that at the very moment it was
// looked at, or when this program was still busy with it at the next look
// and could not ask what the converter takes up.
func TestWhatAConverterNeedsAnywayIsNotCounted(t *testing.T) {
	const mb = 1 << 20
	for _, busy := range []bool{true, false} {
		how := map[bool]string{true: "this program was busy with it", false: "it was just being looked at"}[busy]
		spec := untouched(standInSpec(t))
		spec.AudioTrack = -1
		ready, send, sent := make(chan *actor, 9), make(chan struct{}), make(chan struct{}, 9)
		m, _ := stage(t, func(a *actor) {
			a.do(toGrow, []byte{120}) // it needs that much anyway
			ready <- a
			<-send
			a.send(standInMuteHeader(), standInMute(3003))
			sent <- struct{}{}
		})
		m.Memory = 200 * mb
		byHand(m)
		begun, goOn := make(chan struct{}, 9), make(chan struct{})
		if busy {
			m.inChunk = func(r *run, n int) {
				begun <- struct{}{}
				<-goOn
			}
		}
		token := m.Open(spec)
		got, _ := asking(t, m, token, 1)
		a := <-ready
		looked(t, m)
		if busy {
			close(send)
			<-begun
			looked(t, m) // it has sent something, and cannot be asked about
			close(goOn)
		} else {
			// A look needs the manager's lock, and stops here in the middle.
			m.mu.Lock()
			r := m.sessions[token].run
			time.Sleep(20 * m.lookEvery)
			close(send)
			<-sent
			came := eventually(func() bool { return r.took.Load() > 0 })
			m.mu.Unlock()
			if !came {
				t.Fatal("nothing of what was sent has been taken")
			}
		}
		putAway(t, m, token, standInMuteHeader(), standInMute(3003))
		looked(t, m)
		a.do(toGrow, []byte{120})
		looked(t, m)
		waiting(t, m, token, 1, got, how+", and it has taken 120 MB of 200 since")
		a.do(toGrow, []byte{120})
		var told *Trouble
		if a := <-got; !errors.As(a.err, &told) || !strings.Contains(told.Say, "in its memory") {
			t.Errorf("%s: who waits is told %v (%+v)", how, a.err, told)
		}
	}
}

// The same with a real converter, and two films of 48 seconds. In one the
// sound pauses, from 10 seconds to 32. In the other it ends at 10 seconds, but
// for its last bit, which is stored at the end of the file. The viewer opens
// each at 24 seconds: the player asks for the header and two chunks at once.
func TestAFilmOpenedWhereItsSoundIsMissing(t *testing.T) {
	ffmpeg, ffprobe := tools(t)
	for _, film := range []string{"pause", "straggler"} {
		src := source(t, ffmpeg, film)
		plain := Spec{Path: src, Grid: grid(t, ffprobe, src, 48000), VideoCodec: "h264", AudioTrack: 0}
		converted, _ := convertSpec(t, ffprobe, src)
		for _, spec := range []Spec{plain, converted} {
			for _, sound := range []string{"ac3", ""} {
				if (sound == "") == (spec.Convert == nil) == (film == "pause") {
					continue // two of the four will do: with each film the other two
				}
				spec.AudioCopy, spec.AudioCodec = sound != "", sound
				what := fmt.Sprintf("%s, picture converted %v, sound %q", film, spec.Convert != nil, sound)
				m := manager(t, ffmpeg)
				token := m.Open(spec)
				at := spec.Grid.index(24000)
				first, _ := asking(t, m, token, at)
				second, _ := asking(t, m, token, at+1)
				header, _ := asking(t, m, token, -1)
				h, chunks := <-header, []answer{<-first, <-second}
				if h.err != nil {
					t.Fatalf("%s: the header: %v", what, h.err)
				}
				back := spec.Grid.index(32000) + 1 // the first chunk with sound again
				for n := at + 2; n <= back; n++ {
					b, err := m.Segment(patient(t), token, n)
					chunks = append(chunks, answer{b, err})
				}
				all := [][]byte{h.b}
				for i, a := range chunks {
					n := at + i
					if a.err != nil {
						t.Fatalf("%s: chunk %d: %v", what, n, a.err)
					}
					all = append(all, a.b)
					got := inspect(t, ffprobe, joined(t, h.b, a.b))
					frames := fmt.Sprint(int(math.Round(spec.Grid.seconds(n) * 24)))
					starts := float64(spec.Grid.Cuts[n])/1000 + shift
					if got["video"].Packets != frames || math.Abs(f(got["video"].StartTime)-starts) > 0.002 {
						t.Errorf("%s: chunk %d has %s frames from %s s, want %s from %.3f", what, n, got["video"].Packets, got["video"].StartTime, frames, starts)
					}
					if with := f(got["audio"].Packets) > 60; got["audio"].Type != "audio" || with != (n == back && film == "pause") {
						t.Errorf("%s: chunk %d has %s pieces of sound", what, n, got["audio"].Packets)
					}
				}
				decodes(t, ffmpeg, joined(t, all...))
				nothingLeft(t, m, math.MaxInt)
			}
		}
	}
}
