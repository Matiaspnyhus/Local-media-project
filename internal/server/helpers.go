package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/onefile"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// Besides the converter that makes chunks (package hls), three things start
// helper programs on a viewer's request: taking a subtitle track out of a
// film (ffmpeg reads the whole file), finding where a film can be cut
// (ffprobe jumps through it), and a short look at what a film is made of
// (see filmlooks.go). Without care, every request starts its own, and one
// viewer's browser, or a script signed in as anyone, can start hundreds. So:
//
//   - requests for the same thing share one run;
//   - only a few runs of each kind go at once, and the rest wait;
//   - a search that failed is not tried again on every Play.
//
// Each kind has a limit of its own, so that a film never waits to start
// because two long subtitle jobs are busy. For the two kinds a Play waits
// for, every library has a limit of its own as well (see placesIn).
const (
	maxSubtitleJobs = 2
	maxCutSearches  = 2 // in a library
	// cutSearchLimit is how long one search may take. Nearly every search
	// takes a moment; a long TV recording on a slow disk has to be read
	// through, which can take minutes.
	cutSearchLimit = 20 * time.Minute
	// cutRetryAfter is how long a failed search for a file is remembered.
	cutRetryAfter = 30 * time.Minute
	// maxSubtitleBytes bounds what one subtitle job may hold in memory. A
	// film's subtitles as text are well under a megabyte.
	maxSubtitleBytes = 32 << 20
)

// cutWait is how long a Play call waits for a search before starting the
// film with the plain list of cuts. The search carries on, and the next
// Play of the film finds its result. It is counted from when the search was
// first asked for, so that pressing Play again during a long one does not
// make anyone wait all over again. (A variable so that tests need not wait
// as long.)
var cutWait = 20 * time.Second

// helpers is the state behind the sharing and the limits.
type helpers struct {
	subMu    sync.Mutex
	subJobs  map[string]*subtitleJob // by the kept copy's name
	subSlots chan struct{}

	cutMu    sync.Mutex
	cutRuns  map[string]*cutSearch // by file and stamp
	cutting  map[string]*cutSearch // by file: the one of them that is at the file itself
	cutFails map[string]cutFailure // by file

	// What short looks at films' files have found (see filmlooks.go).
	pictures *filmLooks[hls.PictureFacts]
	insides  *filmLooks[probe.Result]

	placeMu sync.Mutex
	places  map[string]chan struct{} // see placesIn

	// clocks has nothing to do with helper programs. It is kept here with
	// the rest of what the server holds in memory about films being played
	// (see playerClocks).
	clocks playerClocks
	// offers neither (see playOffers).
	offers playOffers

	// convert is what the converter on this PC can do (see convert.go).
	convert *conversion
}

func newHelpers() *helpers {
	return &helpers{
		subJobs: map[string]*subtitleJob{}, subSlots: make(chan struct{}, maxSubtitleJobs),
		cutRuns: map[string]*cutSearch{}, cutting: map[string]*cutSearch{}, cutFails: map[string]cutFailure{},
		// What is in a file is found out here only where it has changed since
		// the library was last looked over, which few have.
		pictures: newFilmLooks[hls.PictureFacts](5000), insides: newFilmLooks[probe.Result](200),
		places:  map[string]chan struct{}{},
		convert: &conversion{},
	}
}

// placesIn is where runs of one kind for the files of one library take their
// turns, most of them at a time. Every library has places of its own because
// libraries tend to lie on disks of their own: two films on a drive that has
// died must not keep a film on another one from its turn.
func (h *helpers) placesIn(library, kind string, most int) chan struct{} {
	h.placeMu.Lock()
	defer h.placeMu.Unlock()
	places := h.places[kind+" "+library]
	if places == nil {
		places = make(chan struct{}, most)
		h.places[kind+" "+library] = places
	}
	return places
}

// subtitleJob is one subtitle being taken out of a film. However many
// viewers ask for it meanwhile, ffmpeg reads the film once, and each of
// them is sent the same text as it comes.
type subtitleJob struct {
	cancel context.CancelFunc

	mu      sync.Mutex
	text    []byte        // what ffmpeg has produced so far
	caption bool          // text holds at least one caption, not just its first line
	done    bool          // ffmpeg is gone; text will not grow
	ok      bool          // text is the whole subtitle
	more    chan struct{} // closed, and replaced, whenever text grows or the job ends
	viewers int           // requests still listening
}

// grew wakes everyone waiting for more text. The caller holds j.mu.
func (j *subtitleJob) grew() {
	close(j.more)
	j.more = make(chan struct{})
}

// keptName is the name a subtitle made by ffmpeg is kept under: which file
// it came from and which subtitle of that file, with the file's size and
// date, so that a file that changes gets a fresh copy.
//
// The last part says how the copy was made. Copies kept by the first
// version could lack lines (see runSubtitleJob) and do not carry it, so
// none of them is used again.
func keptName(fileID, key string, size, mtime int64) string {
	return fmt.Sprintf("%s-%s-%d-%d-r2", fileID, key, size, mtime)
}

// subtitleByFFmpeg converts subtitle track n of path to WebVTT. The result
// is sent while it is being made, since reading a long film through takes
// a while, and kept under name for next time. beside says that path is a
// subtitle file beside a film, and not a film.
//
// The caller has said that a browser may keep the answer for a while. That
// holds for the kept copy, which is whole. An answer that is still being
// made may yet turn out cut short, so a browser is told not to keep it.
//
// When ffmpeg fails, the answer is an error if nothing has been sent yet,
// and is cut off if captions have (see below). It is never a success with
// nothing in it.
func (s *Server) subtitleByFFmpeg(w http.ResponseWriter, r *http.Request, path string, n int, beside bool, name string) {
	dir := filepath.Join(s.dataDir, "cache", "subtitles")
	cached := filepath.Join(dir, name+".vtt")
	if b, err := os.ReadFile(cached); err == nil {
		w.Write(b)
		return
	}
	if s.ffmpeg == "" {
		writeErr(w, http.StatusNotFound, "This subtitle needs the converter, which is not installed.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	job := s.joinSubtitleJob(name, func(ctx context.Context, job *subtitleJob) {
		s.runSubtitleJob(ctx, job, path, n, beside, dir, cached)
	})
	if job == nil {
		writeErr(w, http.StatusServiceUnavailable, "Local Media is shutting down.")
		return
	}
	defer s.leaveSubtitleJob(name, job)
	flusher, _ := w.(http.Flusher)
	sent := 0
	for {
		job.mu.Lock()
		text, caption, done, ok, more := job.text[sent:], job.caption, job.done, job.ok, job.more
		job.mu.Unlock()
		switch {
		case done && !ok && sent == 0:
			// Nothing has been sent, so the answer can still say that it
			// failed. That is why nothing is sent before the first caption:
			// ffmpeg writes the answer's first line ("WEBVTT") the moment it
			// starts, also when it then gives up on the whole subtitle, and
			// sent on at once that line made a success out of every failure.
			writeErr(w, http.StatusInternalServerError, "Could not prepare the subtitle.")
			return
		case done && !ok:
			// Captions have gone out under an answer that said "success",
			// which cannot be taken back. Ending it here would look like a
			// whole subtitle that simply stops. Cutting the connection tells
			// the browser the truth: this did not arrive whole.
			panic(http.ErrAbortHandler)
		case len(text) > 0 && (caption || done):
			if _, err := w.Write(text); err != nil {
				return // this viewer went away
			}
			if flusher != nil {
				flusher.Flush()
			}
			sent += len(text)
			continue
		case done:
			return
		}
		select {
		case <-more:
		case <-r.Context().Done():
			return
		}
	}
}

// joinSubtitleJob adds a viewer to the job that is making the subtitle
// kept under name, starting one if there is none. It returns nil when the
// server is closing.
func (s *Server) joinSubtitleJob(name string, run func(context.Context, *subtitleJob)) *subtitleJob {
	h := s.helpers
	h.subMu.Lock()
	defer h.subMu.Unlock()
	job := h.subJobs[name]
	if job == nil {
		if s.ctx.Err() != nil {
			return nil
		}
		ctx, cancel := context.WithCancel(s.ctx)
		job = &subtitleJob{cancel: cancel, more: make(chan struct{})}
		h.subJobs[name] = job
		s.background.Add(1)
		go func() {
			defer s.background.Done()
			run(ctx, job)
			// Whatever happened, nobody may wait on this job for ever, and
			// the next request must start afresh or find the kept copy.
			job.mu.Lock()
			job.done = true
			job.grew()
			job.mu.Unlock()
			h.subMu.Lock()
			if h.subJobs[name] == job {
				delete(h.subJobs, name)
			}
			h.subMu.Unlock()
			cancel()
		}()
	}
	job.mu.Lock()
	job.viewers++
	job.mu.Unlock()
	return job
}

// leaveSubtitleJob takes a viewer off a job. When the last one leaves an
// unfinished job, the job is stopped: nobody is waiting for it any more.
func (s *Server) leaveSubtitleJob(name string, job *subtitleJob) {
	h := s.helpers
	h.subMu.Lock()
	defer h.subMu.Unlock()
	job.mu.Lock()
	defer job.mu.Unlock()
	job.viewers--
	if job.viewers == 0 && !job.done {
		job.cancel()
		// A request arriving now must not join a job that is being stopped.
		if h.subJobs[name] == job {
			delete(h.subJobs, name)
		}
	}
}

// runSubtitleJob waits for its turn, runs ffmpeg, and collects what it
// writes. A finished subtitle is kept before the viewers are told it is
// finished, so whoever asks next finds the kept copy.
//
// ffmpeg is told not to check how the text is encoded (-sub_charenc_mode
// ignore). Left to check, it throws away every line that is not UTF-8 and
// still reports success: a subtitle saved in the old Western European
// encoding lost each line with an accented letter. Unchecked, every line
// comes out as it went in, and is put right here (see readable).
//
// A subtitle file saved two bytes a letter (UTF-16) is another matter.
// ffmpeg reads one properly only if it is a styled file and has the mark
// at its start that says how it was saved. Without the mark ffmpeg takes
// the file for another kind of file, finds no captions in it, says nothing
// and reports success. So such a file is read here, and ffmpeg is given its
// text in today's encoding to read from its standard input. (Subtitles
// inside a film are never stored that way.)
//
// Whatever ffmpeg says while it works means something went wrong, since it
// is asked to report errors only. When it says something and still ends
// well (a film that is cut short gives up only its first captions), the
// viewers get what there is, but it is not kept: it may lack lines, and a
// kept copy is served from then on.
//
// A subtitle file beside a film in which ffmpeg finds no caption at all has
// been misread in some other way, and that is a failure too: a file is put
// beside a film because it holds captions. A subtitle track inside a film
// may well be empty, and is then kept as it is.
func (s *Server) runSubtitleJob(ctx context.Context, job *subtitleJob, path string, n int, beside bool, dir, cached string) {
	select {
	case s.helpers.subSlots <- struct{}{}:
		defer func() { <-s.helpers.subSlots }()
	case <-ctx.Done():
		return
	}
	from := onefile.Film(path)
	var text []byte
	if beside {
		from = onefile.Captions(path)
		text, _ = orLeave(ctx, func() ([]byte, error) { return twoByteText(path), nil })
		if ctx.Err() != nil {
			return
		}
		if text != nil {
			from = onefile.CaptionText()
		}
	}
	a := append([]string{"-hide_banner", "-nostdin", "-loglevel", "error", "-sub_charenc_mode", "ignore"}, from...)
	cmd := exec.CommandContext(ctx, s.ffmpeg, append(a, "-map", "0:s:"+strconv.Itoa(n), "-f", "webvtt", "pipe:1")...)
	hideWindow(cmd)
	if text != nil {
		cmd.Stdin = bytes.NewReader(text)
	}
	var said firstWords
	cmd.Stderr = &said
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		s.subtitleTrouble(path, "could not be prepared", err.Error())
		return
	}
	buf := make([]byte, 32<<10)
	var rest []byte // the start of a line whose end has not come yet
	tooLong := false
	for {
		k, err := out.Read(buf)
		rest = append(rest, buf[:k]...)
		whole := bytes.LastIndexByte(rest, '\n') + 1
		if err != nil {
			whole = len(rest) // the end: the last line is as whole as it will be
		}
		job.mu.Lock()
		if whole > 0 {
			// Every caption has a line with an arrow between its two times.
			job.caption = job.caption || bytes.Contains(rest[:whole], []byte("-->"))
			job.text = append(job.text, readable(rest[:whole])...)
			rest = rest[whole:]
			job.grew()
		}
		tooLong = len(job.text)+len(rest) > maxSubtitleBytes
		job.mu.Unlock()
		if tooLong {
			cmd.Process.Kill()
		}
		if err != nil || tooLong {
			break
		}
	}
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return // nobody is waiting for it any more, or the program is closing
	case tooLong:
		s.subtitleTrouble(path, "could not be prepared", "they are longer than subtitles can be")
		return
	case err != nil:
		s.subtitleTrouble(path, "could not be prepared", said.orElse(err.Error()))
		return
	case len(job.text) == 0: // (only this function changes the text)
		s.subtitleTrouble(path, "could not be prepared", said.orElse("ffmpeg ended without writing anything"))
		return
	case beside && !job.caption:
		s.subtitleTrouble(path, "could not be prepared", said.orElse("no captions were found in the file"))
		return
	}
	if said.any() {
		s.subtitleTrouble(path, "may lack lines, so they were not kept for next time", said.orElse(""))
	} else {
		job.mu.Lock()
		text := job.text
		job.mu.Unlock()
		s.keepSubtitle(dir, cached, text)
	}
	job.mu.Lock()
	job.ok = true
	job.mu.Unlock()
}

// twoByteText returns, in today's encoding, the text of a subtitle file
// that is saved two bytes a letter, and nil for any other file. The file is
// one the caller has found to be of a size a subtitle file can be.
func twoByteText(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	start := make([]byte, 4096)
	k, _ := io.ReadFull(f, start)
	if _, _, ok := inTwoBytes(start[:k]); !ok {
		return nil
	}
	rest, err := io.ReadAll(io.LimitReader(f, maxSubtitleBytes))
	if err != nil {
		return nil
	}
	return decodeText(append(start[:k], rest...))
}

// firstWords keeps the start of what a helper program says and lets the
// rest go by.
type firstWords struct{ b []byte }

func (f *firstWords) Write(p []byte) (int, error) {
	if room := 2048 - len(f.b); room > 0 {
		f.b = append(f.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// any reports whether the program said anything.
func (f *firstWords) any() bool { return len(bytes.TrimSpace(f.b)) > 0 }

// orElse is what the program said, on one line, or other if it said nothing.
func (f *firstWords) orElse(other string) string {
	if !f.any() {
		return other
	}
	return clip(strings.Join(strings.Fields(string(f.b)), " "), 400)
}

// subtitleTrouble notes in the log that a file's subtitles went wrong. The
// log names the file and never its folder (see pathless); ffmpeg names the
// file by its full path, which is cut down to the name first.
func (s *Server) subtitleTrouble(path, what, why string) {
	name := filepath.Base(path)
	s.log.Printf("the subtitles of %s %s: %s", name, what, s.pathless(strings.ReplaceAll(why, path, name)))
}

// keepSubtitle stores a finished subtitle for next time. The copy is kept
// only if it is whole: every write to it and its close succeeded. A short
// copy (the disk filled up) would be served from then on.
func (s *Server) keepSubtitle(dir, cached string, text []byte) {
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		var tmp *os.File
		if tmp, err = subtitleTemp(dir, "making-*.tmp"); err == nil {
			_, err = tmp.Write(text)
			if cerr := tmp.Close(); err == nil {
				err = cerr
			}
			if err == nil {
				err = os.Rename(tmp.Name(), cached)
			}
			if err != nil {
				os.Remove(tmp.Name())
			}
		}
	}
	if err != nil {
		s.log.Printf("a subtitle could not be kept for next time: %s", s.pathless(err.Error()))
	}
}

// subtitleTemp makes the file a subtitle is written to before it is kept.
// Tests replace it to stand in for a full disk.
var subtitleTemp = os.CreateTemp

// cutSearch is one search for where a film can be cut. Every Play call
// for the file while it runs waits for the same one.
type cutSearch struct {
	asked time.Time     // waiting for it is counted from here (see cutWait)
	film  cutFilm       // set before the search is put in helpers.cutting
	done  chan struct{} // closed when grid and ok are set
	grid  hls.Grid      // the cuts found; when ok is false, the plain list to use instead
	ok    bool

	// ctx ends when the program closes, and when nobody needs what the search
	// finds any more (see aloneAt).
	ctx  context.Context
	stop context.CancelFunc
}

// cutFailure remembers that a search failed for a file as it was then.
type cutFailure struct {
	stamp string
	film  cutFilm
	at    time.Time
	plain hls.Grid // the list to play by meanwhile
}

// cutFilm is what tells whether a list of cuts is about the same film when
// its file has changed.
//
// A file may still be being written when it is played: a programme that is
// being recorded, or a film that is being copied to the disk. It then has
// another size at every Play, and what was found out about it a moment ago
// is about a file that is no more. The fault: every Play of such a film, and
// every change of its sound, had it read through once more, which on a large
// file takes minutes. So:
//
//   - only one search at a time is at a film's file, whatever its size was
//     when it began, and a Play that finds one going on waits for it;
//   - while the file is being written, the list that was found last is used,
//     made longer by what has been added since (see longer). Only when there
//     is twice as much of the film as there was then is it searched anew.
//     All these searches together then read at most twice what one of the
//     finished film does, however often it is played;
//   - what a search that failed left is used in this way only while the file
//     goes on being written (see beingWritten).
type cutFilm struct {
	Head  string `json:"head,omitempty"` // what its file begins with (see headOf)
	Size  int64  `json:"size,omitempty"`
	mtime int64  // the date of its file
}

// grewFrom says that this is the film it was, with more of it there, and not
// yet so much more that it is worth searching anew.
func (f cutFilm) grewFrom(was cutFilm) bool {
	return f.Head != "" && f.Head == was.Head && f.Size >= was.Size && f.Size < 2*was.Size
}

// beingWritten says that the film's file, which has changed since it was as
// it was then, is still being written. A film that is being copied to the disk
// cannot be searched, because the part that is missing has no key frames. Once
// it is there, it can. The fault: the plain list that was left by a search
// during the copying was used for the whole film as well, until the library
// was next looked over. Such a list can end in chunks that are never made, and
// then the film was closed with an error just before its end.
//
// Writing to a file moves its date on, and a program that copies one gives it
// the original's date when it is done. So a date from before the last minute
// says that the file is finished. Windows, though, may leave the date where it
// was for as long as a program has the file open to write to it: a file that
// has grown and kept its date is not finished either.
func (f cutFilm) beingWritten(was cutFilm) bool {
	return f.mtime == was.mtime || time.Since(time.Unix(f.mtime, 0)) < time.Minute
}

// headOf stands for what a file begins with. That stays the same while the
// rest is being written, and is another in every film. It is "" for a file
// that is too short to tell, or cannot be read.
func headOf(closing context.Context, path string) string {
	head, _ := orLeave(closing, func() (string, error) { return readHead(path), nil })
	return head
}

// orLeave does something that waits for the disk a film is on. A read that
// the program makes itself cannot be called off: on a disk that does not
// answer it does not end. ffprobe can be stopped, but there are disks on which
// even that has to wait for the read it is at. So when the program closes
// (when closing ends), do is given a moment to end, and is then left to
// itself. Otherwise the program could not be closed, nor be updated, until the
// disk answered.
//
// What is left may still go on for a while. It must not touch anything of the
// server's.
func orLeave[T any](closing context.Context, do func() (T, error)) (T, error) {
	var none T
	if closing.Err() != nil {
		return none, closing.Err() // nothing new is begun
	}
	type answer struct {
		what T
		err  error
	}
	done := make(chan answer, 1)
	go func() {
		what, err := do()
		done <- answer{what, err}
	}()
	select {
	case a := <-done:
		return a.what, a.err
	case <-closing.Done():
	}
	select {
	case a := <-done:
		return a.what, a.err
	case <-time.After(2 * time.Second):
		return none, closing.Err()
	}
}

// readHead does the reading for headOf. Tests replace it to stand in for a
// disk that does not answer.
var readHead = func(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 64<<10)
	if _, err := io.ReadFull(f, b); err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

// keptCuts is a list of cuts as it is stored.
type keptCuts struct {
	hls.Grid
	cutFilm
}

// longestChunk is the longest chunk a list of cuts may hold and still be
// believed. Chunks are meant to last a few seconds (hls.SegmentSeconds) and
// are cut at key frames, which films have every few seconds. A list with a
// chunk longer than this came from a search that did not find the key
// frames, which has happened for whole kinds of file. Played by such a
// list, a film does not start until the converter has worked through the
// whole chunk, so the plain every-few-seconds list is used instead.
const longestChunk = time.Minute

// usableGrid reports whether a list of cuts is in order and has no
// absurdly long chunk.
func usableGrid(g hls.Grid) bool {
	if !g.Valid() {
		return false
	}
	for i, at := range g.Cuts {
		end := g.EndMs
		if i+1 < len(g.Cuts) {
			end = g.Cuts[i+1]
		}
		if end-at > longestChunk.Milliseconds() {
			return false
		}
	}
	return true
}

// plainGrid is the list of cuts used when a film's key frames could not be
// found: a cut every few seconds. The failed search hands one back that is
// on the film's own clock (a TV recording's clock can start hours in);
// when it could not even tell that much, the clock is taken to start at 0.
func plainGrid(fromSearch hls.Grid, durationMs int64) hls.Grid {
	if fromSearch.Valid() {
		return fromSearch
	}
	return hls.Uniform(durationMs)
}

// longer is a list of cuts for a film of which there is more by now than
// when the list was made. What has been added is cut at even distances, like
// a plain list, but as far apart as the longest chunk so far: a stretch of
// that length has a key frame in it, as far as is known of this film, and a
// chunk without one is promised to the player and never made.
func longer(g hls.Grid, durationMs int64) hls.Grid {
	if !g.Valid() {
		return hls.Uniform(durationMs)
	}
	step := int64(hls.SegmentSeconds * 1000)
	for i := 1; i < len(g.Cuts); i++ {
		step = max(step, g.Cuts[i]-g.Cuts[i-1])
	}
	step = min(step, longestChunk.Milliseconds()/2) // the last chunk may be nearly two of them
	g.EndMs = g.StartMs + max(durationMs, 1000)
	last := len(g.Cuts) - 1
	for last > 0 && g.Cuts[last] >= g.EndMs {
		last-- // a file that is being written may say it is a little shorter than before
	}
	g.Cuts = slices.Clone(g.Cuts[:last+1])
	for at := g.Cuts[last] + step; at+step <= g.EndMs; at += step {
		g.Cuts = append(g.Cuts, at)
	}
	return g
}

// grid returns where a file is cut into chunks, working it out the first
// time the file is played this way. When that cannot be done (or not in
// time for this request) the answer is a cut every few seconds, with which
// the film plays but jumping in it is less exact.
func (s *Server) grid(ctx context.Context, fileID, path string, size, mtime, durationMs int64) hls.Grid {
	stamp := fmt.Sprintf("%d-%d-%d", size, mtime, durationMs)
	var have, text string
	if err := s.db.QueryRow(`SELECT stamp, grid FROM cuts WHERE file_id=?`, fileID).Scan(&have, &text); err == nil && have == stamp {
		var g hls.Grid
		if json.Unmarshal([]byte(text), &g) == nil && usableGrid(g) {
			return g
		}
	}
	h := s.helpers
	h.cutMu.Lock()
	if f, ok := h.cutFails[fileID]; ok && f.stamp == stamp && time.Since(f.at) < cutRetryAfter {
		h.cutMu.Unlock()
		return plainGrid(f.plain, durationMs) // it failed a moment ago; it would fail again
	}
	key := fileID + " " + stamp
	run := h.cutRuns[key]
	if run == nil {
		if s.ctx.Err() != nil {
			h.cutMu.Unlock()
			return hls.Uniform(durationMs)
		}
		run = &cutSearch{asked: time.Now(), film: cutFilm{Size: size, mtime: mtime}, done: make(chan struct{})}
		run.ctx, run.stop = context.WithCancel(s.ctx)
		h.cutRuns[key] = run
		s.background.Add(1)
		go s.findCuts(run, key, fileID, stamp, path, mtime, durationMs)
	}
	enough := run.asked.Add(cutWait)
	h.cutMu.Unlock()
	// The search belongs to no one request: if this viewer gives up, the
	// next Play for the film finds it still running, or finished.
	limit := time.NewTimer(time.Until(enough))
	defer limit.Stop()
	select {
	case <-run.done:
		if run.ok {
			return run.grid
		}
		return plainGrid(run.grid, durationMs)
	case <-ctx.Done():
		return hls.Uniform(durationMs) // nobody is waiting for the answer
	case <-limit.C:
	}
	return s.plainCuts(ctx, path, durationMs) // still searching
}

// plainCuts is the plain list for a film that is still being searched. One
// quick look tells where the film's clock starts, which the list has to
// agree with.
func (s *Server) plainCuts(ctx context.Context, path string, durationMs int64) hls.Grid {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ffprobe := s.ffprobe
	g, _ := orLeave(s.ctx, func() (hls.Grid, error) { return hls.PlainCuts(ctx, ffprobe, path, durationMs), nil })
	return plainGrid(g, durationMs)
}

// findCuts finds the cuts for one state of a file: by the list there is of
// the film already if its file is still being written, and by a search
// otherwise.
func (s *Server) findCuts(run *cutSearch, key, fileID, stamp, path string, mtime, durationMs int64) {
	defer s.background.Done()
	defer run.stop()
	h := s.helpers
	run.film.Head = headOf(run.ctx, path)
	if h.aloneAt(fileID, run) {
		var library string
		var size, date int64
		s.db.QueryRow(`SELECT library_id, size, mtime FROM files WHERE id=?`, fileID).Scan(&library, &size, &date)
		// A file that is as it was when the library was last looked over is
		// finished. Its date alone does not tell: Windows need not move it on
		// while a program still has the file open to write to it.
		if size != run.film.Size || date != mtime {
			run.grid, run.ok = s.cutsSoFar(fileID, run.film, durationMs)
		}
		if !run.ok {
			run.grid, run.ok = s.searchCuts(run.ctx, fileID, library, stamp, path, run.film, durationMs)
		}
	} else {
		run.grid = s.plainCuts(run.ctx, path, durationMs)
	}
	h.cutMu.Lock()
	delete(h.cutRuns, key)
	if h.cutting[fileID] == run {
		delete(h.cutting, fileID)
	}
	h.cutMu.Unlock()
	close(run.done)
}

// aloneAt waits until no other search is at a film's file, and then puts
// this one in its place. It says no when the other one has been going on for
// as long as a Play waits for a search.
//
// A search that began while the film was being copied to the disk is not
// waited for once the film is there, but stopped. On a disk that is busy with
// the copying it can go on for long, it is about a file that is no more, and
// whoever pressed Play meanwhile had to do with a plain list.
func (h *helpers) aloneAt(fileID string, run *cutSearch) bool {
	if run.film.Head == "" {
		return true // there is no telling whether another search is about this film
	}
	for {
		h.cutMu.Lock()
		other := h.cutting[fileID]
		if other == nil || other.film.Head != run.film.Head {
			// (A search for a film that has been replaced since goes on by itself.)
			h.cutting[fileID] = run
			h.cutMu.Unlock()
			return true
		}
		if !run.film.beingWritten(other.film) {
			other.stop()
			h.cutting[fileID] = run
			h.cutMu.Unlock()
			return true
		}
		if other.asked.After(run.asked) && !other.film.beingWritten(run.film) {
			// The other way round: this one was waiting when the film was there.
			h.cutMu.Unlock()
			return false
		}
		enough := other.asked.Add(cutWait)
		h.cutMu.Unlock()
		limit := time.NewTimer(time.Until(enough))
		select {
		case <-other.done:
			limit.Stop()
		case <-limit.C:
			return false
		case <-run.ctx.Done():
			limit.Stop()
			return false
		}
	}
}

// cutsSoFar is the list of cuts for a film whose file is still being
// written, if there is a list from when there was less of it. After a search
// that failed that is the plain one, for as long as the failure is remembered
// and the file goes on being written.
func (s *Server) cutsSoFar(fileID string, film cutFilm, durationMs int64) (hls.Grid, bool) {
	h := s.helpers
	h.cutMu.Lock()
	f, failed := h.cutFails[fileID]
	h.cutMu.Unlock()
	if failed && film.grewFrom(f.film) && film.beingWritten(f.film) && time.Since(f.at) < cutRetryAfter {
		return longer(f.plain, durationMs), true
	}
	var text string
	var kept keptCuts
	if err := s.db.QueryRow(`SELECT grid FROM cuts WHERE file_id=?`, fileID).Scan(&text); err != nil || json.Unmarshal([]byte(text), &kept) != nil {
		return hls.Grid{}, false
	}
	if !film.grewFrom(kept.cutFilm) || !usableGrid(kept.Grid) {
		return hls.Grid{}, false
	}
	return longer(kept.Grid, durationMs), true
}

// searchCuts runs one search, when its turn comes, and stores what it finds.
// Of one that is stopped (see cutSearch) nothing is kept.
func (s *Server) searchCuts(ctx context.Context, fileID, library, stamp, path string, film cutFilm, durationMs int64) (g hls.Grid, ok bool) {
	h := s.helpers
	var err error
	places := h.placesIn(library, "cuts", maxCutSearches)
	select {
	case places <- struct{}{}:
		limited, cancel := context.WithTimeout(ctx, cutSearchLimit)
		ffprobe := s.ffprobe
		g, err = orLeave(ctx, func() (hls.Grid, error) { return hls.FindCuts(limited, ffprobe, path, durationMs) })
		cancel()
		<-places
		if err == nil && !usableGrid(g) {
			err = errors.New("the search did not find the film's key frames")
		}
	case <-ctx.Done():
	}
	if ctx.Err() != nil {
		return g, false
	}
	switch {
	case err == nil:
		if b, merr := json.Marshal(keptCuts{g, film}); merr == nil {
			s.db.Exec(`INSERT INTO cuts(file_id,stamp,grid) VALUES(?,?,?) ON CONFLICT(file_id) DO UPDATE SET stamp=excluded.stamp, grid=excluded.grid`, fileID, stamp, string(b))
		}
	default:
		s.log.Printf("could not find where to cut %s; jumping in it will be less exact: %s", filepath.Base(path), s.pathless(err.Error()))
	}
	h.cutMu.Lock()
	defer h.cutMu.Unlock()
	switch {
	case err == nil:
		delete(h.cutFails, fileID)
	default:
		// Remembered for a while, so that not every Play of this film
		// starts the same doomed search. Old entries go when a new one comes.
		for id, f := range h.cutFails {
			if time.Since(f.at) >= cutRetryAfter {
				delete(h.cutFails, id)
			}
		}
		h.cutFails[fileID] = cutFailure{stamp: stamp, film: film, at: time.Now(), plain: g}
	}
	return g, err == nil
}
