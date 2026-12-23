package server

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// reachWait is how long a viewer who presses Play waits for the film's
// drive. A hard disk that was asleep needs about ten seconds.
var reachWait = 15 * time.Second

// ifThere stands before everything that hands out a film. If no copy of it
// can be opened, the viewer is told why, in words about the drive or the
// file. (Otherwise the page's player would fail on it, and the page blame
// the browser.)
func (s *Server) ifThere(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		text, wait := s.whyNotThere(r.Context(), chi.URLParam(r, "id"))
		switch {
		case r.Context().Err() != nil:
			// The viewer has gone.
		case text == "":
			next(w, r)
		case wait:
			w.Header().Set("Retry-After", "5")
			writeErr(w, http.StatusServiceUnavailable, text)
		default:
			writeErr(w, http.StatusNotFound, text)
		}
	}
}

// whyNotThere tries to open the copies of a film or an episode, and returns
// "" if one of them can be. Otherwise it says why not, and whether it is
// worth trying again in a moment. It also returns "" for what is not a film
// at all: the handler knows what to say to that.
func (s *Server) whyNotThere(ctx context.Context, itemID string) (text string, wait bool) {
	if !ids.Valid(itemID) {
		return "", false
	}
	type copied struct{ library, name, path, rel string }
	var copies []copied
	var kind string
	missing := 0
	rows, err := s.db.Query(`SELECT i.kind, l.id, l.name, l.path, f.rel_path, f.missing FROM items i JOIN versions v ON v.item_id=i.id
		JOIN files f ON f.version_id=v.id AND f.part_index=0 JOIN libraries l ON l.id=f.library_id
		WHERE i.id=? ORDER BY f.away, f.size DESC`, itemID)
	if err != nil {
		return "", false
	}
	for rows.Next() {
		var c copied
		var gone bool
		if err := rows.Scan(&kind, &c.library, &c.name, &c.path, &c.rel, &gone); err != nil {
			continue
		}
		if gone {
			missing++
		} else {
			copies = append(copies, c)
		}
	}
	rows.Close()
	what := "film"
	if kind == "episode" {
		what = "episode"
	}
	if len(copies) == 0 {
		if missing > 0 {
			return "The file of this " + what + " is not in its folder any more, so it cannot be played.", false
		}
		return "", false
	}
	// (A folder that is away is asked as well: its drive may have been
	// plugged in this moment.)
	for i, c := range copies {
		why := library.Reach(ctx, c.path, c.rel, reachWait)
		if ctx.Err() != nil {
			return "", false
		}
		if why == "" {
			return "", false
		}
		s.lookSoon(c.library)
		if i > 0 {
			continue // what is said is about the first
		}
		switch why {
		case library.NotThere:
			text = "This " + what + " is not where it was: it has been moved, renamed or deleted. Local Media is looking for it now. Try again in a moment."
		case library.Shut:
			text = "The file of this " + what + " is there, but it cannot be opened. Another program may be using it, or this program may not be allowed to read it."
		case library.Silent:
			text, wait = "The drive that this "+what+" is on does not answer. If it was asleep, it needs a moment: try again.", true
		default:
			text = "This " + what + " cannot be played now, because “" + c.name + "” cannot be reached. " + library.Folder{AwayWhy: why}.Reason()
		}
	}
	return text, wait
}
