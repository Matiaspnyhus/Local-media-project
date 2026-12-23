package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// This file is about the short looks at a film's file that a Play waits for:
// what its picture is like, before it is converted (see pictureFacts), and
// what is in the file at all, where it has changed since the library
// inspected it (see insideNow).
//
// Each is a few short reads by ffprobe, so it takes a moment, except on a
// disk that has to wake up first or does not answer at all. So:
//
//   - every Play that needs a look while it runs waits for the same one, and
//     what it finds is kept for as long as the file stays the same;
//   - only a few looks go at once in a library, and the rest wait (see
//     placesIn);
//   - a look that failed is not repeated on every Play.

// fileNow is a film's file as it is at this moment, which may not be as the
// library noted it: it can have been replaced by another of the same name
// since, or have grown.
type fileNow struct {
	id      string
	library string // the folder of the library it is in
	path    string
	size    int64
	mtime   int64
}

// stamp tells one state of a file from another.
func (f fileNow) stamp() string { return fmt.Sprintf("%d-%d", f.size, f.mtime) }

// filmLooks is what the looks of one kind have found.
type filmLooks[T any] struct {
	most int // how many are kept

	mu    sync.Mutex
	kept  map[string]found[T]     // by file
	under map[string]*filmLook[T] // under way, by file and stamp
	fails map[string]lookFailure  // by file
}

type found[T any] struct {
	stamp string
	what  T
}

// filmLook is one look at a file. It belongs to no one request: a viewer who
// gives up leaves it running for the next.
type filmLook[T any] struct {
	begun chan struct{} // closed when its turn has come
	done  chan struct{} // closed when what and err are set
	what  T
	err   error
}

// lookFailure remembers that a look failed for a file as it was then.
type lookFailure struct {
	stamp string
	at    time.Time
	err   error
}

const (
	// maxFilmLooks is how many files of a library are looked at at once. A
	// look is so short that this is hardly ever reached.
	maxFilmLooks = 2
	// lookRetryAfter is how long a failed look at a file is remembered:
	// long enough that pressing Play again and again does not keep the PC
	// reading a file it can make nothing of. It is far shorter than for a
	// failed search for cuts (cutRetryAfter), because here the film does
	// not play meanwhile, and it may only have been the disk that had a bad
	// moment.
	lookRetryAfter = time.Minute
)

// filmLookLimit is how long one look may take. It is longer than anyone
// waits for it (see playWait): what it finds is there for the next Play. (A
// variable so that tests need not wait as long.)
var filmLookLimit = 45 * time.Second

// errNoTurn is what a request is told that gave up before its film had been
// looked at at all, because others were. That says nothing about its film,
// nor about the disk it is on.
var errNoTurn = errors.New("other films were being looked at, and its turn did not come in time")

func newFilmLooks[T any](most int) *filmLooks[T] {
	return &filmLooks[T]{most: most, kept: map[string]found[T]{}, under: map[string]*filmLook[T]{}, fails: map[string]lookFailure{}}
}

// at returns what a look at a file finds, looking the first time and keeping
// the answer for as long as the file stays the same. do is the look itself.
//
// A look that failed is remembered for a while: pressing Play again must not
// start the same doomed look. One that was only cut short by the clock is
// not, since the disk may be awake by the next press.
func (l *filmLooks[T]) at(ctx context.Context, s *Server, f fileNow, do func(context.Context) (T, error)) (T, error) {
	var none T
	stamp := f.stamp()
	key := f.id + " " + stamp
	l.mu.Lock()
	if k, ok := l.kept[f.id]; ok && k.stamp == stamp {
		l.mu.Unlock()
		return k.what, nil
	}
	if fail, ok := l.fails[f.id]; ok && fail.stamp == stamp && time.Since(fail.at) < lookRetryAfter {
		l.mu.Unlock()
		return none, fail.err // it failed a moment ago; it would fail again
	}
	k := l.under[key]
	if k == nil {
		if s.ctx.Err() != nil {
			l.mu.Unlock()
			return none, s.ctx.Err()
		}
		k = &filmLook[T]{begun: make(chan struct{}), done: make(chan struct{})}
		l.under[key] = k
		s.background.Add(1)
		go l.look(s, k, key, f, do)
	}
	l.mu.Unlock()
	select {
	case <-k.done:
		return k.what, k.err
	case <-ctx.Done():
	}
	select {
	case <-k.begun:
		return none, ctx.Err()
	default:
		return none, errNoTurn
	}
}

// look runs one look, when its turn comes, and keeps what it finds.
func (l *filmLooks[T]) look(s *Server, k *filmLook[T], key string, f fileNow, do func(context.Context) (T, error)) {
	defer s.background.Done()
	places := s.helpers.placesIn(f.library, "looks", maxFilmLooks)
	select {
	case places <- struct{}{}:
		close(k.begun)
		ctx, cancel := context.WithTimeout(s.ctx, filmLookLimit)
		k.what, k.err = orLeave(s.ctx, func() (T, error) { return do(ctx) })
		if k.err != nil && ctx.Err() != nil {
			// It was cut short, by the clock or by the program closing.
			// Whatever ffprobe said last, that is not about the file.
			k.err = ctx.Err()
		}
		cancel()
		<-places
	case <-s.ctx.Done():
		k.err = s.ctx.Err()
	}
	l.mu.Lock()
	delete(l.under, key)
	switch {
	case k.err == nil:
		if len(l.kept) >= l.most {
			l.kept = map[string]found[T]{} // each is found again when next needed
		}
		l.kept[f.id] = found[T]{stamp: f.stamp(), what: k.what}
		delete(l.fails, f.id)
	case !errors.Is(k.err, context.DeadlineExceeded) && !errors.Is(k.err, context.Canceled):
		// Old entries go when a new one comes.
		for id, fail := range l.fails {
			if time.Since(fail.at) >= lookRetryAfter {
				delete(l.fails, id)
			}
		}
		l.fails[f.id] = lookFailure{stamp: f.stamp(), at: time.Now(), err: k.err}
	}
	l.mu.Unlock()
	close(k.done)
}

// pictureFacts returns the facts about a film's picture that converting it
// starts from (see hls.PictureFacts).
func (s *Server) pictureFacts(ctx context.Context, f fileNow) (hls.PictureFacts, error) {
	ffprobe := s.ffprobe
	if ffprobe == "" {
		return hls.PictureFacts{}, errors.New("the file inspector is not installed")
	}
	return s.helpers.pictures.at(ctx, s, f, func(ctx context.Context) (hls.PictureFacts, error) {
		return hls.ProbePicture(ctx, ffprobe, f.path)
	})
}

// changed reports whether a file is not the one that what the library knows
// about it was read from.
func (s *Server) changed(f fileNow) bool {
	var size, mtime int64
	err := s.db.QueryRow(`SELECT probed_size, probed_mtime FROM files WHERE id=?`, f.id).Scan(&size, &mtime)
	return err == nil && (size != f.size || mtime != f.mtime)
}

// insideNow inspects a file that has changed since the library inspected it:
// how long it is, how it is packaged and what tracks it holds. The library
// itself finds out when it is next looked over, a quarter of an hour later at
// most. A film that needs the converter cannot be sent by what it was before:
// its list of chunks would have the old film's length.
func (s *Server) insideNow(ctx context.Context, f fileNow) (probe.Result, error) {
	ffprobe := s.ffprobe
	if ffprobe == "" {
		return probe.Result{}, errors.New("the file inspector is not installed")
	}
	return s.helpers.insides.at(ctx, s, f, func(ctx context.Context) (probe.Result, error) {
		return probe.Run(ctx, ffprobe, f.path)
	})
}

// notInTime answers a Play that has waited for a look at its film for as long
// as anyone waits, and says whether err is about that. Nothing is the matter
// with the film, as far as is known. The look carries on, and the next Play
// finds what it found.
func (s *Server) notInTime(w http.ResponseWriter, f fileNow, err error) bool {
	why, said := "", ""
	switch {
	case errors.Is(err, errNoTurn):
		why = errNoTurn.Error()
		said = "This PC is still busy with other films and has not got to this one yet. Try again in a moment."
	case errors.Is(err, context.DeadlineExceeded):
		why = "looking at its file took too long"
		said = "This PC could not read the film in time. The disk it is on may have been asleep: try again in a moment."
	default:
		return false
	}
	s.log.Printf("%s was not started: %s", filepath.Base(f.path), why)
	w.Header().Set("Retry-After", "5")
	writeErr(w, http.StatusServiceUnavailable, said)
	return true
}
