package hls

import (
	"bytes"
	"testing"
)

// Stretches of a film that have no sound.

// hushed directs the stand-in for a film whose sound ends before chunk
// from. Started there or later with the sound, ffmpeg reads to the end of
// the film, and what it then sends depends on the sound; see dryEnds.
func hushed(spec Spec, from int, atTheEnd func(a *actor)) func(a *actor) {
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
			atTheEnd(a)
		}
		a.quit(0)
	}
}

// dryEnds is what ffmpeg has been seen to do when it was started with the
// sound where there is none any more, once it has read to the end.
var dryEnds = map[string]func(a *actor){
	"it sends nothing": func(a *actor) {},
	// With sound it converts: all the rest as one fragment, and a header.
	"it sends the picture in one piece": func(a *actor) {
		a.send(standInHeader(), standInMute(20000))
	},
	// With AC-3 sound it passes on: the beginning of a header.
	"it cannot write the header": func(a *actor) {
		a.send(box("ftyp", []byte("isom"), u32(512), []byte("isomiso6mp41")), u32(0), []byte("moov"))
		a.say("[mp4 @ 0x5581] Cannot write moov atom before AC3 packets. Set the delay_moov flag to fix this.\n")
	},
}

// Somebody opens a film at a place where its sound has already ended: the
// player asks for the header and for one chunk, or two, at the same moment.
// All of it is given: the chunks, with the picture alone, and the header of
// the film as it is, with the sound in it, for when the viewer goes back.
func TestAFilmOpenedWhereItsSoundHasEnded(t *testing.T) {
	film := standInSpec(t)
	for how, atTheEnd := range dryEnds {
		for _, spec := range []Spec{untouched(film), film} {
			for _, order := range [][]int{{-1, 7, 8}, {8, 7, -1}, {7, -1}, {-1, 7}} {
				m, logged := stage(t, hushed(spec, 6, atTheEnd))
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
			}
		}
	}
}
