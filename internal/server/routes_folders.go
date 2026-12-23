package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// The folders the films are in: which there are and whether they can be
// reached, and how the owner changes them. Nothing here touches anything
// in them.

// folderState is how a library folder is at the moment.
type folderState struct {
	Name string `json:"name"`
	// State is "here", "away" (nothing in it can be reached now) or "part"
	// (something in it cannot be read).
	State string `json:"state"`
	Since int64  `json:"since,omitempty"` // of "away": since when, in Unix seconds
	Why   string `json:"why,omitempty"`   // of the other two, to be shown as it is
	Away  int    `json:"away"`            // how many of its files cannot be reached now
}

func stateOf(f library.Folder, away int) folderState {
	st := folderState{Name: f.Name, State: "here", Away: away}
	switch {
	case f.AwaySince > 0:
		st.State, st.Since, st.Why = "away", f.AwaySince, f.Reason()
	case away > 0:
		st.State, st.Why = "part", "Something in this folder cannot be read. The drive may have a fault, or this program may not be allowed to open it."
	}
	return st
}

// foldersAway lists the library folders that something is the matter with.
// Everybody in the house is told, as their films are in them.
func (s *Server) foldersAway() []folderState {
	out := []folderState{}
	folders, err := library.Folders(s.db)
	if err != nil {
		return out
	}
	away := map[string]int{}
	rows, err := s.db.Query(`SELECT library_id, count(*) FROM files WHERE away=1 GROUP BY library_id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if rows.Scan(&id, &n) == nil {
			away[id] = n
		}
	}
	for _, f := range folders {
		if st := stateOf(f, away[f.ID]); st.State != "here" {
			out = append(out, st)
		}
	}
	return out
}

func (s *Server) handleLibraries(w http.ResponseWriter, r *http.Request) {
	folders, err := library.Folders(s.db)
	byID := map[string]library.Folder{}
	for _, f := range folders {
		byID[f.ID] = f
	}
	var rows *sql.Rows
	if err == nil {
		rows, err = s.db.Query(`SELECT l.id, (SELECT count(*) FROM files f WHERE f.library_id=l.id AND f.missing=0),
			(SELECT count(*) FROM files f WHERE f.library_id=l.id AND f.away=1) FROM libraries l ORDER BY l.created_at, l.rowid`)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the folders.")
		return
	}
	defer rows.Close()
	type lib struct {
		ID   string `json:"id"`
		Path string `json:"path"`
		// Files counts those that are there, as far as is known: those that
		// cannot be reached now are among them.
		Files int `json:"files"`
		folderState
	}
	out := []lib{}
	for rows.Next() {
		var l lib
		var away int
		if err := rows.Scan(&l.ID, &l.Files, &away); err != nil {
			continue
		}
		f, ok := byID[l.ID]
		if !ok {
			continue // added this very moment
		}
		l.Path, l.folderState = f.Path, stateOf(f, away)
		out = append(out, l)
	}
	writeJSON(w, http.StatusOK, map[string]any{"libraries": out})
}

// lookThrough looks through one library folder because the owner has just
// done something with it.
func (s *Server) lookThrough(id string) library.ScanResult {
	var res library.ScanResult
	s.looking(func(ctx context.Context) (err error) {
		res, err = s.lookAt(ctx, []string{id})
		return err
	})
	// What is in this one may bear on the others: a film may have been
	// moved from one to the other.
	s.lookAllSoon()
	s.inspectSoon()
	s.enrichSoon()
	return res
}

func (s *Server) handleAddLibrary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Folder string `json:"folder"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Folder == "" {
		writeErr(w, http.StatusBadRequest, "Choose a folder.")
		return
	}
	id, err := library.AddWith(s.ctx, s.db, in.Folder, s.change)
	if err != nil {
		s.refused(w, "add a folder to the library", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "scan": s.lookThrough(id)})
}

// handleRemoveLibrary takes a folder out of the library. The folder itself
// stays as it is. What was watched of its films is kept, and is there again
// should the folder come back.
func (s *Server) handleRemoveLibrary(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	err := sql.ErrNoRows
	if ids.Valid(id) {
		err = s.change(func() error { return library.Remove(s.db, id) })
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, http.StatusNotFound, "That folder is not in the library.")
	case err != nil:
		s.refused(w, "take a folder out of the library", err)
	default:
		s.log.Printf("a folder was taken out of the library")
		s.lookAllSoon()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// handleLibraryMoved is the owner saying where a library folder is now. The
// answer says how many of its films are there. If they are only a few of
// them, nothing is changed unless the owner insists (anyway).
func (s *Server) handleLibraryMoved(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in struct {
		Folder string `json:"folder"`
		Anyway bool   `json:"anyway"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Folder == "" {
		writeErr(w, http.StatusBadRequest, "Choose the folder that the films are in now.")
		return
	}
	var c library.Comparison
	err := sql.ErrNoRows
	if ids.Valid(id) {
		c, err = library.MoveToWith(s.ctx, s.db, id, in.Folder, in.Anyway, s.change)
	}
	refuse := func(text string, mayInsist bool) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": text, "known": c.Known, "found": c.Found, "mayInsist": mayInsist})
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, http.StatusNotFound, "That folder is not in the library.")
	case errors.Is(err, library.ErrNotTheSame):
		refuse("None of the films of this folder are in the place you chose, so nothing was changed.", false)
	case errors.Is(err, library.ErrFewFound):
		refuse(fmt.Sprintf("Only %d of the %d films and episodes of this folder are in the place you chose, so nothing was changed. If that is the right place all the same, the others will be taken for deleted.", c.Found, c.Known), true)
	case err != nil:
		s.refused(w, "note where a library folder is now", err)
	default:
		s.log.Printf("a library folder is in another place now")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "known": c.Known, "found": c.Found, "scan": s.lookThrough(id)})
	}
}

// handleUnreadable names the files that nothing could be made of.
func (s *Server) handleUnreadable(w http.ResponseWriter, r *http.Request) {
	files, err := library.BadFiles(s.db, 500)
	_, total, errCount := library.Pending(s.db)
	if err != nil || errCount != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the list.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files, "total": total})
}

// handleTryAgain is the owner saying that those files should be tried again
// now, and not when they are next due. That goes on beside everything else:
// the first screen says how far it is (inspection).
func (s *Server) handleTryAgain(w http.ResponseWriter, r *http.Request) {
	n, err := library.TryAgain(s.db)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, s.saved(err))
		return
	}
	s.inspectSoon()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "trying": n})
}

// handleScan is the owner, or a program of theirs that has put a new film
// into a library folder, asking for a look now.
func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	res, err := s.lookAtAll()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, s.because("Local Media could not look for new films just now", err))
		return
	}
	s.inspectSoon()
	s.enrichSoon()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scan": res, "away": s.foldersAway()})
}

// refused answers a change of the library folders that was not made. What the
// owner can do something about, they are told as package library says it. In
// all other cases the folder is not at fault, and must not be said to be.
func (s *Server) refused(w http.ResponseWriter, do string, err error) {
	var no library.Refusal
	switch {
	case errors.As(err, &no):
		writeErr(w, http.StatusBadRequest, inFull(no))
	case s.ctx.Err() != nil:
		writeErr(w, http.StatusServiceUnavailable, "Local Media is being closed. Nothing was changed.")
	default:
		s.cannot(do, err)
		writeErr(w, http.StatusInternalServerError, s.because("That could not be done, and nothing was changed", err))
	}
}

// inFull makes a whole sentence of an error that is written for people, as
// those of package library are.
func inFull(err error) string {
	text := err.Error()
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:] + "."
}
