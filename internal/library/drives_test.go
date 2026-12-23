package library

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pretendWindows makes drives of the folders E, F and G. The map it returns
// says which of them are connected, and with which serial number.
func pretendWindows(t *testing.T, h *house) map[string]string {
	t.Helper()
	root := h.root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real // as the library has it
	}
	letter := func(l string) string { return filepath.Join(root, l) + string(filepath.Separator) }
	connected := map[string]string{}
	oldDrives, oldOf := drives, driveOf
	t.Cleanup(func() { drives, driveOf = oldDrives, oldOf })
	drives = func() (out []drive, _ error) {
		for l, serial := range connected {
			out = append(out, drive{letter(l), serial})
		}
		return out, nil
	}
	driveOf = func(p string) string {
		for _, l := range []string{"E", "F", "G"} {
			if strings.HasPrefix(p, letter(l)) {
				return letter(l)
			}
		}
		return ""
	}
	return connected
}

// evening is what the program does by itself in the first minutes: it asks
// after the folders that are away, and looks through those that are back.
func (h *house) evening(folders ...string) {
	h.t.Helper()
	for _, name := range folders {
		if h.folder(name).AwaySince == 0 {
			continue
		}
		if away, err := StillAway(context.Background(), h.d, h.libs[name]); err != nil {
			h.t.Fatal(err)
		} else if !away {
			h.look(name)
		}
	}
}

// where says where a library folder is, on which drive, and why it is away.
func (h *house) where(name string) string {
	h.t.Helper()
	root := h.root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	f := h.folder(name)
	rel, _ := filepath.Rel(root, f.Path)
	return strings.TrimSpace(filepath.ToSlash(rel) + " " + f.serial + " " + f.AwayWhy)
}

// Two USB drives with a library folder of the same name each are plugged in
// the other way round, and Windows gives each the letter the other had.
func TestTwoDrivesThatExchangedTheirLetters(t *testing.T) {
	h := newHouse(t, "E/Films", "F/Films")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("E/Films/Two (2002).mkv", "two")
	h.film("F/Films/Three (2003).mkv", "three")
	h.film("F/Films/Four (2004).mkv", "four")
	connected := pretendWindows(t, h)
	connected["E"], connected["F"] = "11111111", "22222222"
	h.look()
	h.watch("ann", "E/Films/One (2001).mkv")
	h.watch("ben", "F/Films/Three (2003).mkv")

	// Both are unplugged over night.
	h.move("E", "bag 1")
	h.move("F", "bag 2")
	clear(connected)
	h.look()
	h.shows("~Four (2004); ~One (2001); ~Three (2003); ~Two (2002)")

	h.move("bag 1", "F")
	h.move("bag 2", "E")
	connected["E"], connected["F"] = "22222222", "11111111"
	h.evening("E/Films", "F/Films")
	h.shows("Four (2004); One (2001); Three (2003); Two (2002)")
	if a, b := h.where("E/Films"), h.where("F/Films"); a != "F/Films 11111111" || b != "E/Films 22222222" {
		t.Errorf("the two folders are at %q and %q", a, b)
	}
	h.libs["E/Films"], h.libs["F/Films"] = h.libs["F/Films"], h.libs["E/Films"] // (by where they are now)
	h.marked(map[string]string{"ann F/Films/One (2001).mkv": "watched", "ben E/Films/Three (2003).mkv": "watched"})
	if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Total != 4 {
		t.Errorf("a look after that: %+v", res)
	}

	// And while they are plugged in, without a look in between.
	h.move("E", "x")
	h.move("F", "E")
	h.move("x", "F")
	connected["E"], connected["F"] = "11111111", "22222222"
	if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Total != 4 {
		t.Errorf("after they were exchanged once more: %+v", res)
	}
	h.shows("Four (2004); One (2001); Three (2003); Two (2002)")
}

// The same with one film that is on both of them. It is no reason to take
// the one drive for a copy of the other.
func TestTwoDrivesWithAFilmInCommon(t *testing.T) {
	h := newHouse(t, "E/Films", "F/Films")
	for _, drive := range []string{"E", "F"} {
		h.film(drive+"/Films/Both (2000).mkv", "on both")
		for _, n := range []string{"1", "2", "3"} {
			h.film(drive+"/Films/Only "+drive+n+" (2001).mkv", drive+n)
		}
	}
	connected := pretendWindows(t, h)
	connected["E"], connected["F"] = "11111111", "22222222"
	h.look()
	h.move("E", "x")
	h.move("F", "E")
	h.move("x", "F")
	connected["E"], connected["F"] = "22222222", "11111111"
	if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Total != 8 {
		t.Errorf("after they exchanged their letters: %+v", res)
	}
	if a, b := h.where("E/Films"), h.where("F/Films"); a != "F/Films 11111111" || b != "E/Films 22222222" {
		t.Errorf("the two folders are at %q and %q", a, b)
	}
}

// The films of two library folders on one drive were copied to a new one,
// which has the letter now. The old one is still connected, under another:
// the library is on the new one from now on, all of it.
func TestANewDriveWhileTheOldOneIsConnected(t *testing.T) {
	h := newHouse(t, "E/Films", "E/TV")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("E/Films/Two (2002).mkv", "two")
	h.film("E/TV/Good Show S01E01.mkv", "s1e1")
	connected := pretendWindows(t, h)
	connected["E"] = "11111111"
	h.look()
	h.move("E", "F")
	for _, p := range []string{"Films/One (2001).mkv", "Films/Two (2002).mkv", "TV/Good Show S01E01.mkv"} {
		h.copy("F/"+p, "E/"+p, true)
	}
	connected["E"], connected["F"] = "22222222", "11111111"
	if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Total != 3 {
		t.Errorf("%+v", res)
	}
	if a, b := h.where("E/Films"), h.where("E/TV"); a != "E/Films 22222222" || b != "E/TV 22222222" {
		t.Errorf("the two folders are at %q and %q", a, b)
	}
}

// Three that went round: each has the letter of the next.
func TestThreeDrivesThatExchangedTheirLetters(t *testing.T) {
	h := newHouse(t, "E/Films", "F/Films", "G/Films")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("F/Films/Two (2002).mkv", "two")
	h.film("G/Films/Three (2003).mkv", "three")
	connected := pretendWindows(t, h)
	connected["E"], connected["F"], connected["G"] = "11111111", "22222222", "33333333"
	h.look()
	h.move("G", "x")
	h.move("F", "G")
	h.move("E", "F")
	h.move("x", "E")
	connected["F"], connected["G"], connected["E"] = "11111111", "22222222", "33333333"
	for range 2 {
		h.look()
		h.evening("E/Films", "F/Films", "G/Films")
	}
	h.shows("One (2001); Three (2003); Two (2002)")
	if a, b, c := h.where("E/Films"), h.where("F/Films"), h.where("G/Films"); a != "F/Films 11111111" || b != "G/Films 22222222" || c != "E/Films 33333333" {
		t.Errorf("the folders are at %q, %q and %q", a, b, c)
	}
}

// One of two drives is in the drawer, and a stick has the letter of the
// other. That one gets the letter the one in the drawer usually has.
func TestADriveThatGetsTheLetterOfOneInTheDrawer(t *testing.T) {
	h := newHouse(t, "E/Films", "F/Films")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("F/Films/Three (2003).mkv", "three")
	connected := pretendWindows(t, h)
	connected["E"], connected["F"] = "11111111", "22222222"
	h.look()
	h.watch("ben", "F/Films/Three (2003).mkv")
	h.move("F", "drawer")
	h.move("E", "F")
	h.film("E/Holiday/a.jpg", "a stick with photos")
	connected["E"], connected["F"] = "33333333", "11111111"
	h.look()
	h.evening("E/Films", "F/Films")
	h.shows("One (2001); ~Three (2003)")
	if at := h.where("E/Films"); at != "F/Films 11111111" {
		t.Errorf("the drive that is there: %s", at)
	}
	if at := h.where("F/Films"); at != "E/Films 22222222 "+Another {
		t.Errorf("the one in the drawer: %s", at)
	}
	// It comes out of the drawer, and gets a letter nobody had.
	h.move("drawer", "G")
	connected["G"] = "22222222"
	h.evening("E/Films", "F/Films")
	h.shows("One (2001); Three (2003)")
	if at := h.where("F/Films"); at != "G/Films 22222222" {
		t.Errorf("out of the drawer: %s", at)
	}
	if n := count(t, h.d, `SELECT count(*) FROM progress p JOIN items i ON i.id=p.item_id WHERE p.played=1 AND i.title='Three'`); n != 1 {
		t.Error("what was watched is lost")
	}
}

// The films were copied to a new, larger drive and put into folders on the
// way. It is given the letter of the old one, which goes into the drawer.
func TestANewDriveWithTheFilmsPutInOrder(t *testing.T) {
	h := newHouse(t, "E/Films")
	for _, name := range []string{"One (2001)", "Two (2002)", "Three (2003)"} {
		h.film("E/Films/"+name+".mkv", name)
	}
	connected := pretendWindows(t, h)
	connected["E"] = "11111111"
	h.look()
	h.watch("ann", "E/Films/One (2001).mkv")
	h.move("E", "drawer")

	// First somebody else's stick has that letter, with other films.
	h.film("E/Films/Party (2020).mkv", "party")
	connected["E"] = "99999999"
	h.look()
	if at := h.where("E/Films"); at != "E/Films 11111111 "+Another {
		t.Errorf("with somebody else's stick: %s", at)
	}
	h.shows("~One (2001); ~Three (2003); ~Two (2002)")
	// It is gone through once, and not again every few seconds.
	var walks atomic.Int32
	faulty(t, func(p string) error {
		if strings.HasSuffix(p, "Party (2020).mkv") {
			walks.Add(1)
		}
		return nil
	})
	for range 3 {
		if away, err := StillAway(context.Background(), h.d, h.libs["E/Films"]); !away || err != nil {
			t.Error("the stick is taken for the drive with the films", err)
		}
	}
	if n := walks.Load(); n != 0 {
		t.Errorf("the stick was gone through %d more times", n)
	}
	h.move("E", "somebody else's")

	for _, name := range []string{"One (2001)", "Two (2002)", "Three (2003)"} {
		h.film("E/Films/"+name+"/"+name+".mkv", name)
	}
	connected["E"] = "22222222"
	h.evening("E/Films") // (within seconds, that is, and without a word from the owner)
	h.shows("One (2001); Three (2003); Two (2002)")
	h.marked(map[string]string{"ann E/Films/One (2001)/One (2001).mkv": "watched"})
	if at := h.where("E/Films"); at != "E/Films 22222222" {
		t.Errorf("on the new drive: %s", at)
	}
}

// All films on a stick were replaced on another PC. It comes back with
// another letter: it is still the same stick, and the same folder.
func TestAStickWithOtherFilmsAndAnotherLetter(t *testing.T) {
	h := newHouse(t, "E/Films")
	h.film("E/Films/One (2001).mkv", "one")
	h.film("E/Films/Two (2002).mkv", "two")
	connected := pretendWindows(t, h)
	connected["E"] = "0A1B2C3D"
	h.look()
	h.move("E", "F")
	h.remove("F/Films/One (2001).mkv")
	h.remove("F/Films/Two (2002).mkv")
	h.film("F/Films/Three (2003).mkv", "three")
	delete(connected, "E")
	h.look()
	h.shows("~One (2001); ~Two (2002)")
	connected["F"] = "0A1B2C3D"
	h.evening("E/Films")
	h.shows("Three (2003)")
	if at := h.where("E/Films"); at != "F/Films 0A1B2C3D" {
		t.Errorf("under its new letter: %s", at)
	}
}

// Whether a drive is back is asked every few seconds for as long as it is
// unplugged. That must not read all the files of its folder each time.
func TestAskingWhetherADriveIsBackReadsNoFiles(t *testing.T) {
	h := newHouse(t, "E/Films")
	h.film("E/Films/One (2001).mkv", "one")
	connected := pretendWindows(t, h)
	connected["E"] = "11111111"
	h.look()
	h.move("E", "drawer")
	connected["C"] = "00000001"
	delete(connected, "E")
	h.look()
	folders, err := folderRows(h.d)
	if err != nil {
		t.Fatal(err)
	}
	why, err := folders[h.libs["E/Films"]].locate(context.Background(), h.d, folders, false, func() ([]*entry, error) {
		t.Error("the files were read from the database, and its drive is not there")
		return nil, nil
	})
	if why != Gone || err != nil {
		t.Errorf("%q %v", why, err)
	}
}

// One library folder's drive hangs. That keeps nobody from adding another,
// from saying where one is now, or from taking the dead one out, and the
// library folders are not held while the drive is asked.
func TestChangingTheFoldersWhileADriveHangs(t *testing.T) {
	was := apartPatience
	apartPatience = 300 * time.Millisecond
	defer func() { apartPatience = was }()
	h := newHouse(t, "Dead", "Here")
	h.film("Dead/One (2001).mkv", "one")
	h.film("Here/Two (2002).mkv", "two")
	h.look()
	h.film("New/Three (2003).mkv", "three")
	h.copy("Here/Two (2002).mkv", "Here now/Two (2002).mkv", true)
	released := make(chan struct{})
	var asked atomic.Int32
	dead := h.folder("Dead").Path
	faulty(t, func(p string) error {
		if p == dead || strings.HasPrefix(p, dead+string(filepath.Separator)) {
			asked.Add(1)
			<-released
		}
		return nil
	})
	defer func() { close(released); nothingStuck(t) }()
	held := false
	change := func(do func() error) error {
		held = true
		before := asked.Load()
		err := do()
		if asked.Load() != before {
			t.Error("a drive was asked while the library folders were held")
		}
		return err
	}
	within := func(what string, do func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- do() }()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: no answer while another folder's drive hangs", what)
		}
	}
	ctx := context.Background()
	within("adding a folder", func() error { _, err := AddWith(ctx, h.d, h.path("New"), change); return err })
	within("saying where one is now", func() error {
		c, err := MoveToWith(ctx, h.d, h.libs["Here"], h.path("Here now"), false, change)
		if c != (Comparison{1, 1}) {
			t.Errorf("found: %+v", c)
		}
		return err
	})
	if !held || asked.Load() != 1 {
		t.Errorf("the folders were held: %v; the dead drive was asked %d times, want once", held, asked.Load())
	}
	// What the paths say is still checked.
	if _, err := AddWith(ctx, h.d, h.path("Dead"), change); err == nil {
		t.Error("a folder that does not answer was added twice")
	}
	within("taking out the dead folder", func() error { return Remove(h.d, h.libs["Dead"]) })
}

// The folder that the owner adds answers once, and then its drive falls
// silent. That is held against no other drive: their films can still be
// played.
func TestAddingAFolderWhoseDriveFallsSilentMeanwhile(t *testing.T) {
	was := apartPatience
	apartPatience = 300 * time.Millisecond
	t.Cleanup(func() { apartPatience = was })
	h := newHouse(t, "Good", "Fine")
	h.film("Good/One (2001).mkv", "one")
	h.film("Fine/Two (2002).mkv", "two")
	h.look()
	h.film("New/Three (2003).mkv", "three")
	p := h.path("New")
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	answers, asked := make(chan struct{}), atomic.Int32{}
	faulty(t, func(q string) error {
		if q == p && asked.Add(1) > 1 {
			<-answers
		}
		return nil
	})
	AddWith(context.Background(), h.d, h.path("New"), atOnce) // (it may go through or not)
	for _, name := range []string{"Good", "Fine"} {
		h.look(name)
		if f := h.folder(name); f.AwayWhy != "" {
			t.Errorf("%s is away (%s), and nothing is the matter with it", name, f.AwayWhy)
		}
	}
	h.shows("One (2001); Two (2002)")
	close(answers)
	nothingStuck(t)
}

// Whole drives are library folders, and are called after their letters. The
// letters are exchanged, and the names with them: whoever takes one of the two
// out must not take out the other.
func TestTheNameOfAWholeDriveFollowsItsLetter(t *testing.T) {
	was := nameOf
	t.Cleanup(func() { nameOf = was })
	nameOf = func(p string) string { // E/whole stands for all of the drive E:
		if filepath.Base(p) == "whole" {
			return "Drive " + filepath.Base(filepath.Dir(p)) + ":"
		}
		return was(p)
	}
	h := newHouse(t, "E/whole", "F/whole", "G/Films")
	h.film("E/whole/One (2001).mkv", "one")
	h.film("F/whole/Two (2002).mkv", "two")
	h.film("G/Films/Three (2003).mkv", "three")
	connected := pretendWindows(t, h)
	connected["E"], connected["F"], connected["G"] = "11111111", "22222222", "33333333"
	h.look()
	h.move("E", "x")
	h.move("F", "E")
	h.move("x", "F")
	connected["E"], connected["F"] = "22222222", "11111111"
	h.look()
	for was, is := range map[string]string{"E/whole": "Drive F:", "F/whole": "Drive E:", "G/Films": "Films"} {
		if f := h.folder(was); f.Name != is {
			t.Errorf("the folder that was at %s is called %q now, want %q", was, f.Name, is)
		}
	}
	h.shows("One (2001); Three (2003); Two (2002)")
}

// The drive with the films is in the drawer, and a stick with one of them, in
// a folder of the same name, has its letter. That is not the drive.
func TestAStickWithOneOfTheFilms(t *testing.T) {
	h := newHouse(t, "E/Films")
	for _, n := range []string{"One (2001)", "Two (2002)", "Three (2003)", "Four (2004)", "Five (2005)"} {
		h.film("E/Films/"+n+".mkv", n)
	}
	connected := pretendWindows(t, h)
	connected["E"] = "11111111"
	h.look()
	h.watch("ann", "E/Films/Two (2002).mkv")
	h.move("E", "drawer")
	h.film("E/Films/One (2001).mkv", "One (2001)")
	connected["E"] = "99999999"
	h.look()
	h.shows("~Five (2005); ~Four (2004); ~One (2001); ~Three (2003); ~Two (2002)")
	if at := h.where("E/Films"); at != "E/Films 11111111 "+Another {
		t.Errorf("with the stick: %s", at)
	}
	h.move("E", "stick")
	h.move("drawer", "F")
	delete(connected, "E")
	connected["F"] = "11111111"
	h.evening("E/Films")
	h.shows("Five (2005); Four (2004); One (2001); Three (2003); Two (2002)")
	if at := h.where("E/Films"); at != "F/Films 11111111" {
		t.Errorf("out of the drawer: %s", at)
	}
}
