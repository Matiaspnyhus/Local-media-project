package server

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// The devices somebody is signed in on, as a list they can tidy up: a
// phone that was lost, a TV at a holiday home, a browser at a friend's.
//
// A device appears here as its sign-in, and the sign-in's id is the id in
// the list. What a device said it can play is kept by the same id
// (device_reports.session_id), and so is anything else that is learned
// about it, so that all of it can be shown on one line: look it up by the
// ids that signIns returns and add it to signInView. When a sign-in ends,
// what is kept by its id goes too (see ended).

// signIn is one sign-in that still stands, as the database has it.
type signIn struct {
	id, user  string
	calls     string // what the browser or program called itself when it signed in
	given     string // the name its person gave it, "" for none
	made, use int64  // when it was made and last used, in Unix seconds
}

// signInView is one device in the list.
type signInView struct {
	ID string `json:"id"`
	// Name is what the device is called: the name its person gave it, or
	// else Kind.
	Name string `json:"name"`
	// Kind is the name made from what the browser says about itself, such
	// as "iPhone, Safari".
	Kind string `json:"kind"`
	// SignedInAt and LastUsedAt are Unix seconds. The second is up to an
	// hour behind for a device in use (see useNotedEvery).
	SignedInAt int64 `json:"signedInAt"`
	LastUsedAt int64 `json:"lastUsedAt"`
	// ThisDevice marks the device that is asking.
	ThisDevice bool `json:"thisDevice"`
	// Watching says that a film is being watched on it right now (see
	// Watching for what that means).
	Watching bool `json:"watching"`
	// SignIns is how many sign-ins this line stands for: 1 for a browser.
	// A program that signs in anew each time it runs would fill the list,
	// so it has one line, and signing it out ends all of its sign-ins.
	SignIns int `json:"signIns"`
}

// signIns lists the sign-ins of one person that still stand, or, with
// user "", those of everybody, the last used first.
func (s *Server) signIns(user string) ([]signIn, error) {
	rows, err := s.db.Query(`SELECT id, user_id, device_name, given_name, created_at, last_seen_at FROM sessions
		WHERE revoked_at IS NULL AND last_seen_at >= ? AND (? = '' OR user_id = ?) ORDER BY last_seen_at DESC, created_at DESC, id`,
		time.Now().Add(-sessionLife).Unix(), user, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []signIn
	for rows.Next() {
		var i signIn
		if err := rows.Scan(&i.id, &i.user, &i.calls, &i.given, &i.made, &i.use); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// line is what the sign-ins that share a line in the list have in common:
// for a browser its own id, for a program whose it is and what it is
// called.
func (i signIn) line() string {
	if program, is := programName(i.calls); is {
		return i.user + " " + program
	}
	return i.id
}

// views makes the list out of sign-ins. asking is the sign-in that asks.
func (s *Server) views(list []signIn, asking string) []signInView {
	watching := map[string]bool{}
	for _, w := range s.Watching() {
		watching[w.SignIn] = true
	}
	out := []signInView{}
	at := map[string]int{} // by line: its place in out
	for _, i := range list {
		n, ok := at[i.line()]
		if !ok {
			n = len(out)
			at[i.line()] = n
			kind := deviceName(i.calls)
			out = append(out, signInView{ID: i.id, Name: kind, Kind: kind, SignedInAt: i.made, LastUsedAt: i.use})
		}
		v := &out[n]
		v.SignIns++
		if i.given != "" && v.Name == v.Kind {
			v.Name = i.given
		}
		v.ThisDevice = v.ThisDevice || i.id == asking
		v.Watching = v.Watching || watching[i.id]
	}
	return out
}

// sameLine returns the ids of the sign-ins that share a line with the one
// named id, itself among them, or none if it is not one of this person's
// that still stand.
func (s *Server) sameLine(user, id string) ([]string, error) {
	list, err := s.signIns(user)
	if err != nil {
		return nil, err
	}
	line := ""
	for _, i := range list {
		if i.id == id {
			line = i.line()
		}
	}
	var out []string
	for _, i := range list {
		if line != "" && i.line() == line {
			out = append(out, i.id)
		}
	}
	return out, nil
}

// nameKept is the name that a program keeps when it signs in anew: the one
// its person gave it on the line it had in the list until now. Most programs
// sign in every time they run and never use an old sign-in again, so all of
// those run out in the end, and a name that was only on them would go too.
//
// The sign-ins that still stand know the name best, since naming a line
// writes it on all of these. When none does, the last one made has it. A
// browser keeps no name in this way: two that look the same are two devices.
func (s *Server) nameKept(user, userAgent string) (string, error) {
	program, is := programName(userAgent)
	if !is {
		return "", nil
	}
	rows, err := s.db.Query(`SELECT device_name, given_name FROM sessions WHERE user_id=?
		ORDER BY revoked_at IS NULL AND last_seen_at >= ? DESC, rowid DESC`, user, time.Now().Add(-sessionLife).Unix())
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var calls, given string
		if err := rows.Scan(&calls, &given); err != nil {
			return "", err
		}
		if name, is := programName(calls); is && name == program {
			return given, nil
		}
	}
	return "", rows.Err()
}

// asker is what can be asked of the database, by itself or in the middle
// of a transaction.
type asker interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// endSignIns signs out every sign-in that still stands and meets a
// condition, and returns their ids. The caller then hands these to ended;
// inside a transaction, once that has been committed.
func endSignIns(q asker, where string, args ...any) ([]string, error) {
	rows, err := q.Query(`UPDATE sessions SET revoked_at=? WHERE revoked_at IS NULL AND (`+where+`) RETURNING id`,
		append([]any{time.Now().Unix()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ended clears up after sign-ins that have been signed out. A film that is
// being repackaged or converted for one of them stops here. One that is
// sent as it is stops within a few seconds (see watchedStream), and nothing
// more is given out to any of them, since signInAlive says no from now on.
func (s *Server) ended(signIns []string) {
	for _, id := range signIns {
		if s.hls != nil {
			s.hls.Drop(id)
		}
		s.forgetCaps(id)
	}
}

// signOut ends the given sign-ins.
func (s *Server) signOut(signIns []string) error {
	for _, id := range signIns {
		done, err := endSignIns(s.db, `id=?`, id)
		if err != nil {
			return err
		}
		s.ended(done)
	}
	return nil
}

// handleSignIns lists the devices the person who asks is signed in on.
func (s *Server) handleSignIns(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	list, err := s.signIns(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the list of devices.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signIns": s.views(list, u.SessionID)})
}

// handleNameSignIn gives one of the asker's own devices a name, or, with an
// empty one, the name it had by itself.
func (s *Server) handleNameSignIn(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name != "" {
		if problem := unfitName(name); problem != "" {
			writeErr(w, http.StatusBadRequest, "That name cannot be used. "+problem)
			return
		}
	}
	mine, err := s.sameLine(u.ID, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the name.")
		return
	}
	if len(mine) == 0 {
		signedOutAlready(w)
		return
	}
	for _, id := range mine {
		if _, err := s.db.Exec(`UPDATE sessions SET given_name=? WHERE id=?`, name, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "Could not save the name.")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func signedOutAlready(w http.ResponseWriter) {
	writeErr(w, http.StatusNotFound, "That device is not signed in any more.")
}

// handleEndSignIn signs one of the asker's own devices out. It may be the
// one that is asking.
func (s *Server) handleEndSignIn(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	s.endLine(w, r, u.ID, chi.URLParam(r, "id"))
}

// endLine signs out one line of a person's list of devices, and answers
// the request.
func (s *Server) endLine(w http.ResponseWriter, r *http.Request, user, id string) {
	line, err := s.sameLine(user, id)
	if err == nil && len(line) == 0 {
		signedOutAlready(w)
		return
	}
	if err == nil {
		err = s.signOut(line)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not sign that device out. Try again.")
		return
	}
	for _, id := range line {
		if id == currentUser(r).SessionID {
			forgetSignInCookie(w)
		}
	}
	s.log.Printf("a device was signed out from the list of devices")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ended": len(line)})
}

// handleEndOtherSignIns signs the asker out everywhere but here.
func (s *Server) handleEndOtherSignIns(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	s.endAllOf(w, r, u.ID)
}

// endAllOf signs a person out everywhere, apart from the device that is
// asking, and answers the request.
func (s *Server) endAllOf(w http.ResponseWriter, r *http.Request, user string) {
	done, err := endSignIns(s.db, `user_id=? AND id<>?`, user, currentUser(r).SessionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not sign the devices out. Try again.")
		return
	}
	s.ended(done)
	s.log.Printf("%d sign-ins were ended together", len(done))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ended": len(done)})
}

func forgetSignInCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1, SameSite: http.SameSiteLaxMode})
}

// unfitName says what is wrong with a name for a person or a device, in a
// sentence that tells what to do, or "" if nothing is.
func unfitName(name string) string {
	if utf8.RuneCountInString(name) > 64 || len(name) > 200 {
		return "Use at most 64 letters."
	}
	for _, c := range name {
		if !unicode.IsPrint(c) {
			return "Use only letters, digits, spaces and ordinary signs."
		}
	}
	return ""
}

// deviceName makes a name for a device out of what its browser says about
// itself: "iPhone, Safari", "Windows PC, Edge", "TV". It is there to tell
// one line in a list from the next, so a rough answer will do. Two things
// it cannot know: an iPad says that it is a Mac, and of two phones of the
// same make neither says which it is. That is what giving a name is for.
func deviceName(userAgent string) string {
	if program, is := programName(userAgent); is {
		if program == "" {
			return "A program"
		}
		return "A program (" + program + ")"
	}
	kind := strings.TrimPrefix(strings.TrimPrefix(deviceKind(userAgent), "an "), "a ")
	switch kind {
	case "TV":
		return kind // what browser is in a TV means nothing to anybody
	case "another device":
		kind = "Another device"
	}
	if browser := browserName(userAgent); browser != "" {
		return kind + ", " + browser
	}
	if kind == "iPhone" || kind == "iPad" {
		// Opened from its picture on the Home Screen, the page runs without
		// Safari around it, and is signed in separately from Safari.
		return kind + ", from the Home Screen"
	}
	return kind
}

// browserName says which browser it is, or "" if it does not say. Every
// browser also names the ones it descends from, so the later names are
// looked for first. On an iPhone the others have names of their own.
func browserName(userAgent string) string {
	for _, b := range []struct{ mark, name string }{
		{"EdgiOS/", "Edge"}, {"EdgA/", "Edge"}, {"Edg/", "Edge"}, {"Edge/", "Edge"},
		{"OPR/", "Opera"}, {"OPT/", "Opera"}, {"OPiOS/", "Opera"}, {"Opera", "Opera"},
		{"SamsungBrowser/", "Samsung Internet"}, {"Vivaldi/", "Vivaldi"}, {"DuckDuckGo/", "DuckDuckGo"}, {"Ddg/", "DuckDuckGo"},
		{"FxiOS/", "Firefox"}, {"Firefox/", "Firefox"},
		{"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Chromium/", "Chrome"},
		{"Safari/", "Safari"},
	} {
		if strings.Contains(userAgent, b.mark) {
			return b.name
		}
	}
	return ""
}

// programName reports whether it is a program and not a browser that
// signed in, and what it calls itself, which may be nothing. Browsers all
// begin with "Mozilla/", for reasons lost in time; what begins otherwise
// is a program that signs in on somebody's behalf.
func programName(userAgent string) (name string, is bool) {
	if strings.Contains(userAgent, "PowerShell/") {
		return "PowerShell", true
	}
	if strings.HasPrefix(userAgent, "Mozilla/") || strings.HasPrefix(userAgent, "Opera/") {
		return "", false
	}
	name, _, _ = strings.Cut(strings.TrimSpace(userAgent), "/")
	name, _, _ = strings.Cut(name, " ")
	name = strings.Map(func(c rune) rune {
		if c == '-' || c == '_' || c == '.' || unicode.IsLetter(c) || unicode.IsDigit(c) {
			return c
		}
		return -1
	}, name)
	return clipRunes(name, 40), true
}

// clipRunes shortens a text to at most n characters.
func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// validID reports whether a route was given something that can be an id.
func validID(r *http.Request, name string) (string, bool) {
	id := chi.URLParam(r, name)
	return id, ids.Valid(id)
}
