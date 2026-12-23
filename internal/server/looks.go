package server

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// How the library is kept up to date without anybody asking for it.
//
// Every quarter of an hour all library folders are looked through. That is
// often enough for new films, and too seldom for a drive that was unplugged
// for a minute: its films would be marked as out of reach for the rest of
// the quarter. So a folder that is away is asked every few seconds whether
// it is back, which costs next to nothing, and is looked through as soon as
// it is. What a look could not read, or found half written, it does not
// wait a quarter of an hour for either.

var ( // (variables, so that tests need not wait)
	lookEvery = 15 * time.Minute // for all library folders
	askEvery  = 15 * time.Second // for one that is away
	againFrom = 30 * time.Second // for one that a look could not finish; twice as long each time
	copyEvery = time.Hour        // to see whether the day's copy is due
	saveEvery = time.Minute      // while nothing can be saved: to see whether it can be again

	look = library.Look // (so that a look can take as long as a test wants)
)

// turn is a lock that nobody has to wait for for ever: whoever waits for it
// can give up, and does when the program is being closed.
type turn chan struct{}

func (t turn) take(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case t <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t turn) leave() { <-t }

// keeper is what the server remembers for that.
type keeper struct {
	// A look can take minutes. An owner who changes the library folders
	// does not wait for it: see looking and changing.
	door turn
	stop atomic.Pointer[context.CancelFunc]

	wake chan struct{}    // something is due now
	now  func() time.Time // (replaced by tests)

	mu        sync.Mutex
	nextLook  time.Time
	nextCopy  time.Time
	nextSave  time.Time
	inspectAt time.Time            // when files that could not be opened are due again
	unread    map[string]*lookOnce // library folders to look through once more before the next look, by id
	looked    map[string]time.Time // when each library folder was last looked through
	state     map[string]string    // why each library folder is away, "" if it is not, as last written to the log
	leftOut   map[string]bool      // names that have been written to the log
}

type lookOnce struct {
	at   time.Time
	wait time.Duration
}

func newKeeper() *keeper {
	return &keeper{door: make(turn, 1), wake: make(chan struct{}, 1), now: time.Now, unread: map[string]*lookOnce{}, looked: map[string]time.Time{}, state: map[string]string{}, leftOut: map[string]bool{}}
}

// KeepLooking looks after the library for as long as the server runs. It
// returns at once.
func (s *Server) KeepLooking() {
	s.background.Add(1)
	go func() {
		defer s.background.Done()
		tick := time.NewTicker(askEvery)
		defer tick.Stop()
		for {
			s.tend()
			select {
			case <-s.ctx.Done():
				return
			case <-tick.C:
			case <-s.keep.wake:
			}
		}
	}()
}

// tend does whatever is due.
func (s *Server) tend() {
	for _, task := range []struct {
		doing string
		do    func()
	}{
		{"copying what has been watched", s.copyIfDue},
		{"looking for new files", s.lookIfDue},
		{"trying to save something", s.saveIfDue},
	} {
		if s.ctx.Err() != nil {
			return
		}
		func() {
			defer s.survive(task.doing)
			task.do()
		}()
	}
}

// due reports whether a moment has come, and if so sets the next one. (The
// zero time has always come.)
func (k *keeper) due(at *time.Time, every time.Duration) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	if now.Before(*at) {
		return false
	}
	*at = now.Add(every)
	return true
}

func (k *keeper) knock() {
	select {
	case k.wake <- struct{}{}:
	default: // it has been told already
	}
}

func (s *Server) lookIfDue() {
	k := s.keep
	if k.due(&k.nextLook, lookEvery) {
		s.ScanAll()
		return
	}
	var ids []string
	err := s.looking(func(ctx context.Context) error {
		folders, err := library.Folders(s.db)
		if err != nil {
			return err
		}
		ids = nil
		for _, f := range folders {
			if f.AwaySince > 0 {
				if away, err := library.StillAway(ctx, s.db, f.ID); err == nil && !away {
					ids = append(ids, f.ID)
				}
			} else if k.unreadDue(f.ID) {
				ids = append(ids, f.ID)
			}
		}
		if len(ids) > 0 {
			s.lookAt(ctx, ids) // (what fails is noted there)
		}
		return nil
	})
	if err != nil {
		s.cannot("look for new films", err)
	}
	k.mu.Lock()
	inspect := !k.inspectAt.IsZero() && !k.now().Before(k.inspectAt)
	if inspect {
		k.inspectAt = time.Time{}
	}
	k.mu.Unlock()
	if inspect || len(ids) > 0 {
		s.inspectSoon()
	}
	if len(ids) > 0 {
		s.enrichSoon()
	}
}

// inspectIn notes in how long a file is due again that could not be opened,
// and that none is if that is 0.
func (k *keeper) inspectIn(next time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.inspectAt = (time.Time{}); next > 0 {
		k.inspectAt = k.now().Add(next + time.Second)
	}
}

func (k *keeper) unreadDue(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	u := k.unread[id]
	return u != nil && !k.now().Before(u.at)
}

// ScanAll looks through every library folder. It is what is done every
// quarter of an hour, and what tests use.
func (s *Server) ScanAll() {
	defer s.survive("looking for new files")
	if res, err := s.lookAtAll(); err == nil {
		s.log.Printf("scan: %d video files, %d new, %d moved, %d missing", res.Total, res.Added, res.Moved, res.Missing)
	}
	s.inspectSoon()
	s.enrichSoon()
}

func (s *Server) lookAtAll() (library.ScanResult, error) {
	var res library.ScanResult
	err := s.looking(func(ctx context.Context) error {
		folders, err := library.Folders(s.db)
		if err != nil {
			return err
		}
		var ids []string
		for _, f := range folders {
			ids = append(ids, f.ID)
		}
		res, err = s.lookAt(ctx, ids)
		return err
	})
	if err != nil {
		s.cannot("look for new films", err)
	}
	return res, err
}

var errGaveWay = errors.New("the library folders are being changed")

// looking runs something that reads the library folders and may take a
// while. One such thing goes at a time. If the owner changes the folders
// meanwhile, it gives way (its ctx ends), and starts over after that. When the
// program is being closed it ends, or is not begun any more.
func (s *Server) looking(do func(ctx context.Context) error) error {
	for {
		if err := s.keep.door.take(s.ctx); err != nil { // a change that is waiting goes first
			return err
		}
		err := s.folders.take(s.ctx)
		if err != nil {
			s.keep.door.leave()
			return err
		}
		ctx, stop := context.WithCancel(s.ctx)
		s.keep.stop.Store(&stop)
		s.keep.door.leave()
		err = func() error {
			defer s.folders.leave()
			defer stop()
			err := do(ctx)
			if ctx.Err() != nil && s.ctx.Err() == nil {
				return errGaveWay
			}
			return err
		}()
		if err != errGaveWay {
			return err
		}
	}
}

// changing runs a change of the library folders that the owner is waiting
// for. It must not ask a drive anything: one that does not answer would keep
// everybody from the library folders for as long. (Package library asks
// before it comes here, see library.Changing.) The error says that it was not
// run, because the program is being closed.
func (s *Server) changing(do func()) error {
	giveWay := func() {
		if stop := s.keep.stop.Load(); stop != nil {
			(*stop)()
		}
	}
	giveWay()
	// Several looks may be standing at the door before this. Each is told once
	// it has begun, or the owner would wait for all of one of them.
	in := make(chan struct{})
	go func() {
		again := time.NewTicker(50 * time.Millisecond)
		defer again.Stop()
		for {
			select {
			case <-in:
				return
			case <-again.C:
				giveWay()
			}
		}
	}()
	err := s.keep.door.take(s.ctx)
	if err == nil {
		giveWay()
		err = s.folders.take(s.ctx)
		s.keep.door.leave()
	}
	close(in)
	if err != nil {
		return err
	}
	defer s.folders.leave()
	do()
	return nil
}

// change is changing, as package library wants it.
func (s *Server) change(do func() error) error {
	var err error
	if closing := s.changing(func() { err = do() }); closing != nil {
		return closing
	}
	return err
}

// lookAt looks through library folders, one after the other. It is called
// within looking. The error is the first that kept one of them from being
// looked through. (A drive that is away does not: see library.Look.)
func (s *Server) lookAt(ctx context.Context, ids []string) (library.ScanResult, error) {
	var total library.ScanResult
	var failed error
	for _, id := range ids {
		res, err := look(ctx, s.db, id)
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		if errors.Is(err, library.ErrTakenOut) {
			continue // just now
		}
		if err != nil {
			s.cannot("look for new films", err)
			s.troubled(err)
			if failed == nil {
				failed = err
			}
			continue
		}
		s.noteLook(id, res)
		total.Add(res)
	}
	return total, failed
}

// noteLook writes to the log what has changed, and remembers whether the
// folder has to be looked through once more soon. The log names no folders.
func (s *Server) noteLook(id string, res library.ScanResult) {
	k := s.keep
	k.mu.Lock()
	defer k.mu.Unlock()
	if was, known := k.state[id]; was != res.Away || !known {
		if k.state[id] = res.Away; res.Away != "" {
			s.log.Printf("a library folder cannot be reached (%s); its films stay in the library, marked as such", res.Away)
		} else if known {
			s.log.Printf("a library folder can be reached again")
		}
	}
	for _, name := range res.LeftOut {
		if !k.leftOut[name] {
			k.leftOut[name] = true
			s.log.Printf("left out, because its name could not be read: %s", oneLine(name))
		}
	}
	u, now := k.unread[id], k.now()
	k.looked[id] = now
	switch {
	case res.Away != "" || res.Unread == 0 && !res.Unsettled:
		delete(k.unread, id)
	case u == nil:
		k.unread[id] = &lookOnce{now.Add(againFrom), againFrom}
	case !now.Before(u.at):
		u.wait = min(2*u.wait, lookEvery)
		u.at = now.Add(u.wait)
	}
}

// lookSoon has one library folder looked through as soon as possible:
// something in it was not as the library had it. That is now, unless it has
// just been done: a viewer may press Play many times.
func (s *Server) lookSoon(id string) {
	k := s.keep
	k.mu.Lock()
	at := k.now()
	if next := k.looked[id].Add(askEvery); at.Before(next) {
		at = next
	}
	if u := k.unread[id]; u == nil || at.Before(u.at) {
		k.unread[id] = &lookOnce{at: at, wait: againFrom}
	}
	k.mu.Unlock()
	k.knock()
}

// lookAllSoon is the same for all of them.
func (s *Server) lookAllSoon() {
	k := s.keep
	k.mu.Lock()
	k.nextLook = time.Time{}
	k.mu.Unlock()
	k.knock()
}

// copyIfDue makes the day's copy of what cannot be found out again: the
// accounts and what everybody has watched (see db/copies.go).
func (s *Server) copyIfDue() {
	k := s.keep
	if !k.due(&k.nextCopy, copyEvery) {
		return
	}
	s.copied(db.CopyIfDue(s.db, s.dataDir, k.now()))
}

// copied is told how that went. Making a copy reads all of the database, so
// this is where it shows that a part of it is damaged which nobody has
// needed lately. The owner has to know: from now on there are no new
// copies, and only the next start puts the newest one to use.
func (s *Server) copied(made string, err error) {
	if err != nil {
		s.cannot("copy what has been watched", err)
	} else if made != "" {
		s.log.Printf("today's copy of what has been watched was made")
	}
	n := &s.saves
	n.mu.Lock()
	defer n.mu.Unlock()
	if made != "" {
		n.damaged = time.Time{}
	} else if err != nil && db.Cause(err) == db.Damaged && n.damaged.IsZero() {
		n.damaged = time.Now()
	}
}
