package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// What a viewer has watched, and where they are. The rule itself is in
// library/marks.go; every mark belongs to the viewer who is signed in.

// handleProgress takes the reports of a page that plays a film.
//
// playedMs is how much of the film was really played on that page since it
// last reported. A page that has played nothing (left open on another
// device, or closed before its film began) then changes nothing. Pages from
// before do not send it.
func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	itemID := chi.URLParam(r, "id")
	var in struct {
		PositionMs int64  `json:"positionMs"`
		DurationMs int64  `json:"durationMs"`
		PlayedMs   *int64 `json:"playedMs"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	report := library.Report{Place: in.PositionMs, Length: in.DurationMs, Played: library.NotSaid}
	if in.PlayedMs != nil {
		report.Played = *in.PlayedMs
	}
	if !ids.Valid(itemID) || in.PositionMs < 0 || in.DurationMs < 0 || in.PlayedMs != nil && *in.PlayedMs < 0 {
		writeErr(w, http.StatusBadRequest, "Bad progress.")
		return
	}
	var one int
	if err := s.db.QueryRow(`SELECT 1 FROM items WHERE id=?`, itemID).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	// What is saved is the film's own time. This player's clock may run
	// ahead of it (see playerClocks), and its timeline is then as much
	// longer.
	if ahead := s.clockAhead(u.SessionID, itemID); ahead > 0 {
		report.Place, report.Length = max(report.Place-ahead, 0), max(report.Length-ahead, 0)
	}
	if stored, err := library.SaveReport(s.db, u.ID, itemID, report); err != nil || stored {
		if why := s.saved(err); why != "" {
			writeErr(w, http.StatusInternalServerError, why)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleWatched is a viewer saying that they have watched something, or
// have not: a film, an episode, or all of a season or a show.
func (s *Server) handleWatched(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Watched *bool `json:"watched"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Watched == nil {
		writeErr(w, http.StatusBadRequest, "That request could not be read.")
		return
	}
	s.changeMark(w, r, func(userID, itemID string) error {
		return library.SetWatched(s.db, userID, itemID, *in.Watched)
	})
}

// handleForgetPlace takes a film, or whatever a season or show holds, out
// of the viewer's "Continue watching".
func (s *Server) handleForgetPlace(w http.ResponseWriter, r *http.Request) {
	s.changeMark(w, r, func(userID, itemID string) error {
		return library.ForgetPlace(s.db, userID, itemID)
	})
}

func (s *Server) changeMark(w http.ResponseWriter, r *http.Request, change func(userID, itemID string) error) {
	itemID := chi.URLParam(r, "id")
	err := library.ErrNoSuchItem
	if ids.Valid(itemID) {
		err = change(currentUser(r).ID, itemID)
	}
	if errors.Is(err, library.ErrNoSuchItem) {
		writeErr(w, http.StatusNotFound, "Not found.")
	} else if why := s.saved(err); why != "" {
		writeErr(w, http.StatusInternalServerError, why)
	} else {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
