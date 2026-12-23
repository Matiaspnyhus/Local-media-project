package server

import (
	"net/http"
	"sync"
	"time"
)

// A sign-in is one browser or program somebody signed in with. It lasts
// 180 days (sessionLife) from the last time it was used: a phone that
// plays a film now and then never has to sign in again, and one that lies
// in a drawer for half a year has to.
//
// What counts as a use is any request that carries the sign-in's cookie.
// Links to original files and the addresses of chunks work without it and
// count for nothing here; they last half a day at most, and a page that
// plays a film saves how far it has got, with the cookie, every few
// seconds.
//
// The browser keeps a count of its own: it throws a cookie away when the
// time the server gave it is over. So the cookie is sent again now and
// then, unchanged, with its full time (see renewCookie).

// useNotedEvery is how often at most a use is written down, and the cookie
// sent again. A page asks for something every few seconds; an hour more or
// less makes no difference to 180 days.
const useNotedEvery = time.Hour

// useNotes remembers what was written down lately, and what still has to
// be. Times are Unix seconds by the PC's clock.
type useNotes struct {
	mu      sync.Mutex
	written map[string]int64 // by sign-in: when a use was last handed over to be written
	cookies map[string]int64 // by sign-in: when its cookie was last sent
	waiting map[string]int64 // by sign-in: uses still to be written
	writing bool
}

func newUseNotes() *useNotes {
	return &useNotes{written: map[string]int64{}, cookies: map[string]int64{}, waiting: map[string]int64{}}
}

// lately reports whether at is less than useNotedEvery before now. A time
// still to come is not: the PC's clock has been put back since, and what
// was noted by the wrong clock is noted again.
func lately(at, now int64) bool {
	return at <= now && now-at < int64(useNotedEvery/time.Second)
}

// due reports whether something is to be done for a sign-in again, going
// by when it was last done, and notes that it is being done now.
func due(done map[string]int64, signIn string, now int64) bool {
	if at, ok := done[signIn]; ok && lately(at, now) {
		return false
	}
	if len(done) > 1000 { // a program may sign in anew every time it runs
		for id, at := range done {
			if !lately(at, now) {
				delete(done, id)
			}
		}
	}
	done[signIn] = now
	return true
}

// noteUse notes that a sign-in is being used now. used is its last use as
// the database has it.
//
// It is written down beside the request, not in it. While a large library
// is being scanned the database takes no other writes, and a page must not
// wait for that. Only one such write is under way at a time, so that these
// never take up the few connections that pages are read through.
func (s *Server) noteUse(signIn string, used int64) {
	now := time.Now().Unix()
	if lately(used, now) || s.ctx.Err() != nil {
		return
	}
	n := s.uses
	n.mu.Lock()
	defer n.mu.Unlock()
	if !due(n.written, signIn, now) {
		return
	}
	n.waiting[signIn] = now
	if n.writing {
		return
	}
	n.writing = true
	s.background.Add(1)
	go func() {
		defer s.background.Done()
		defer s.survive("noting when a device was last used")
		for s.writeUses() {
		}
	}()
}

// writeUses writes down the uses that are waiting, and says whether there
// were any.
func (s *Server) writeUses() bool {
	n := s.uses
	n.mu.Lock()
	todo := n.waiting
	n.waiting = map[string]int64{}
	n.writing = len(todo) > 0 && s.ctx.Err() == nil
	more := n.writing
	n.mu.Unlock()
	if !more {
		return false
	}
	for signIn, at := range todo {
		// Nothing is used before it is made. Such a moment comes from a PC
		// whose battery is flat, and which has started with its clock years
		// behind. Written down, it would sign everybody out for good who
		// watches before the clock is put right. (The other way round, a
		// sign-in made while the clock was ahead keeps a last use that is
		// still to come. It lasts longer for that, which does no harm.)
		_, err := s.db.ExecContext(s.ctx, `UPDATE sessions SET last_seen_at=?1 WHERE id=?2 AND created_at<=?1`, at, signIn)
		if err != nil && s.ctx.Err() == nil {
			// It is tried again in an hour. Nobody loses their sign-in over
			// it unless it goes on failing for half a year.
			s.log.Printf("when a device was last used could not be written down: %s", s.pathless(err.Error()))
		}
	}
	return true
}

// renewCookie sends the sign-in's cookie again, so that the browser too
// counts its 180 days from now. It is called for the page's first question
// (/api/state) and for everything a page sends, but not for what it merely
// fetches: some of that a browser keeps and shows again later (posters,
// subtitles), and a cookie has no place in an answer that is kept.
func (s *Server) renewCookie(w http.ResponseWriter, r *http.Request, u *User) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return
	}
	n := s.uses
	n.mu.Lock()
	send := due(n.cookies, u.SessionID, time.Now().Unix())
	n.mu.Unlock()
	if send {
		setSignInCookie(w, c.Value)
	}
}
