package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Addresses of both kinds are taken out of the log before it goes into the
// support file. What only looks like an address stays.
func TestAddressesAreTakenOut(t *testing.T) {
	for in, want := range map[string]string{
		"failed sign-in from 192.0.2.7":                           "failed sign-in from [address]",
		"failed sign-in from 2001:db8:bad:0::a1":                  "failed sign-in from [address]",
		"failed sign-in from fe80::1c2f:9aff:fe3e:1%wlan0":        "failed sign-in from [address]",
		"dial tcp [fe80::1%Wi-Fi]:443: connect: refused":          "dial tcp [[address]]:443: connect: refused",
		"dial tcp [2001:DB8::1]:443: i/o timeout":                 "dial tcp [[address]]:443: i/o timeout",
		"from 2001:0db8:0000:0000:0000:0000:0000:0001 to ::1":     "from [address] to [address]",
		"::ffff:192.0.2.7 again":                                  "[address] again",
		"the last was 2001:db8::1. The one before, 2001:db8::2:":  "the last was [address]. The one before, [address]:",
		"peer:2001:db8::1 gone, 2001:db8:1:: too":                 "peer:[address] gone, [address] too",
		"http://[2001:db8::5]:8177/items, http://192.0.2.7:8177/": "http://[[address]]:8177/items, http://[address]:8177/",
		"key abcdefghijklmnopqrstuvwxyz0123456789 end":            "key [removed] end",
		// These stay as they are.
		"2026-12-23T20:15:00Z scan: 3 video files, 1 new": "",
		"00:01:02.500 --> 00:01:04.000":                   "",
		"std::string, chrono::abc and Track::Error":       "",
		"[in#0 @ 0x55d4af39cb00] a :: b, 16:9:1, 1:2:3":   "",
		`C:\Films\Film (2015).mkv: not found`:             "",
		"Show: Part 1: The Beginning":                     "",
	} {
		if want == "" {
			want = in
		}
		if got := string(redact([]byte(in))); got != want {
			t.Errorf("%q\nbecame %q\nwant   %q", in, got, want)
		}
	}
}

// The names of the people who sign in are taken out wherever they stand as a
// word, and so are the names of accounts on the PC.
func TestNamesAreTakenOut(t *testing.T) {
	e := newEnv(t)
	c := e.setup()
	for _, name := range []string{"Kim", "Åse Bø", "J Ørn-Lie"} {
		if w := e.do("POST", "/api/people", remote, c, map[string]string{"name": name, "password": "a first password"}); w.Code != 200 {
			t.Fatalf("adding a person: %d %s", w.Code, w.Body)
		}
	}
	clean, err := e.s.scrubber()
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"Kim and kim, KIM's and Kims":              "[name] and [name], [name]'s and [name]",
		"Åse Bøs birthday, ÅSE_BØ.mp4, åse-film":   "[name] [name] birthday, [name]_[name].mp4, [name]-film",
		"Ørn Lie 2019 (J).mkv":                     "[name] [name] 2019 (J).mkv",
		"Kimono, Akim and Kim2 are something else": "",
		"The Matrix (1999).mkv":                    "",
		"Et flott år – 100 % gøy.mkv":              "",
		"broken \xff\xfe bytes":                    "",
	} {
		if want == "" {
			want = in
		}
		if got := clean.name(in); got != want {
			t.Errorf("%q\nbecame %q\nwant   %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`open C:\Users\Some Person\AppData\Local\x: denied`:                   `open C:\Users\[name]\AppData\Local\x: denied`,
		`"C:\\Users\\Some Person\\AppData" is gone`:                           `"C:\\Users\\[name]\\AppData" is gone`,
		"/home/someone could not be read, see also a/b":                       "/home/[name] could not be read, see also a/b",
		"/Users/someone/Movies/Film.mkv":                                      "/Users/[name]/Movies/Film.mkv",
		"Kim, from 2001:db8::1 or 192.0.2.7, with " + strings.Repeat("x", 32): "[name], from [address] or [address], with [removed]",
	} {
		if got := clean.text(in); got != want {
			t.Errorf("%q\nbecame %q\nwant   %q", in, got, want)
		}
	}
	// With nobody there is nothing to take out, and nothing goes wrong.
	if got := (scrubber{}).name("Kim"); got != "Kim" {
		t.Errorf("without names: %q", got)
	}
}

// Everything that goes into the support file goes through that.
func TestTheSupportFileNamesNobodyAndNoAddress(t *testing.T) {
	e := newEnv(t)
	if err := os.WriteFile(filepath.Join(e.media, "Kims birthday (2019).mp4"), []byte("film"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.media, "Åses Boat (2018).mp4"), []byte("film"), 0o644); err != nil {
		t.Fatal(err)
	}
	owner := e.setup()
	for _, name := range []string{"Kim", "Åse Bø"} {
		if w := e.do("POST", "/api/people", remote, owner, map[string]string{"name": name, "password": "a first password"}); w.Code != 200 {
			t.Fatalf("adding a person: %d %s", w.Code, w.Body)
		}
	}
	kim := e.signInAs("Kim", "a first password", "Some Player/7")
	// A film that would not play, told of by a player that says whose it is;
	// a wrong password from a device with an address of the longer kind; an
	// error that names folders; and titles that were not found online.
	e.do("POST", "/api/client-events", remote, kim, map[string]string{"kind": "play-failed", "itemId": e.firstItem(owner, "Kims birthday"),
		"detail": "Kim's player gave up on http://[2001:db8::5]:8177/ after 20:15:00"})
	for i := range e.s.events.events {
		e.s.events.events[i].UserAgent = "Some Player/7 (Kims iPhone)"
	}
	e.do("POST", "/api/login", "[2001:db8:bad:0::a1]:50000", nil, map[string]string{"name": "kim", "password": "not the password"})
	e.s.Note("update not installed: open %s: Access is denied.", `C:\Users\Livia Example\AppData\Local\LocalMedia\localmedia.exe`)
	e.s.lookupErr.Store("lookup example.org on [fe80::1%Wi-Fi 2]:53: Kim is offline")
	if _, err := e.s.db.Exec(`UPDATE items SET lookup_state=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.db.Exec(`INSERT INTO device_reports(session_id, caps, user_agent, updated_at)
		SELECT id, '{}', 'Kims Browser/5', 1 FROM sessions WHERE TRUE ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	files := bundleFiles(t, e.do("GET", "/api/support-bundle", remote, owner, nil))
	for _, name := range []string{"info.json", "not-found-online.json", "playback-problems.json", "devices.json", "log.txt", "README.txt"} {
		text, ok := files[name]
		if !ok {
			t.Errorf("the support file has no %s", name)
		}
		for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !inWord(r) }) {
			switch word {
			case "kim", "kims", "åse", "åses", "bø", "livia":
				t.Errorf("%s names somebody (%q):\n%s", name, word, text)
			}
		}
		for _, bad := range []string{"2001:", "fe80:", "Wi-Fi]"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s holds an address:\n%s", name, text)
			}
		}
	}
	// What helps is still there.
	for name, want := range map[string][]string{
		"playback-problems.json": {"play-failed", "[name] birthday (2019).mp4", "gave up on http://[[address]]:8177/ after 20:15:00", "Some Player/7"},
		"not-found-online.json":  {"movie: [name] birthday (2019)", "movie: [name] Boat (2018)"},
		"devices.json":           {"[name] Browser/5"},
		"info.json":              {"lookup example.org on [[address] 2]:53: [name] is offline"},
		"log.txt":                {"failed sign-in from [address]", `open C:\Users\[name]\AppData\Local\LocalMedia\localmedia.exe: Access is denied.`, "Z client event play-failed"},
		"README.txt":             {"network addresses", "names of the\r\npeople who sign in"},
	} {
		for _, w := range want {
			if !strings.Contains(files[name], w) {
				t.Errorf("%s lacks %q:\n%s", name, w, files[name])
			}
		}
	}
}

// The log is cut to its last part, which must not begin with half a line:
// half an address is not known for one.
func TestTheEndOfTheLogBeginsWithAWholeLine(t *testing.T) {
	e := newEnv(t)
	for range 20 {
		e.s.Note("failed sign-in from %s", "2001:db8:1234:5678:9abc:def0:1234:5678")
	}
	whole := string(e.s.log.tail(1 << 20))
	if strings.Count(whole, "failed sign-in from [address]\n") != 20 {
		t.Fatalf("the whole log:\n%s", whole)
	}
	for size := int64(100); size < 180; size++ {
		got := string(e.s.log.tail(size))
		if got != "" && !strings.HasPrefix(got, "20") || strings.Contains(got, "5678") || !strings.HasSuffix(whole, got) {
			t.Fatalf("the last %d bytes of the log:\n%s", size, got)
		}
	}
}
