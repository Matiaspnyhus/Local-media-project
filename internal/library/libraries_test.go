package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A folder inside another library folder, or around one, would have every
// film in it twice.
func TestALibraryFolderIsNotInsideAnother(t *testing.T) {
	h := newHouse(t, "Media/Films")
	h.film("Media/Films/Old/One (2001).mkv", "one")
	for _, dir := range []string{"Media/Films 2", "Other", "Media/TV"} {
		os.MkdirAll(h.path(dir), 0o755)
	}
	h.write("a file.mkv", []byte("x"))
	links := os.Symlink(h.path("Media/Films/Old"), h.path("link to old")) == nil &&
		os.Symlink(h.path("Other"), h.path("link to other")) == nil && os.Symlink(h.path("Media"), h.path("link to all")) == nil
	refused := func(folder, says string) {
		t.Helper()
		if _, err := Add(h.d, h.path(folder)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want it refused because %q", folder, err, says)
		}
	}
	refused("Media/Films", "already in the library")
	refused("Media/Films/../Films/", "already in the library")
	refused("Media/Films/Old", "inside “Films”")
	refused("Media", "“Films”, which is in the library already, is inside that folder")
	refused("a file.mkv", "that is a file")
	refused("not there", "cannot be opened")
	if links {
		// By another way it is still the same folder.
		refused("link to old", "inside “Films”")
		refused("link to all", "is inside that folder")
	}

	// While its drive is not there, what the paths say has to do.
	h.move("Media/Films", "unplugged")
	h.look()
	os.MkdirAll(h.path("Media/Films/Old"), 0o755)
	refused("Media/Films", "already in the library")
	refused("Media/Films/Old", "inside “Films”")
	os.RemoveAll(h.path("Media/Films"))
	refused("Media", "is inside that folder")

	// Beside it is not inside it, however alike the names are.
	h.add("Media/Films 2")
	h.add("Media/TV")
	if links {
		id, err := Add(h.d, h.path("link to other"))
		if err != nil {
			t.Fatal(err)
		}
		// A link may lead elsewhere tomorrow. The library has the folder.
		var p string
		h.d.QueryRow(`SELECT path FROM libraries WHERE id=?`, id).Scan(&p)
		if real, _ := filepath.EvalSymlinks(h.path("Other")); p != real {
			t.Errorf("the folder behind the link is stored as %s, want %s", p, real)
		}
		refused("Other", "already in the library")
	}
}

// remove takes a folder out of the library, and checks that nothing on the
// disk was touched.
func (h *house) takeOut(folder string) {
	h.t.Helper()
	before := strings.Join(snapshot(h.root), "\n")
	if err := Remove(h.d, h.libs[folder]); err != nil {
		h.t.Fatal(err)
	}
	if strings.Join(snapshot(h.root), "\n") != before {
		h.t.Error("something in the owner's folders was changed")
	}
	delete(h.libs, folder)
	h.sound()
}

func TestAFolderIsTakenOutAndPutBack(t *testing.T) {
	h := newHouse(t, "Films", "TV")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/Two (2002).mkv", "two")
	h.film("Films/Three (2003).mkv", "three")
	h.film("Films/holiday.mkv", "holiday")
	h.film("Films/Good Show/Good Show S01E01.mkv", "s1e1")
	h.film("Films/Good Show/Good Show S01E02.mkv", "s1e2")
	h.film("TV/Other Show S01E01.mkv", "o1e1")
	h.look()
	h.watch("ann", "Films/One (2001).mkv")
	h.watch("ann", "Films/Good Show/Good Show S01E01.mkv")
	h.watch("ann", "TV/Other Show S01E01.mkv")
	h.stop("ben", "Films/One (2001).mkv", 30)
	h.stop("ben", "Films/holiday.mkv", 12)
	h.watch("ben", "Films/Two (2002).mkv")
	h.watch("ann", "Films/Three (2003).mkv")

	h.takeOut("Films")
	h.shows("Other Show 1x1")
	h.finds("one", 0)
	h.finds("good", 0)
	if err := Remove(h.d, "no such folder"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("taking out a folder that is not in the library: %v", err)
	}

	// While it is out, one film gets another name, another a better copy,
	// and a third one goes.
	h.move("Films/holiday.mkv", "Films/Greece/holiday 2019.mkv")
	h.film("Films/Two (2002).mkv", "two, a better copy")
	h.move("Films/Three (2003).mkv", "three.mkv")
	h.add("Films")
	h.look()
	h.shows("One (2001); Two (2002); holiday (2019); Good Show 1x1; Good Show 1x2; Other Show 1x1")
	h.marked(map[string]string{
		"ann Films/One (2001).mkv":                 "watched",
		"ben Films/One (2001).mkv":                 "at 30",
		"ben Films/Greece/holiday 2019.mkv":        "at 12",
		"ben Films/Two (2002).mkv":                 "watched",
		"ann Films/Two (2002).mkv":                 "",
		"ann Films/Good Show/Good Show S01E01.mkv": "watched",
		"ann Films/Good Show/Good Show S01E02.mkv": "",
		"ann TV/Other Show S01E01.mkv":             "watched",
	})
	// The one that is still away is not forgotten either, and can turn up
	// in the other folder just as well.
	h.move("three.mkv", "TV/Three again.mkv")
	h.look()
	h.marked(map[string]string{"ann TV/Three again.mkv": "watched"})

	// Taken out while its drive is away.
	h.move("TV", "unplugged")
	h.look()
	h.takeOut("TV")
	h.move("unplugged", "TV")
	h.add("TV")
	h.look()
	h.marked(map[string]string{"ann TV/Three again.mkv": "watched", "ann TV/Other Show S01E01.mkv": "watched"})

	// What a viewer says about a film counts, also for what was put aside:
	// it must not come back the next time.
	h.takeOut("TV")
	h.copy("TV/Three again.mkv", "Films/Three (2003).mkv", true)
	h.look()
	h.marked(map[string]string{"ann Films/Three (2003).mkv": "watched"})
	if err := SetWatched(h.d, "ann", h.item("Films/Three (2003).mkv"), false); err != nil {
		t.Fatal(err)
	}
	h.add("TV")
	h.look()
	h.marked(map[string]string{"ann Films/Three (2003).mkv": "", "ann TV/Other Show S01E01.mkv": "watched"})
}

// A folder is taken out before the fingerprints of its films have been
// taken: they are new, or a first version has stored them. It comes back
// under another name.
func TestAFolderTakenOutBeforeItsFilmsHaveAFingerprint(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/Two (2002).mkv", "two")
	h.film("Films/Three (2003).mkv", "three")
	h.write("Films/tiny.mkv", []byte("next to nothing"))
	h.look()
	for _, f := range []string{"One (2001)", "Two (2002)", "Three (2003)", "tiny"} {
		h.watch("ann", "Films/"+f+".mkv")
	}
	h.d.Exec(`UPDATE files SET fingerprint='', print_size=-1, print_mtime=-1`)
	h.takeOut("Films")
	h.move("Films", "New drive/Films")
	h.film("New drive/Films/Two (2002).mkv", "another film of that name")
	h.move("New drive/Films/Three (2003).mkv", "New drive/Films/Three/Three (2003).mkv")
	h.add("New drive/Films")
	h.look()
	h.marked(map[string]string{
		"ann New drive/Films/One (2001).mkv":         "watched",
		"ann New drive/Films/Two (2002).mkv":         "",
		"ann New drive/Films/Three/Three (2003).mkv": "", // nothing tells that it is the same
		"ann New drive/Films/tiny.mkv":               "",
	})
}

// While its folder is out, an episode gets a better copy, or the episodes
// get other numbers. Which it was shows by where the old copy is now: a copy
// of it in another library folder says nothing.
func TestAnEpisodeThatChangedWhileItsFolderWasOut(t *testing.T) {
	h := newHouse(t, "Backup", "TV")
	h.film("TV/Good Show S01E01.mkv", "s1e1")
	h.film("TV/Good Show S01E02.mkv", "s1e2")
	h.film("TV/Good Show S01E03.mkv", "s1e3")
	h.look()
	h.watch("ann", "TV/Good Show S01E01.mkv")
	h.watch("ann", "TV/Good Show S01E02.mkv")
	h.copy("TV/Good Show S01E01.mkv", "Backup/holiday.mkv", true)
	h.look()
	h.takeOut("Backup")
	h.takeOut("TV")
	h.film("TV/Good Show S01E01.mkv", "s1e1, a better copy")
	h.move("TV/Good Show S01E03.mkv", "TV/Good Show S01E04.mkv")
	h.move("TV/Good Show S01E02.mkv", "TV/Good Show S01E03.mkv")
	h.film("TV/Good Show S01E02.mkv", "one that was left out")
	h.add("Backup")
	h.look("Backup")
	h.add("TV")
	h.look()
	h.marked(map[string]string{
		"ann Backup/holiday.mkv":      "watched",
		"ann TV/Good Show S01E01.mkv": "watched",
		"ann TV/Good Show S01E02.mkv": "",
		"ann TV/Good Show S01E03.mkv": "watched",
		"ann TV/Good Show S01E04.mkv": "",
	})
}

// A film can be in two library folders, as one item with two copies or as
// two items. What was watched of it counts for the copy that stays.
func TestAFilmThatIsInAnotherFolderToo(t *testing.T) {
	h := newHouse(t, "Films", "Old")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/Good Show S01E05.mkv", "s1e5")
	h.look("Films")
	h.watch("ann", "Films/One (2001).mkv")
	h.copy("Films/One (2001).mkv", "Old/one, a copy.mkv", true)
	h.copy("Films/Good Show S01E05.mkv", "Old/Good Show/Season 1/Good Show 1x06.mkv", true)
	h.look()
	h.shows("One (2001) [2]; Good Show 1x5; Good Show 1x6")
	h.watch("ben", "Films/Good Show S01E05.mkv")

	h.takeOut("Films")
	h.shows("one, a copy; Good Show 1x6")
	h.finds("copy", 1)
	h.marked(map[string]string{
		"ann Old/one, a copy.mkv":                       "watched",
		"ben Old/Good Show/Season 1/Good Show 1x06.mkv": "watched",
		"ann Old/Good Show/Season 1/Good Show 1x06.mkv": "",
	})
	h.takeOut("Old")
	h.shows("")
	if n := count(t, h.d, `SELECT count(*) FROM items`); n != 0 {
		t.Errorf("%d items are left of an empty library", n)
	}
}

func TestAFolderThatHasMoved(t *testing.T) {
	ctx := context.Background()
	h := newHouse(t, "Films", "TV")
	for _, n := range []string{"One (2001)", "Two (2002)", "Three (2003)", "Four (2004)", "Five (2005)"} {
		h.film("Films/"+n+"/"+n+".mkv", n)
	}
	h.look()
	h.watch("ann", "Films/One (2001)/One (2001).mkv")
	id := h.libs["Films"]
	state := func() string {
		f := h.folder("Films")
		rel, _ := filepath.Rel(h.root, f.Path)
		return f.Name + " at " + filepath.ToSlash(rel)
	}
	const all = "Five (2005); Four (2004); One (2001); Three (2003); Two (2002)"

	// The wrong place: nothing of it is there.
	h.film("Elsewhere/Six (2006).mkv", "six")
	if c, err := MoveTo(ctx, h.d, id, h.path("Elsewhere"), true); !errors.Is(err, ErrNotTheSame) || c != (Comparison{5, 0}) {
		t.Errorf("a folder with other films: %+v %v", c, err)
	}
	os.MkdirAll(h.path("TV/Films"), 0o755)
	for folder, says := range map[string]string{"TV/Films": "inside “TV”", "nowhere": "cannot be opened"} {
		if _, err := MoveTo(ctx, h.d, id, h.path(folder), true); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", folder, err, says)
		}
	}
	if _, err := MoveTo(ctx, h.d, "no such folder", h.path("Elsewhere"), true); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("a folder that is not in the library: %v", err)
	}
	if state() != "Films at Films" {
		t.Errorf("after being refused: %s", state())
	}

	// Part of it: only if the owner says so.
	h.copy("Films/One (2001)/One (2001).mkv", "Half/One (2001).mkv", false)
	if c, err := MoveTo(ctx, h.d, id, h.path("Half"), false); !errors.Is(err, ErrFewFound) || c != (Comparison{5, 1}) || state() != "Films at Films" {
		t.Errorf("a folder with one of five films: %+v %v, now %s", c, err, state())
	}

	// All of it, in a folder with another name. While it was gone the
	// library waited.
	h.move("Films", "New drive/All my films")
	h.look()
	h.shows("~" + strings.ReplaceAll(all, "; ", "; ~"))
	if c, err := MoveTo(ctx, h.d, id, h.path("New drive/All my films"), false); err != nil || c != (Comparison{5, 5}) {
		t.Fatalf("the folder under its new name: %+v %v", c, err)
	}
	if res := h.look(); res.Added+res.Moved+res.Missing != 0 || state() != "All my films at New drive/All my films" {
		t.Errorf("looking through it: %+v, now %s", res, state())
	}
	h.shows(all)

	// The folder above it was chosen: every path is another now.
	h.d.Exec(`UPDATE libraries SET name='Ours' WHERE id=?`, id)
	if _, err := MoveTo(ctx, h.d, id, h.path("New drive"), false); err != nil {
		t.Fatal(err)
	}
	if res := h.look(); res.Added+res.Missing != 0 || res.Moved != 5 || state() != "Ours at New drive" {
		t.Errorf("looking through the folder above: %+v, now %s (a name that was chosen stays)", res, state())
	}
	h.shows(all)
	var mark string
	h.d.QueryRow(`SELECT i.title FROM progress p JOIN items i ON i.id=p.item_id WHERE p.user_id='ann' AND p.played=1`).Scan(&mark)
	if mark != "One" {
		t.Errorf("watched: %q", mark)
	}

	// It works while the old place is still there, too: the films were
	// copied to a bigger drive. And one of five is enough if the owner
	// insists.
	h.copy("New drive/All my films/One (2001)/One (2001).mkv", "Big/One (2001).mkv", true)
	if c, err := MoveTo(ctx, h.d, id, h.path("Big"), true); err != nil || c != (Comparison{5, 1}) {
		t.Errorf("%+v %v", c, err)
	}
	if res := h.look(); res.Missing != 4 {
		t.Errorf("%+v", res)
	}
	h.shows("One (2001)")
}

// On Windows a drive does not always get the letter it had. This pretends
// that it is Windows: the folders E and F are drives, and each of them has
// the serial number that is said here.
func TestADriveWithAnotherLetter(t *testing.T) {
	h := newHouse(t, "E/Media/Films")
	h.film("E/Media/Films/One (2001).mkv", "one")
	h.film("E/Media/Films/Two (2002).mkv", "two")
	h.film("E/Media/Films/Three (2003).mkv", "three")
	root := h.root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real // as the library has it
	}
	letter := func(l string) string { return filepath.Join(root, l) + string(filepath.Separator) }
	connected := map[string]string{"E": "0A1B2C3D"}
	oldDrives, oldOf := drives, driveOf
	defer func() { drives, driveOf = oldDrives, oldOf }()
	drives = func() ([]drive, error) {
		var out []drive
		for l, serial := range connected {
			out = append(out, drive{letter(l), serial})
		}
		return out, nil
	}
	driveOf = func(p string) string {
		for _, l := range []string{"E", "F"} {
			if strings.HasPrefix(p, letter(l)) {
				return letter(l)
			}
		}
		return ""
	}
	at := func() string {
		f := h.folder("E/Media/Films")
		rel, _ := filepath.Rel(root, f.Path)
		return filepath.ToSlash(rel) + " " + f.serial + " " + f.AwayWhy
	}
	h.look()
	h.watch("ann", "E/Media/Films/One (2001).mkv")
	if at() != "E/Media/Films 0A1B2C3D " {
		t.Fatalf("after the first look: %s", at())
	}
	const all = "One (2001); Three (2003); Two (2002)"
	const away = "~One (2001); ~Three (2003); ~Two (2002)"
	marked := func() {
		t.Helper()
		if n := count(t, h.d, `SELECT count(*) FROM progress p JOIN items i ON i.id=p.item_id WHERE p.played=1 AND i.title='One'`); n != 1 {
			t.Error("what was watched is lost")
		}
	}

	// Another drive has been given E, and holds a folder of the same name
	// with something else in it. The right one is not connected.
	h.move("E", "in the drawer")
	h.film("E/Media/Films/Party (2020).mkv", "party")
	connected["E"] = "99999999"
	for range 2 {
		h.look()
		h.shows(away)
	}
	if at() != "E/Media/Films 0A1B2C3D "+Another {
		t.Errorf("with another drive under its letter: %s", at())
	}

	// Now it is plugged in and gets F. (This is also what the quick
	// question finds that is asked every few seconds.)
	h.move("in the drawer", "F")
	connected["F"] = "0A1B2C3D"
	if away, err := StillAway(context.Background(), h.d, h.libs["E/Media/Films"]); away || err != nil {
		t.Errorf("still away: %v %v", away, err)
	}
	if res := h.look(); res.Added+res.Moved+res.Missing != 0 || res.Total != 3 {
		t.Errorf("under its new letter: %+v", res)
	}
	h.shows(all)
	marked()
	if at() != "F/Media/Films 0A1B2C3D " {
		t.Errorf("under its new letter: %s", at())
	}

	// The films were copied to a new drive, which was given the letter of
	// the old one: that is the library now.
	h.move("F", "worn out")
	h.film("F/readme.txt", "x")
	for _, n := range []string{"One (2001)", "Two (2002)", "Three (2003)"} {
		h.copy("worn out/Media/Films/"+n+".mkv", "F/Media/Films/"+n+".mkv", false)
	}
	connected["F"] = "77777777"
	h.look()
	h.shows(all)
	marked()
	if at() != "F/Media/Films 77777777 " {
		t.Errorf("on a new drive: %s", at())
	}

	// The list of drives fails: then it goes by the letter, as before.
	good := drives
	drives = func() ([]drive, error) { return nil, errors.New("no") }
	if res := h.look(); res.Away != "" || res.Missing != 0 {
		t.Errorf("without the list of drives: %+v", res)
	}
	drives = good

	// Somebody has added the folder again under its new letter, without
	// waiting. The old entry stays away; it does not get in the way.
	h.move("E", "party drive")
	h.move("F", "E")
	delete(connected, "F")
	connected["E"] = "77777777"
	if _, err := Add(h.d, h.path("E/Media/Films")); err != nil {
		t.Fatal(err)
	}
	if res := h.look(); res.Away != Gone || res.Missing != 0 {
		t.Errorf("the old entry: %+v", res)
	}
	if at() != "F/Media/Films 77777777 gone" {
		t.Errorf("the old entry: %s", at())
	}
}

func TestWhatAFolderIsCalled(t *testing.T) {
	names := map[string]string{filepath.FromSlash("/srv/films"): "films", string(filepath.Separator): "This computer"}
	if runtime.GOOS == "windows" {
		names = map[string]string{`D:\Films`: "Films", `D:\`: "Drive D:"}
	}
	for p, want := range names {
		if got := nameOf(p); got != want {
			t.Errorf("%s is called %q, want %q", p, got, want)
		}
	}
}
