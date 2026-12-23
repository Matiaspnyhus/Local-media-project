package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// What the owner has to know and would not notice by themselves: that
// nothing can be saved, that an older copy of what was watched is in use,
// that files cannot be inspected. The first screen shows it to them.

const dayAndTime = "2 January 2006 at 15:04"

type notice struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	At   int64  `json:"at"`   // since when, or when it happened (Unix seconds)
	Done bool   `json:"done"` // it has happened and is over: the owner may put it away
}

// saves is whether what viewers do can be saved at the moment.
type saves struct {
	mu      sync.Mutex
	cause   string // why not: one of the causes in package db, or "" while all is well
	since   time.Time
	broken  string               // why the inspector does not run, "" if it does
	halted  time.Time            // since when
	damaged time.Time            // since when the day's copy fails because the database is damaged
	logged  map[string]time.Time // see cannot
}

// cannotSave says why, for people to read.
var cannotSave = map[string]string{
	db.Full:     "the disk that Local Media keeps its own files on is full",
	db.ReadOnly: "Local Media is not allowed to write to its own folder on the PC",
	db.Damaged:  "the file in which Local Media keeps this is damaged",
	db.Failing:  "the disk that Local Media keeps its own files on reports a fault",
	db.Busy:     "the PC is too busy",
	db.Other:    "something went wrong on the PC",
}

// saved is told how each attempt to save something of a viewer's went. A
// failure is written to the log once for as long as its cause stays the
// same: a page that plays a film tries every few seconds. It returns what
// to tell the viewer, or "" when all is well.
func (s *Server) saved(err error) string {
	n := &s.saves
	n.mu.Lock()
	defer n.mu.Unlock()
	if err == nil {
		if n.cause != "" {
			s.log.Printf("what is watched can be saved again")
			n.cause = ""
		}
		return ""
	}
	cause := db.Cause(err)
	if cause != n.cause {
		if n.cause == "" {
			n.since = time.Now()
		}
		n.cause = cause
		s.log.Printf("what is watched cannot be saved, because %s: %s", cannotSave[cause], s.pathless(err.Error()))
	}
	return "This could not be saved: " + cannotSave[cause] + "."
}

// because is saved for something other than what a viewer watches: it returns
// "Could not do this, because the disk is full."
func (s *Server) because(what string, err error) string {
	if s.ctx.Err() != nil {
		return what + ", because Local Media is being closed."
	}
	s.troubled(err)
	return what + ", because " + cannotSave[db.Cause(err)] + "."
}

// troubled is told of anything else that could not be written to the
// database. If the reason is one that keeps everything else from being saved
// too, the owner is told of it now, and not only when the first place of a
// viewer has been lost.
func (s *Server) troubled(err error) {
	switch db.Cause(err) {
	case db.Full, db.ReadOnly, db.Damaged, db.Failing:
		s.saved(err)
	}
}

// saveIfDue finds out whether saving works again. (Nobody may be watching
// any more, and what the owner is told has to be true.)
func (s *Server) saveIfDue() {
	s.saves.mu.Lock()
	fails := s.saves.cause != ""
	s.saves.mu.Unlock()
	if fails && s.keep.due(&s.keep.nextSave, saveEvery) {
		s.saved(s.setSetting("saving_works", time.Now().UTC().Format(time.RFC3339)))
	}
}

// cannot writes to the log that something the program does by itself has
// failed. The same thing failing for the same reason is not repeated for
// some hours: most of these come round every few minutes.
func (s *Server) cannot(do string, err error) {
	if s.ctx.Err() != nil {
		return // the program is being closed: that is the reason
	}
	n := &s.saves
	key := do + ": " + db.Cause(err)
	n.mu.Lock()
	defer n.mu.Unlock()
	if last, ok := n.logged[key]; ok && time.Since(last) < 6*time.Hour {
		return
	}
	if n.logged == nil {
		n.logged = map[string]time.Time{}
	}
	n.logged[key] = time.Now()
	s.log.Printf("could not %s: %s", do, s.pathless(err.Error()))
}

// inspectorFails notes whether the inspector (ffprobe) itself runs. A virus
// scanner that keeps it from starting must not make every film look broken.
func (s *Server) inspectorFails(res library.ProbeResult) {
	n := &s.saves
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case res.Broken != nil:
		if n.broken == "" {
			n.halted = time.Now()
			s.log.Printf("files cannot be inspected, because the inspector does not run: %s", s.pathless(res.Broken.Error()))
		}
		n.broken = res.Broken.Error()
	case res.Inspected+res.Failed > 0:
		n.broken = ""
	}
}

// notices is what the owner is told now.
func (s *Server) notices() []notice {
	out := []notice{}
	n := &s.saves
	n.mu.Lock()
	cause, since, broken, halted, damaged := n.cause, n.since, n.broken, n.halted, n.damaged
	n.mu.Unlock()
	if cause != "" && cause != db.Busy {
		text := "Nothing can be saved at the moment, because " + cannotSave[cause] + ". What anybody watches now is not remembered."
		switch cause {
		case db.Full:
			text += " It starts working again by itself when there is room on that disk."
		case db.Damaged:
			text += " Close Local Media and start it again: it then uses the newest good copy of that file."
		}
		out = append(out, notice{ID: "saving", Text: text, At: since.Unix()})
	}
	if !damaged.IsZero() && cause != db.Damaged {
		if copied := db.NewestCopy(s.dataDir, s.keep.now()); !copied.IsZero() {
			out = append(out, notice{ID: "damaged", At: damaged.Unix(),
				Text: "The file in which Local Media keeps the accounts, the list of films and what everybody has watched is damaged. Close Local Media and start it again soon: it then uses the copy of that file from " +
					copied.Local().Format(dayAndTime) + ", with as much of what was watched after that as can still be read."})
		}
	}
	if broken != "" {
		out = append(out, notice{ID: "inspecting", At: halted.Unix(),
			Text: "New films cannot be inspected at the moment: the program that does it, ffprobe, does not run on this PC. A virus scanner may be stopping it. Until it runs, Local Media cannot say which films a device can play."})
	}
	if text, at := s.copyInUse(); text != "" {
		out = append(out, notice{ID: "copy", Text: text, At: at, Done: true})
	}
	return out
}

// copyInUse tells what happened to the database at an earlier start, if
// something did and the owner has not put that away yet (see db.Note).
func (s *Server) copyInUse() (text string, at int64) {
	var note db.Note
	if json.Unmarshal([]byte(s.setting(db.NoteKey)), &note) != nil {
		return "", 0
	}
	what := "The file in which Local Media keeps the accounts, the list of films and what everybody has watched "
	switch note.Why {
	case "damaged":
		what += "was damaged."
	case "empty":
		what += "was empty or gone."
	default:
		return "", 0
	}
	if note.CopyOf == 0 {
		what += " There was no copy of it, so Local Media goes on with what could still be read. Something may be missing."
	} else {
		what += fmt.Sprintf(" A copy of it from %s is in use now.", time.Unix(note.CopyOf, 0).Format(dayAndTime))
		switch note.Since {
		case db.ReadAll:
			what += " What was watched after that could still be read from the damaged file, and is remembered too."
		case db.ReadSome:
			what += " Some of what was watched after that could still be read from the damaged file and is remembered too. The rest is not."
		default:
			what += " What was watched after that is not remembered."
		}
		what += " Anything else that was changed after that, such as the library folders or a password, is as it was then."
	}
	if note.Aside != "" {
		what += " The old file has been kept, in Local Media's own folder, as " + note.Aside + "."
	}
	return what, note.At
}

// handleDismissNotice is the owner putting away something they have read.
func (s *Server) handleDismissNotice(w http.ResponseWriter, r *http.Request) {
	if chi.URLParam(r, "id") != "copy" {
		// The others are about what is the matter now. They go by
		// themselves when it is over.
		writeErr(w, http.StatusNotFound, "There is no such message.")
		return
	}
	if _, err := s.db.Exec(`DELETE FROM settings WHERE key=?`, db.NoteKey); err != nil {
		writeErr(w, http.StatusInternalServerError, s.saved(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
