package subs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
)

// Tools are the two programs this package runs.
type Tools struct {
	FFmpeg, FFprobe string
}

const (
	// indexName is the file that says what a folder holds. It is written
	// last, when everything it lists is in place and complete, so a folder
	// that has one has all of it.
	indexName = "index.json"
	// workName is the folder inside the caller's that ffmpeg writes into.
	// Nothing in it counts until it has been moved out.
	workName = "making"
	// indexVersion is raised when what is written changes in a way an
	// older index does not describe; folders with another number are read
	// as empty and made again.
	indexVersion = 1
)

// ErrNotExtracted means a folder holds no finished result: nothing was
// ever written there, a run was cut short, or files have gone since.
var ErrNotExtracted = errors.New("the subtitles of this film have not been taken out")

// ErrBusy means a run for the same folder is still going.
var ErrBusy = errors.New("the subtitles of this film are being taken out right now")

// ErrNotReadThrough means the film's file could not be read to its end: the
// drive it is on failed or stopped answering, the file changed while it was
// being read (it is still being copied to its place), or it ends before
// there is anything of the film in it. Nothing is kept of such a run. It is
// worth trying again later, when the drive is back or the file has arrived.
//
// (A file that ends before the film does is not a case of this. What there
// is of such a film is taken out, and Result.EndMissing is set.)
var ErrNotReadThrough = errors.New("the film could not be read to its end")

// Each folder has one run at a time: two would write the same files.
var (
	busyMu sync.Mutex
	busy   = map[string]bool{}
)

// Extract reads film through once and writes every subtitle track it can
// use and every font the film carries into dir, which is made if it is not
// there. The files are named by this package (see Track.File and
// Font.File), never after anything the film says. Files with such names
// that an earlier run left in dir are removed; nothing else in it is
// touched.
//
// progress, if not nil, is told how far through the film the reading has
// got, as a whole percentage, each time that number rises; 100 is only
// said once everything is in place. It is called from the goroutine that
// called Extract.
//
// A track whose own data is damaged does not cost the film its other
// tracks: it is left out and marked (Track.Damaged), and the rest is a
// result like any other. Finding it takes several readings of the film
// (see salvage); while those go on, progress is silent until a reading
// gets further than the one before.
//
// When ctx ends, ffmpeg is stopped and nothing is kept. In every case
// where an error is returned the folder has no index, not even that of an
// earlier run, and Load says ErrNotExtracted: a run counts only when ffmpeg
// read the film's file to its end (ErrNotReadThrough if it could not), ended
// well, and every file it was to write is there and complete. (There are two
// exceptions. With ErrBusy the folder is another run's, and what becomes of
// it is that one's matter. And if this PC refuses to remove the earlier
// index, that is the error, and the index is still there.)
//
// A caller that may already have the result asks Load first; Extract
// always does the work.
func Extract(ctx context.Context, tools Tools, film, dir string, progress func(percent int)) (Result, error) {
	return (&extraction{tools: tools, film: film, dir: dir, progress: progress}).run(ctx)
}

type extraction struct {
	tools     Tools
	film, dir string
	progress  func(int)
	// reported is the last percentage that was passed on, so that the next
	// is always higher, also when the film has to be read more than once.
	reported int
	// What was found out about the film's file, in any of the readings of it
	// (see Result, where they are explained).
	endMissing, fileDamaged bool
	missingMs               int64
	// wait is how long is waited for a program or a drive that hangs. Tests
	// set it, so as not to have to wait for minutes.
	wait patience
	// prepared, when set, is called with the working folder when it is
	// ready and ffmpeg has not been started. Only tests set it: it lets
	// them put something in ffmpeg's way.
	prepared func(work string)
}

// job is everything a command line is made of besides the film's path:
// numbers, and words from this package's own lists.
type job struct {
	forms []form // one for each subtitle track, in order; formNone for a track that is left
	fonts []int  // which attachments are written out
	// fontsLeft is how many more might have been fonts and are not taken.
	fontsLeft int
	clock     clock
	// through has the film read to its end even when no track is taken
	// from it, to find out whether it can be.
	through bool
}

// only is the same job for some of the tracks.
func (j job) only(tracks ...int) job {
	few := job{forms: make([]form, len(j.forms)), fonts: j.fonts, clock: j.clock}
	for _, n := range tracks {
		few.forms[n] = j.forms[n]
	}
	return few
}

// plan decides what is taken from a film.
func plan(f inventory) job {
	j := job{}
	if len(f.clocks) > 0 {
		j.clock = f.clocks[0]
	}
	for n, t := range f.tracks {
		form := formOf(t.Codec)
		if n >= maxTracks {
			form = formNone
		}
		j.forms = append(j.forms, form)
	}
	var together int64
	for k, a := range f.attachments {
		switch {
		case !a.mayBeFont():
		case len(j.fonts) < maxFonts && fontFits(a.size, together):
			j.fonts = append(j.fonts, k)
			together += a.size
		default:
			j.fontsLeft++
		}
	}
	return j
}

// outputs is how many subtitle tracks the job writes.
func (j job) outputs() int {
	n := 0
	for _, f := range j.forms {
		if f != formNone {
			n++
		}
	}
	return n
}

// reads says whether the film is read, and not just opened: without a
// track to take out, only its fonts are wanted, and those are written by
// the time reading begins.
func (j job) reads() bool { return j.outputs() > 0 || j.through }

// runs says whether there is anything for ffmpeg to do.
func (j job) runs() bool {
	// ffmpeg wants something to write. With no track to take out, that is
	// the clock alone; with no sound or picture either there is nothing.
	return j.outputs() > 0 || len(j.fonts) > 0 && j.clock.kind != clockNone
}

// files are the names of all that ffmpeg writes for the job.
func (j job) files() (names []string) {
	for _, k := range j.fonts {
		names = append(names, fontFile(k))
	}
	for n, f := range j.forms {
		names = append(names, f.made(n)...)
	}
	return names
}

// args builds the ffmpeg command line for one film. All of it but the
// film's path is made of numbers and of words that are written out here.
//
// It is run with the working folder as its current folder, so every file
// it writes is named by a bare name, and no folder of the PC is in it but
// the film's own.
func (j job) args(film string) []string {
	a := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-nostats", "-y"}
	// Attachments are written as the file is opened, each by its place
	// among them.
	for _, k := range j.fonts {
		a = append(a, "-dump_attachment:t:"+strconv.Itoa(k), fontFile(k))
	}
	// Every time is left as the film has it ("-copyts"). Otherwise ffmpeg
	// counts from the film's first moment of sound or picture, which is a
	// little off zero in most films and hours off in a TV recording, and
	// the subtitles would be on a different clock from the picture they
	// are later laid over.
	a = append(append(a, "-copyts"), onefile.Film(film)...)
	for n, f := range j.forms {
		if f == formNone {
			continue
		}
		track := []string{"-map", "0:s:" + strconv.Itoa(n), "-c", "copy"}
		made := f.made(n)
		if f == formMOV {
			// The captions, and a list of when each is shown.
			a = append(append(a, track...), "-f", "data", made[0])
			a = append(append(a, track...), "-f", "framecrc", made[1])
			continue
		}
		a = append(a, track...)
		switch f {
		case formSUP:
			// ffmpeg would put the pieces of a caption together that a disc
			// has one by one, and when one of them is not whole give what
			// follows the wrong times. That is done here (see discTrack).
			a = append(a, "-fflags", "-autobsf")
		case formMKS:
			// This one is kept as it is, and the film's own title and
			// chapters have no business in a subtitle track.
			a = append(a, "-map_metadata", "-1", "-map_chapters", "-1")
		}
		// A film need not have a track's captions in order of time. ffmpeg
		// moves the time of one that comes too late to that of the one
		// before it, unless told that they are at least to be decoded in
		// the order they are in: that is what giving each a time for that
		// does, all of them long before the film begins. Matroska keeps no
		// such times, and would only move all the others along to make up
		// for them being so early, hence the last option.
		a = append(a, "-bsf", "setts=dts=N-1e9", "-avoid_negative_ts", "0", "-f", "matroska", made[0])
	}
	// The clock: one more output, which is nothing but the time of each
	// piece of sound (or picture) as ffmpeg passes it, one number a line,
	// sent here at once. It says how far the reading has got. ffmpeg's own
	// progress report cannot be used: with "-copyts" it counts from
	// whatever time it happened to see first.
	switch j.clock.kind {
	case clockSound:
		a = append(a, "-map", "0:a:"+strconv.Itoa(j.clock.track))
	case clockPicture:
		a = append(a, "-map", "0:V:"+strconv.Itoa(j.clock.track))
	default:
		return a
	}
	a = append(a, "-c", "copy")
	if !j.reads() {
		a = append(a, "-t", "0") // none of the film needs to be read
	}
	return append(a, "-f", "mkvtimestamp_v2", "-flush_packets", "1", "pipe:1")
}

func (e *extraction) run(ctx context.Context) (res Result, err error) {
	e.reported = -1
	if e.wait == (patience{}) {
		e.wait = usualPatience
	}
	dir, err := filepath.Abs(e.dir)
	if err != nil {
		return Result{}, err
	}
	// Whatever goes wrong, the error does not say where the folder is.
	defer func() {
		if err != nil {
			err = placeless(err, dir)
		}
	}()
	busyMu.Lock()
	if busy[dir] {
		busyMu.Unlock()
		return Result{}, ErrBusy
	}
	busy[dir] = true
	busyMu.Unlock()
	defer func() {
		busyMu.Lock()
		delete(busy, dir)
		busyMu.Unlock()
	}()

	// The index of an earlier run goes first, before the film is so much as
	// looked at. A film that is refused must not be left with what was taken
	// from another one, or from the same one as it was before; and the
	// folder never has an index while the files it lists are being replaced.
	// (If it cannot be removed because there is no such folder, or something
	// else is in its place, there is none.)
	if err := os.Remove(filepath.Join(dir, indexName)); err != nil {
		if _, there := os.Lstat(filepath.Join(dir, indexName)); there == nil {
			return Result{}, err
		}
	}
	if e.tools.FFmpeg == "" {
		return Result{}, errors.New("ffmpeg is not available")
	}
	// ffmpeg is started in another folder, where a path that is not whole
	// would lead somewhere else: the film's, and ffmpeg's own if it was
	// given as a path and not as a bare name to look up.
	film, err := filepath.Abs(e.film)
	if err != nil {
		return Result{}, err
	}
	if filepath.Base(e.tools.FFmpeg) != e.tools.FFmpeg {
		if e.tools.FFmpeg, err = filepath.Abs(e.tools.FFmpeg); err != nil {
			return Result{}, err
		}
	}

	before, err := e.lookAt(ctx, film, true)
	if err != nil {
		return Result{}, err
	}
	e.endMissing = before.lacks != ""
	seen, err := inspect(ctx, e.wait, e.tools.FFprobe, film)
	if err != nil {
		return Result{}, e.forNow(err)
	}
	j := plan(seen)
	res = Result{DurationMs: seen.durationMs, StartMs: seen.startMs, Tracks: seen.tracks, Fonts: []Font{}, FontsLeftOut: j.fontsLeft}
	if res.Tracks == nil {
		res.Tracks = []Track{}
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Result{}, err
	}
	// Whatever a run that was cut short left in the working folder goes too.
	work := filepath.Join(dir, workName)
	if err := removeWork(work); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(filepath.Join(work, "fonts"), 0o700); err != nil {
		return Result{}, err
	}
	defer removeWork(work)
	if e.prepared != nil {
		e.prepared(work)
	}

	if j.runs() {
		err := e.take(ctx, j, seen, film, work, &res)
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		// What was read has to have been one and the same film from
		// beginning to end. While a film is still being copied to its place,
		// its file is there and only part of what is in it. (This comes
		// before whatever went wrong in the reading, which it explains.)
		if after, lerr := e.lookAt(ctx, film, false); lerr != nil {
			return Result{}, lerr
		} else if after.size != before.size || after.changed != before.changed {
			return Result{}, fmt.Errorf("%w: its file changed while it was being read", ErrNotReadThrough)
		}
		if err != nil {
			return Result{}, e.forNow(err)
		}
		res.MissingMs, res.FileDamaged = e.missingMs, e.fileDamaged
	}
	res.EndMissing = e.endMissing
	var ready []string
	for _, t := range res.Tracks {
		if t.Done {
			ready = append(ready, t.File)
		}
	}
	var together int64
	for _, k := range j.fonts {
		a := seen.attachments[k]
		size, is, err := checkFont(filepath.Join(work, filepath.FromSlash(fontFile(k))), a, together)
		if err != nil {
			return Result{}, fmt.Errorf("font %d was not written whole: %w", k, err)
		}
		switch is {
		case fontKept:
			res.Fonts = append(res.Fonts, Font{K: k, File: fontFile(k), Size: size, Name: clip(a.name), Mime: clip(a.mime)})
			ready = append(ready, fontFile(k))
			together += size
		case fontLeftOut:
			res.FontsLeftOut++
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// Everything is moved into place, and only then is the index written.
	// What an earlier run left in the folder goes first.
	if err := os.MkdirAll(filepath.Join(dir, "fonts"), 0o700); err != nil {
		return Result{}, err
	}
	if err := clearOld(dir); err != nil {
		return Result{}, err
	}
	for _, name := range ready {
		if err := os.Rename(filepath.Join(work, filepath.FromSlash(name)), filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			return Result{}, err
		}
	}
	if err := writeIndex(dir, res); err != nil {
		return Result{}, err
	}
	if e.progress != nil {
		e.progress(100)
	}
	return res, nil
}

// forNow makes ErrNotReadThrough of an error that the film can be the cause
// of, if the film's file is not all there. What is wrong may be just that,
// and may be over when the rest has arrived: many MP4 files have the list of
// what is in them at their very end, and cannot be opened before.
func (e *extraction) forNow(err error) error {
	if !e.endMissing || !unexplained(err) {
		return err
	}
	return fmt.Errorf("%w: %s, and nothing can be made of what there is: %w", ErrNotReadThrough, endsTooSoon, err)
}

// fileIs is what a film's file was like when it was looked at.
type fileIs struct {
	size    int64
	changed int64  // when it was last changed, in billionths of a second
	lacks   string // why it cannot be all of the film, if that was asked and is so
}

// lookAt looks at the film's file, before and after it is read. With judge
// set it is also asked whether the file can be all of the film (see
// stopsEarly), and it is an error if the end of it cannot be read. A file
// that is not there, or is no ordinary file, is not judged: ffprobe says
// better what is wrong with it.
func (e *extraction) lookAt(ctx context.Context, film string, judge bool) (fileIs, error) {
	is, err := inTime(ctx, e.wait.look, func(context.Context) (fileIs, error) {
		st, err := os.Stat(film)
		if err != nil || !st.Mode().IsRegular() {
			return fileIs{}, nil
		}
		is := fileIs{size: st.Size(), changed: st.ModTime().UnixNano()}
		if judge {
			if is.lacks = stopsEarly(film); is.lacks == noEnd {
				return is, fmt.Errorf("%w: %s", ErrNotReadThrough, noEnd)
			}
		}
		return is, nil
	})
	if err != nil && ctx.Err() != nil {
		return is, ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("%w: the drive it is on does not answer", ErrNotReadThrough)
	}
	return is, err
}

// take has the film read and writes the file of every track in the working
// folder, and says in res what became of each.
func (e *extraction) take(ctx context.Context, j job, seen inventory, film, work string, res *Result) error {
	damaged, err := e.read(ctx, &j, seen, film, work)
	if err != nil {
		return err
	}
	// ffmpeg says it is done. Each track's file is now written from what it
	// copied, which has to be there and whole. Nothing that is wrong with
	// one track keeps the others from being written.
	for n := range res.Tracks {
		t := &res.Tracks[n]
		f := j.forms[n]
		if f == formNone {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if damaged[n] {
			t.Damaged = true
			continue
		}
		made, err := f.finish(work, n)
		if errors.Is(err, errNotWhole) {
			// ffmpeg ended well, and what it wrote of this track is not
			// whole. That should not happen, so it is not put down to the
			// track before it has happened again, with nothing else going on.
			again := e.convert(ctx, j.only(n), seen, film, work)
			if again == nil {
				made, err = f.finish(work, n)
			} else if !unexplained(again) {
				return again
			}
		}
		if errors.Is(err, errNotWhole) || errors.Is(err, errNotUsable) {
			t.Damaged = true
			continue
		}
		if err != nil {
			return fmt.Errorf("the file of subtitle track %d could not be written: %w", n, err)
		}
		t.File, t.Size, t.Lost, t.Done = f.file(n), made.size, made.lost, true
		t.FirstMs, t.Width, t.Height = made.FirstMs, made.Width, made.Height
		if t.Kind == Picture && t.Width == 0 {
			t.Width, t.Height = madeFor(t.Codec, seen.width, seen.height)
		}
	}
	return nil
}

// ownFile matches the name of every file a finished folder can hold
// besides its index.
var ownFile = regexp.MustCompile(`^(s[0-9]+\.ass|t[0-9]+\.vtt|p[0-9]+\.(sup|mks)|fonts/f[0-9]+)$`)

// clearOld removes the files an earlier run left in a folder: every file
// with a name this package gives, and nothing else. Without this a folder
// that is used again (for a film that has changed, or after this package
// has) would keep tracks and fonts that the new result does not have; and
// a font left lying there would be drawn with, since the program that
// draws styled subtitles takes every font in the folder it is given.
func clearOld(dir string) error {
	for _, sub := range []string{"", "fonts"} {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			if sub != "" {
				name = sub + "/" + name
			}
			if entry.IsDir() || !ownFile.MatchString(name) {
				continue
			}
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeWork removes the working folder and what is in it. On Windows a
// folder can stay in use for a moment after the program that was working
// in it has been stopped, so a refusal is not taken as final at once.
func removeWork(work string) error {
	var err error
	for try := 0; try < 30; try++ {
		if err = os.RemoveAll(work); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

// stopped is a run of ffmpeg that ended badly.
type stopped struct {
	err  error  // how it ended
	said string // its last words, without the film's folder
}

func (s *stopped) Error() string {
	return fmt.Sprintf("the converter stopped before the subtitles were written: %v %s", s.err, s.said)
}

func (s *stopped) Unwrap() error { return s.err }

// unexplained says whether ffmpeg ended in a way that something in the film
// may be the cause of. That is any bad ending but those that say of
// themselves what they come from: a full disk, a file that is not there or
// may not be read, a drive that fails, or being stopped by somebody.
//
// (What the number it ended with says is looked up in saysWhy.)
func unexplained(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		// It did not end by itself: it crashed, which a film can bring
		// about, or it was stopped.
		switch status.Signal() {
		case syscall.SIGSEGV, syscall.SIGABRT, syscall.SIGBUS, syscall.SIGFPE, syscall.SIGILL:
			return true
		}
		return false
	}
	return !saysWhy(exit.ExitCode())
}

// saysWhy says whether the number that ffmpeg ended with is one of those that
// say of themselves what they come from, and that no film can be the cause
// of.
//
// ffmpeg ends with the number of what went wrong. Inside it that is a
// negative number, of which Linux and macOS keep the lowest eight bits and
// Windows all 32: "no space left", -28, comes out as 228 or as 4,294,967,268.
// If this were wrong for one of them, a full disk would be put down to the
// film's subtitles, for good.
func saysWhy(code int) bool {
	// Not there, input or output error, not allowed, file too large, no
	// space, a drive that may not be written to, and over quota.
	for _, reason := range []int{2, 5, 13, 27, 28, 30, 122} {
		if code == 256-reason || uint32(code) == uint32(-reason) {
			return true
		}
	}
	return code == 255 // what it ends with when it is asked to stop
}

// read has ffmpeg read the film for a job. It returns which tracks nothing
// could be made of; ffmpeg's copies of all the others are then in the
// working folder.
//
// What ffmpeg is told to follow the reading by can be at fault itself: a
// recording can announce a sound track and never send any of it, and then
// ffmpeg gives up before it has begun. So when a reading fails, that is
// tried first, by itself, which takes no reading; and if it is so, the next
// best thing is followed, or in the end nothing. j is changed accordingly.
func (e *extraction) read(ctx context.Context, j *job, seen inventory, film, work string) (damaged map[int]bool, err error) {
	for clocks := seen.clocks; ; {
		err = e.convert(ctx, *j, seen, film, work)
		if !unexplained(err) {
			return nil, err
		}
		if j.clock.kind == clockNone {
			break
		}
		clockAlone := job{forms: make([]form, len(j.forms)), clock: j.clock}
		cerr := e.convert(ctx, clockAlone, seen, film, work)
		if cerr == nil {
			break
		}
		if !unexplained(cerr) {
			return nil, cerr
		}
		j.clock, clocks = clock{}, clocks[1:]
		if len(clocks) > 0 {
			j.clock = clocks[0]
		}
		if !j.runs() {
			return nil, err
		}
	}
	if j.outputs() == 0 {
		return nil, err
	}
	return e.salvage(ctx, *j, seen, film, work, err)
}

// salvage is what is done when ffmpeg gave up on a film because something
// in it is damaged. One damaged track can stop the whole pass; ffmpeg has
// no way of leaving just that one out, and what it says does not name the
// track in any form to rely on. So the film is read again for half the
// tracks at a time, and a half that fails is halved again, until each
// damaged track has failed in a reading of its own. Those are returned;
// every other track has by then been written in a reading that ended
// well.
//
// That costs a reading of the film for each try: for one damaged track
// among thirty some eight of them, where trying each track by itself
// would be thirty. It happens once for a film, since the outcome is kept.
//
// A track is only called damaged if the film itself can be read to its
// end. If nothing came out at all, the film is read once more for its
// clock alone; if that fails too, the fault is not a track's, and the
// first error is returned.
func (e *extraction) salvage(ctx context.Context, j job, seen inventory, film, work string, first error) (map[int]bool, error) {
	var all []int
	for n, f := range j.forms {
		if f != formNone {
			all = append(all, n)
		}
	}
	damaged := map[int]bool{}
	through := false // a reading has ended well
	// try reads the film for a group of tracks, and for parts of the group
	// if that fails. fails says the group is already known to fail as a
	// whole. It reports whether every track of the group is in order.
	var try func(group []int, fails bool) (bool, error)
	try = func(group []int, fails bool) (bool, error) {
		// (A single track is always read for, whatever is known: a track
		// is not blamed for what was only seen to go wrong in company.)
		if !fails || len(group) == 1 {
			err := e.convert(ctx, j.only(group...), seen, film, work)
			switch {
			case err == nil:
				through = true
				return true, nil
			case !unexplained(err):
				return false, err
			case len(group) == 1:
				damaged[group[0]] = true
				return false, nil
			}
		}
		half := len(group) / 2
		sound, err := try(group[:half], false)
		if err != nil {
			return false, err
		}
		// If the first half is in order, the second is what fails.
		_, err = try(group[half:], sound)
		return false, err
	}
	if _, err := try(all, true); err != nil {
		return nil, err
	}
	if !through {
		if j.clock.kind == clockNone {
			return nil, first // nothing to tell by how far a reading gets
		}
		none := j.only()
		none.through = true
		if err := e.convert(ctx, none, seen, film, work); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, first
		}
	}
	return damaged, nil
}

// convert runs ffmpeg and follows its clock.
func (e *extraction) convert(ctx context.Context, j job, seen inventory, film, work string) error {
	cmd := exec.Command(e.tools.FFmpeg, j.args(film)...)
	cmd.Dir = work
	hideWindow(cmd)
	// Should anything keep ffmpeg's output open after it has ended, it is
	// not waited for for ever.
	cmd.WaitDelay = e.wait.stop
	said := &heard{reader: seen.format}
	cmd.Stderr = said
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var reachedMs, missingMs int64
	var timed bool
	var passed tally
	files, reported := j.files(), e.reported
	err = e.wait.attend(ctx, cmd, e.wait.most(seen.lengthMs),
		func(say func(int)) {
			reachedMs, missingMs, timed = follow(io.TeeReader(out, &passed), seen, j, reported, say)
		},
		func(percent int) {
			e.reported = percent
			if e.progress != nil {
				e.progress(percent)
			}
		},
		func() int64 { // whether ffmpeg gets anywhere
			total := passed.n.Load() + said.total()
			for _, name := range files {
				if st, err := os.Stat(filepath.Join(work, filepath.FromSlash(name))); err == nil {
					total += st.Size()
				}
			}
			return total
		})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &stopped{err: err, said: pathless(said.String(), film)}
	}
	if err != nil {
		return err
	}
	// ffmpeg ends well even when it could not read the film to its end: it
	// says what stopped it and makes do with what it has, and every file
	// it wrote is in good form as far as it goes. So what it said is
	// looked at.
	found := said.remarks()
	if found.failed != "" {
		return fmt.Errorf("%w: %s", ErrNotReadThrough, pathless(found.failed, film))
	}
	if !j.reads() {
		return nil
	}
	e.endMissing = e.endMissing || found.ended
	if e.endMissing {
		// It was read as far as it goes, and that is a result, if that is
		// anywhere at all.
		if j.clock.kind != clockNone && !timed {
			return fmt.Errorf("%w: there is nothing of the film in its file yet", ErrNotReadThrough)
		}
	} else if length := j.clock.lengthMs; timed && length > 0 && said.String() != "" {
		// ffmpeg's wording for a drive that fails has changed before and will
		// again. So a complaint of any kind counts as that one if the reading
		// also stopped well short of the length of the track it is followed
		// by. (The film's own word for that track is taken, and no more than
		// the film says of itself. Where it says nothing of the track nothing
		// is made of this: a film's length alone can be that of a single
		// stray caption far past its end.)
		//
		// The clock alone is not gone by. A track can be shorter than it says
		// without anything being wrong with the film.
		if seen.durationMs > 0 {
			length = min(length, seen.durationMs)
		}
		if short := length - (reachedMs - seen.startMs); short > max(10000, length/50) {
			return fmt.Errorf("%w: reading stopped %d seconds before the end: %s", ErrNotReadThrough, short/1000, pathless(said.String(), film))
		}
	}
	if found.odd || found.overlong && !e.endMissing {
		e.fileDamaged = true
		// Only now does a stretch that there was nothing of count as missing.
		// Any track can pause in a film that is in good order: sound where
		// two clips were put together of which one has none, a picture while
		// nothing moves. And never in an MP4: that has its times in a place
		// of their own, so that they are all there whatever else is not.
		if !seen.isMP4() {
			e.missingMs = max(e.missingMs, missingMs)
		}
	}
	return nil
}

// follow reads the clock to its end, which is when ffmpeg closes it, and
// says how far through the film it has got, each time that is more than
// what was reported before. The numbers are the times of the film's own
// clock in thousandths of a second. It returns the latest of them, if there
// was one, and how much of the film the clock went past in jumps, because
// there was nothing of the track that is followed. (A jump that is too long
// for that is another matter: see maxHoleMs.)
func follow(out io.Reader, seen inventory, j job, reported int, say func(percent int)) (reachedMs, missingMs int64, timed bool) {
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		ms, err := strconv.ParseInt(strings.TrimSpace(lines.Text()), 10, 64)
		if err != nil {
			continue // the heading
		}
		if !timed || ms > reachedMs {
			if gap := ms - reachedMs; timed && gap > j.clock.gapMs() && gap <= maxHoleMs {
				missingMs += gap
			}
			reachedMs, timed = ms, true
		}
		if !j.reads() || seen.lengthMs <= 0 {
			continue // still read, so that ffmpeg is never kept waiting
		}
		// 100 is kept for "finished and in place".
		if percent := int(min(max((ms-seen.startMs)*100/seen.lengthMs, 0), 99)); percent > reported {
			reported = percent
			say(percent)
		}
	}
	// Whatever is left if a line was too long to be one of these.
	io.Copy(io.Discard, out)
	return reachedMs, missingMs, timed
}

// fontIs is what became of an attachment that was written out.
type fontIs int

const (
	fontNot     fontIs = iota // it is no font
	fontKept                  // it is, and is kept
	fontLeftOut               // it may be, and is not kept: it is not whole, or there is too much of it
)

// checkFont looks at an attachment that was written out. Fonts are kept;
// anything else is removed again, since it was only written to find out.
// together is how large the fonts are that have been kept already.
func checkFont(path string, a attachment, together int64) (size int64, is fontIs, err error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		if a.size > 0 {
			return 0, fontLeftOut, nil
		}
		return 0, fontNot, nil // there was nothing in it
	}
	if err != nil {
		return 0, fontNot, err
	}
	var head [4]byte
	n, _ := io.ReadFull(file, head[:])
	st, err := file.Stat()
	if err == nil {
		err = file.Sync()
	}
	file.Close()
	if err != nil {
		return 0, fontNot, err
	}
	switch {
	// What the file begins with decides. A film's word for it is taken
	// only where the beginning is not one this package knows: there are
	// more kinds of font file than are listed here.
	case st.Size() == 0 && a.size == 0, st.Size() > 0 && !looksLikeFont(head[:n]) && !a.claimsFont():
		return 0, fontNot, os.Remove(path)
	// ffmpeg does not notice when it could not write all of a font.
	case a.size > 0 && st.Size() != a.size, !fontFits(st.Size(), together):
		return 0, fontLeftOut, os.Remove(path)
	}
	return st.Size(), fontKept, nil
}

// index is the file that is written last.
type index struct {
	Version int `json:"version"`
	Result
}

func writeIndex(dir string, res Result) error {
	b, err := json.MarshalIndent(index{Version: indexVersion, Result: res}, "", " ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, indexName+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(dir, indexName))
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Load returns what an earlier Extract left in dir. It answers
// ErrNotExtracted unless the folder holds a finished result with every
// file it lists still there at the length it was written with.
func Load(dir string) (Result, error) {
	path := filepath.Join(dir, indexName)
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 {
		return Result{}, ErrNotExtracted
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Result{}, ErrNotExtracted
	}
	var idx index
	if err := json.Unmarshal(b, &idx); err != nil || idx.Version != indexVersion {
		return Result{}, ErrNotExtracted
	}
	res := idx.Result
	// The index is this package's own, but it is still a file on a disk:
	// a name in it is used only if it is one this package would have given.
	for n, t := range res.Tracks {
		if t.N != n {
			return Result{}, ErrNotExtracted
		}
		if t.File == "" && !t.Done {
			continue
		}
		if f := formOf(t.Codec); f == formNone || t.File != f.file(n) || !t.Done || !sized(dir, t.File, t.Size) {
			return Result{}, ErrNotExtracted
		}
	}
	for _, f := range res.Fonts {
		if f.K < 0 || f.File != fontFile(f.K) || !sized(dir, f.File, f.Size) {
			return Result{}, ErrNotExtracted
		}
	}
	return res, nil
}

// sized says whether a file of the folder is there, at this length.
func sized(dir, name string, size int64) bool {
	st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
	return err == nil && st.Mode().IsRegular() && st.Size() == size
}

// heard is what ffmpeg wrote to its error output: the last part of it, for
// saying what went wrong, and what any of it said about reading the film.
type heard struct {
	reader string // the kind of file that is read, as ffmpeg names it
	mu     sync.Mutex
	n      int64 // how much it was in all
	b      []byte
	cut    bool   // the beginning has been dropped
	line   []byte // the line that is being written
	about  remarks
}

// remarks is what ffmpeg said about the reading of the film.
type remarks struct {
	failed   string // the first line that says it could not be read, or ""
	ended    bool   // the file ends before the film does
	overlong bool   // something in it is longer than what is left of the file
	odd      bool   // something else is wrong with the file
}

// What ffmpeg says, at one place or another, when reading a film fails. The
// first is said by ffmpeg itself whatever the kind of file, with the reason
// after it ("Input/output error", "Connection timed out"); the others by its
// readers of the kinds of file there are.
var readFailures = []string{"error during demuxing", "error retrieving a packet from demuxer", "read error", "input/output error"}

// What its readers of MKV and MP4 files say when the file ends before the
// film does. (Both converters were given such films cut at a hundred places.
// None of the words above came up.)
var earlyEnds = []string{"file ended prematurely", "partial file"}

// What it says, without saying who, when something in a film is longer than
// all that is left of its file: the last thing there is of a film that
// lacks its end, or one whose length is damaged.
const tooLong = "truncating packet of size"

func (h *heard) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.n += int64(len(p))
	h.b = append(h.b, p...)
	if len(h.b) > 4096 {
		h.b, h.cut = h.b[len(h.b)-4096:], true
	}
	// Every line is looked at as it comes by: the one that matters may be
	// followed by more than is kept.
	for _, c := range p {
		if c != '\n' && c != '\r' {
			if len(h.line) < 512 {
				h.line = append(h.line, c)
			}
			continue
		}
		h.look()
	}
	return len(p), nil
}

// look takes in the line that has just been written.
//
// Most of what ffmpeg remarks on says nothing about what it copies: to find
// out what a film holds it tries to decode the beginning of each track, and
// of a recording that begins in the middle of a picture it says a good deal
// then. What counts is what it says as the reader of the film. Such a line
// begins with the name of the kind of file ("[matroska,webm @ "), and with
// the converter that ships with the number of the file too ("[in#0/"). One of
// them is about nothing a viewer would miss: a list of chapters that another
// program took out of an MP4 without the note that it is there.
func (h *heard) look() {
	line := strings.TrimSpace(string(h.line))
	h.line = h.line[:0]
	low := strings.ToLower(line)
	says := func(words string) bool { return strings.Contains(low, words) }
	switch {
	case slices.ContainsFunc(readFailures, says):
		if h.about.failed == "" {
			h.about.failed = line
		}
	case slices.ContainsFunc(earlyEnds, says):
		h.about.ended = true
	case says(tooLong):
		h.about.overlong = true
	case says("referenced qt chapter track not found"):
	case strings.HasPrefix(line, "[in#0"), h.reader != "" && strings.HasPrefix(line, "["+h.reader+" @ "):
		h.about.odd = true
	}
}

// remarks returns what ffmpeg said about the reading of the film.
func (h *heard) remarks() remarks {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.look() // a last line that was not ended
	return h.about
}

func (h *heard) total() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.n
}

func (h *heard) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.b
	if h.cut {
		// Only whole lines: the first is likely cut off at its beginning,
		// and half a path cannot be told from a whole one by pathless.
		_, rest, _ := bytes.Cut(b, []byte("\n"))
		b = rest
	}
	return strings.TrimSpace(string(b))
}

// placeless takes the place of the output folder out of an error's words:
// the folder is somewhere under the home of whoever runs the program, and
// errors are logged and travel in support bundles. What the error is about
// stays readable ("open the subtitle folder/making/s0.ass: ..."), and what
// kind of error it is can still be asked of it.
func placeless(err error, dir string) error {
	words := strings.ReplaceAll(err.Error(), dir, "the subtitle folder")
	for up := filepath.Dir(dir); len(up) > 1 && up != filepath.Dir(up); up = filepath.Dir(up) {
		words = strings.ReplaceAll(words, up, "a folder above the subtitle folder")
	}
	if words == err.Error() {
		return err
	}
	return &reworded{err: err, words: words}
}

// reworded is an error that says what another says in other words.
type reworded struct {
	err   error
	words string
}

func (r *reworded) Error() string { return r.words }
func (r *reworded) Unwrap() error { return r.err }

// pathless takes the folder the film is in out of what ffmpeg said.
// ffmpeg names the file it was given in full; only the file's own name is
// let out of this package, into errors that may be logged or travel in a
// support bundle.
func pathless(text, film string) string {
	text = strings.ReplaceAll(text, film, filepath.Base(film))
	if dir := filepath.Dir(film); len(dir) > 1 {
		// And anything else it names in the same folder.
		text = strings.ReplaceAll(text, dir+string(filepath.Separator), "")
	}
	return text
}
