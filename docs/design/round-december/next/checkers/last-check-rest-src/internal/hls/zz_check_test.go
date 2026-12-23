package hls

import (
	"slices"
	"testing"
)

func TestZAskedToEndWhileOpening(t *testing.T) {
	film := standInFilm(t, 20)
	for _, spec := range []Spec{untouched(film), film} {
		for how, end := range map[string]func(a *actor){
			"asked to end while opening (status 0)": func(a *actor) {
				a.say("Error opening input file file:/films/film.mkv.\nExiting normally, received signal 15.\n")
				a.quit(0)
			},
			"killed by a .NET program on Windows, as far as Linux can play it (status 254, nothing said)": func(a *actor) { a.quit(254) },
			"the film is gone (No such file)": func(a *actor) {
				a.say("[in#0 @ 0x55d0a1b2c3d4] Error opening input: No such file or directory\n")
				a.quit(254)
			},
		} {
			var tried takes
			m, _ := stage(t, func(a *actor) {
				if tried.next("") == 1 {
					end(a)
					return
				}
				t.Logf("   take 2 carries sound: %v", slices.ContainsFunc(a.Args, func(x string) bool { return len(x) > 3 && x[:3] == "0:a" })); a.send(chunksFrom(spec, a.from(spec))...); a.quit(0)
			})
			token := m.Open(spec)
			t.Logf("converted %v, %s: %s, %d starts", spec.Convert != nil, how, inOrder(t, m, token, spec, 3, 4, 5), startsOf(m, token))
		}
	}
}
