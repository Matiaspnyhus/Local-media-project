package server

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
)

// routeTable is the complete list of things the server answers. Adding a
// route means choosing its policy here; there is no other way in.
func (s *Server) routeTable() []Route {
	return []Route{
		{"GET", "/health", Public, s.handleHealth},
		{"GET", "/api/state", Public, s.handleState},
		{"POST", "/api/login", Public, s.handleLogin},

		{"GET", "/api/setup/folders", SetupLocal, s.handleFolders},
		{"POST", "/api/setup", SetupLocal, s.handleSetup},

		{"POST", "/api/new-password/code", ThisPC, s.handleNewPasswordCode},
		{"POST", "/api/new-password/check", ThisPC, s.handleNewPasswordCheck},
		{"POST", "/api/new-password", ThisPC, s.handleNewPassword},

		{"POST", "/api/logout", Session, s.handleLogout},
		{"PUT", "/api/account/password", Session, s.handleChangePassword},
		{"GET", "/api/sign-ins", Session, s.handleSignIns},
		{"PUT", "/api/sign-ins/{id}/name", Session, s.handleNameSignIn},
		{"DELETE", "/api/sign-ins/{id}", Session, s.handleEndSignIn},
		{"POST", "/api/sign-ins/end-others", Session, s.handleEndOtherSignIns},
		{"POST", "/api/capabilities", Session, s.handleCapabilities},
		{"GET", "/api/home", Session, s.handleHome},
		{"GET", "/api/movies", Session, s.handleMovies},
		{"GET", "/api/shows", Session, s.handleShows},
		{"GET", "/api/shows/{id}", Session, s.handleShow},
		{"GET", "/api/search", Session, s.handleSearch},
		{"POST", "/api/items/{id}/play", Session, s.handlePlay},
		{"GET", "/api/items/{id}/poster", Session, s.handlePoster},
		{"PUT", "/api/items/{id}/progress", Session, s.handleProgress},
		{"PUT", "/api/items/{id}/choice", Session, s.handleChoice},
		{"POST", "/api/items/{id}/open-local", Session, s.handleOpenLocal},
		{"GET", "/api/items/{id}/handoff", Session, s.handleHandoff},
		{"GET", "/api/items/{id}/handoff.xspf", Session, s.handleHandoffXSPF},
		{"GET", "/api/files/{fileID}/subtitles/{key}", Session, s.handleSubtitle},
		{"POST", "/api/hls/{token}/stop", Session, s.handleHLSStop},
		{"GET", "/api/prefs", Session, s.handleGetPrefs},
		{"PUT", "/api/prefs", Session, s.handleSetPrefs},
		{"GET", "/api/diagnostics", Session, s.handleDiagnostics},
		{"GET", "/api/connect", Session, s.handleConnect},
		{"GET", "/api/connect/qr.png", Session, s.handleQR},
		{"POST", "/api/client-events", Session, s.handleClientEvent},

		{"GET", "/api/people", Owner, s.handlePeople},
		{"POST", "/api/people", Owner, s.handleAddPerson},
		{"PUT", "/api/people/{id}/password", Owner, s.handleSetPersonPassword},
		{"DELETE", "/api/people/{id}", Owner, s.handleRemovePerson},
		{"DELETE", "/api/people/{id}/sign-ins", Owner, s.handleEndPersonSignIns},
		{"DELETE", "/api/people/{id}/sign-ins/{signIn}", Owner, s.handleEndPersonSignIn},
		{"GET", "/api/folders", Owner, s.handleFolders},
		{"GET", "/api/libraries", Owner, s.handleLibraries},
		{"POST", "/api/libraries", Owner, s.handleAddLibrary},
		{"POST", "/api/libraries/scan", Owner, s.handleScan},
		{"GET", "/api/support-bundle", Owner, s.handleSupportBundle},
		{"GET", "/api/settings", Owner, s.handleSettings},
		{"GET", "/api/update", Owner, s.handleUpdateStatus},
		{"POST", "/api/update/check", Owner, s.handleUpdateCheck},
		{"POST", "/api/update/install", Owner, s.handleUpdateInstall},
		{"POST", "/api/update/undo", Owner, s.handleUpdateUndo},
		{"PUT", "/api/settings/auto-update", Owner, s.handleSetAutoUpdate},
		{"PUT", "/api/settings/tmdb", Owner, s.handleSetTMDB},
		{"PUT", "/api/settings/online", Owner, s.handleSetOnline},

		{"GET", "/stream/{fileID}", SignedLink, s.handleStream},
		{"GET", "/hls/{token}/index.m3u8", SignedLink, s.handleHLSList},
		{"GET", "/hls/{token}/init.mp4", SignedLink, s.handleHLSInit},
		{"GET", "/hls/{token}/seg-{n}.m4s", SignedLink, s.handleHLSSegment},
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": s.version})
}

// handleState tells the page which screen to show. It is public, so it
// reveals nothing beyond "set up or not" and the caller's own sign-in.
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"setupDone": s.setupDone.Load(), "version": s.version, "user": nil}
	if u := s.userFromRequest(r); u != nil {
		s.renewCookie(w, r, u)
		out["user"] = map[string]string{"name": u.Name, "role": u.Role}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleFolders lists folders of the PC for the folder picker. It is a
// question, but one that opens what it is asked about, so it answers the
// program's own page only, as everything does that changes something.
func (s *Server) handleFolders(w http.ResponseWriter, r *http.Request) {
	if !fromOurPage(r) {
		writeErr(w, http.StatusForbidden, notOurPage)
		return
	}
	l, err := library.ListDirs(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, sentence(err))
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
		Folder   string `json:"folder"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, "Choose a user name.")
		return
	}
	if problem := unfitName(in.Name); problem != "" {
		writeErr(w, http.StatusBadRequest, "That user name cannot be used. "+problem)
		return
	}
	if in.Folder == "" {
		writeErr(w, http.StatusBadRequest, "Choose the folder that holds your videos.")
		return
	}
	hash, ok := s.readyPassword(w, r, in.Password)
	if !ok {
		return
	}
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.setupDone.Load() {
		writeErr(w, http.StatusConflict, "Setup is already finished.")
		return
	}
	libID, err := library.Add(s.db, in.Folder)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	userID := ids.New()
	if _, err := s.db.Exec(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,?,?,?,?)`,
		userID, in.Name, hash, "owner", time.Now().Unix()); err != nil {
		s.db.Exec(`DELETE FROM libraries WHERE id=?`, libID)
		writeErr(w, http.StatusInternalServerError, "Could not create the account.")
		return
	}
	s.setupDone.Store(true)
	res, err := library.Scan(s.db, libID)
	if err != nil {
		s.log.Printf("first scan failed: %v", err)
	}
	s.log.Printf("setup finished; first scan found %d video files", res.Total)
	s.inspectSoon()
	s.enrichSoon()
	if err := s.startSession(w, r, userID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "Account created, but sign-in failed. Please sign in.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scan": res})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	id, hash, err := s.personNamed(in.Name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not sign in. Try again.")
		return
	}
	switch s.tryPassword(w, r, triesFrom(r), passwordTry{name: in.Name, whom: id, hash: hash, given: in.Password}) {
	case tryAnswered:
		return
	case tryWrong:
		s.log.Printf("failed sign-in from %s", clientIP(r))
		fallthrough
	case tryWrongAgain: // the log tells of it already
		writeErr(w, http.StatusUnauthorized, "Wrong user name or password.")
		return
	}
	if err := s.startSession(w, r, id, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not sign in. Try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.signOut([]string{currentUser(r).SessionID}); err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not sign out just now. Try again.")
		return
	}
	forgetSignInCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	itemID := chi.URLParam(r, "id")
	var in struct {
		PositionMs int64 `json:"positionMs"`
		DurationMs int64 `json:"durationMs"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !ids.Valid(itemID) || in.PositionMs < 0 || in.DurationMs < 0 {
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
		in.PositionMs, in.DurationMs = max(in.PositionMs-ahead, 0), max(in.DurationMs-ahead, 0)
	}
	played := 0
	if in.DurationMs > 0 && in.PositionMs*100 >= in.DurationMs*92 {
		played = 1
	}
	_, err := s.db.Exec(`INSERT INTO progress(user_id,item_id,position_ms,duration_ms,played,updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,item_id) DO UPDATE SET position_ms=excluded.position_ms, duration_ms=excluded.duration_ms,
		played=excluded.played, updated_at=excluded.updated_at`, u.ID, itemID, in.PositionMs, in.DurationMs, played, time.Now().Unix())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save progress.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"urls": s.LANURLs()})
}

// handleQR draws a QR code for one of the server's own home addresses. It
// takes an index, never a caller-supplied address.
func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	urls := s.LANURLs()
	i, _ := strconv.Atoi(r.URL.Query().Get("i"))
	if i < 0 || i >= len(urls) {
		writeErr(w, http.StatusNotFound, "No home network address found.")
		return
	}
	png, err := qrcode.Encode(urls[i], qrcode.Medium, 320)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not draw the code.")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	noStore(w)
	w.Write(png)
}

func (s *Server) handleClientEvent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind   string `json:"kind"`
		ItemID string `json:"itemId"`
		Detail string `json:"detail"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ev := clientEvent{Time: time.Now().UTC().Format(time.RFC3339), Kind: clip(in.Kind, 40), Detail: clip(in.Detail, 300), UserAgent: clip(r.UserAgent(), 200)}
	if ids.Valid(in.ItemID) {
		s.db.QueryRow(`SELECT f.rel_path FROM versions v JOIN files f ON f.version_id=v.id WHERE v.item_id=? LIMIT 1`, in.ItemID).Scan(&ev.File)
	}
	s.events.add(ev)
	s.log.Printf("client event %s: %s", oneLine(ev.Kind), oneLine(ev.Detail))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func (s *Server) handleLibraries(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT l.id, l.name, l.path, (SELECT count(*) FROM files f WHERE f.library_id=l.id AND f.missing=0) FROM libraries l ORDER BY l.created_at`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read the folders.")
		return
	}
	defer rows.Close()
	type lib struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Path  string `json:"path"`
		Files int    `json:"files"`
	}
	out := []lib{}
	for rows.Next() {
		var l lib
		rows.Scan(&l.ID, &l.Name, &l.Path, &l.Files)
		out = append(out, l)
	}
	writeJSON(w, http.StatusOK, map[string]any{"libraries": out})
}

func (s *Server) handleAddLibrary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Folder string `json:"folder"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	id, err := library.Add(s.db, in.Folder)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, _ := library.Scan(s.db, id)
	s.inspectSoon()
	s.enrichSoon()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scan": res})
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	res, err := s.scanAll()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "The scan failed.")
		return
	}
	s.inspectSoon()
	s.enrichSoon()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scan": res})
}

func (s *Server) scanAll() (library.ScanResult, error) {
	var total library.ScanResult
	rows, err := s.db.Query(`SELECT id FROM libraries`)
	if err != nil {
		return total, err
	}
	var libs []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		libs = append(libs, id)
	}
	rows.Close()
	for _, id := range libs {
		res, err := library.Scan(s.db, id)
		if err != nil {
			s.log.Printf("scan failed: %v", err)
			continue
		}
		total.Added += res.Added
		total.Moved += res.Moved
		total.Missing += res.Missing
		total.Total += res.Total
	}
	return total, nil
}

// ScanAll rescans every library; main calls it at start-up.
func (s *Server) ScanAll() {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if res, err := s.scanAll(); err == nil {
		s.log.Printf("scan: %d video files, %d new, %d moved, %d missing", res.Total, res.Added, res.Moved, res.Missing)
	}
	s.inspectSoon()
	s.enrichSoon()
}

// handleStream serves the original file with range requests. Its policy is
// SignedLink: the address must carry a signature made by handlePlay that has
// not expired and whose session is still signed in.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "fileID")
	q := r.URL.Query()
	exp, err := strconv.ParseInt(q.Get("e"), 10, 64)
	sessionID, sig := q.Get("s"), q.Get("g")
	if err != nil || !ids.Valid(fileID) || !ids.Valid(sessionID) ||
		!auth.VerifyLink(s.linkKey, fileID, exp, sessionID, sig) || time.Now().Unix() > exp {
		writeErr(w, http.StatusForbidden, "This link is not valid any more.")
		return
	}
	if !s.signInAlive(sessionID) {
		writeErr(w, http.StatusForbidden, "This link is not valid any more.")
		return
	}
	var libPath, rel, container string
	err = s.db.QueryRow(`SELECT l.path, f.rel_path, f.container FROM files f JOIN libraries l ON l.id=f.library_id WHERE f.id=?`, fileID).Scan(&libPath, &rel, &container)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	f, st, err := openMedia(libPath, rel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "That file is not available right now.")
		return
	}
	defer f.Close()
	s.lastStream.Store(time.Now().Unix())
	if ct := mediaType(rel, container); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	noStore(w)
	http.ServeContent(&watchedStream{ResponseWriter: w, s: s, sessionID: sessionID, checked: time.Now()}, r, "", st.ModTime(), f)
}

// streamCheckEvery is how often a file that is being sent looks up whether
// its sign-in still stands. It is a variable so that tests need not wait.
var streamCheckEvery = 5 * time.Second

// watchedStream is the answer to one request for an original file. A
// player outside the browser may read a whole film in a single request
// that lasts for hours, and the sign-in is otherwise looked at only when a
// request begins. So it is looked at again every few seconds while the file
// is being sent: once the sign-in has been signed out or has run out, the
// connection is cut, and the player is refused when it asks again.
//
// The same moments say that somebody is still watching, which is what
// keeps an update from restarting the program under them (see IdleFor).
type watchedStream struct {
	http.ResponseWriter
	s         *Server
	sessionID string
	checked   time.Time
}

func (w *watchedStream) Write(p []byte) (int, error) {
	if now := time.Now(); now.Sub(w.checked) >= streamCheckEvery {
		w.checked = now
		if !w.s.signInAlive(w.sessionID) {
			// How a handler tells the server to drop the connection at
			// once, without this counting as a fault of the program.
			panic(http.ErrAbortHandler)
		}
		w.s.lastStream.Store(now.Unix())
	}
	return w.ResponseWriter.Write(p)
}

// handleSupportBundle builds the one file the owner sends back after a
// checklist: what the program is, what failed to play, and recent log lines.
// No video, no passwords, and no addresses, secrets or names of people (see
// scrub.go).
func (s *Server) handleSupportBundle(w http.ResponseWriter, r *http.Request) {
	clean, err := s.scrubber()
	if err != nil {
		s.log.Printf("the support bundle could not be made: %s", s.pathless(err.Error()))
		writeErr(w, http.StatusInternalServerError, "The support bundle could not be made just now. Please try again in a moment.")
		return
	}
	var items, missing, libs, users int
	s.db.QueryRow(`SELECT count(*) FROM files WHERE missing=0`).Scan(&items)
	s.db.QueryRow(`SELECT count(*) FROM files WHERE missing=1`).Scan(&missing)
	s.db.QueryRow(`SELECT count(*) FROM libraries`).Scan(&libs)
	s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&users)
	byExt := map[string]int{}
	if rows, err := s.db.Query(`SELECT rel_path FROM files WHERE missing=0`); err == nil {
		for rows.Next() {
			var rel string
			rows.Scan(&rel)
			byExt[strings.ToLower(filepath.Ext(rel))]++
		}
		rows.Close()
	}
	info := map[string]any{
		"version": s.version, "schema": db.SchemaVersion(), "os": runtime.GOOS, "arch": runtime.GOARCH,
		"created": time.Now().UTC().Format(time.RFC3339), "videoFiles": items, "missingFiles": missing,
		"folders": libs, "users": users, "filesByType": byExt, "homeAddresses": len(s.LANURLs()),
		"requestedFrom": clean.name(clip(r.UserAgent(), 200)),
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="localmedia-support-`+time.Now().UTC().Format("20060102-150405")+`.zip"`)
	noStore(w)
	zw := zip.NewWriter(w)
	defer zw.Close()
	add := func(name string, v any) {
		f, err := zw.Create(name)
		if err != nil {
			return
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		enc.Encode(v)
	}
	// What the library could not match online, so the recogniser can be
	// improved. These are titles as read from file names, nothing more.
	unmatched := []string{}
	if rows, err := s.db.Query(`SELECT kind || ': ' || title || CASE WHEN year>0 THEN ' (' || year || ')' ELSE '' END FROM items WHERE kind IN ('movie','show') AND lookup_state=2 ORDER BY sort_title LIMIT 2000`); err == nil {
		for rows.Next() {
			var line string
			rows.Scan(&line)
			unmatched = append(unmatched, clean.name(line))
		}
		rows.Close()
	}
	lastProblem, _ := s.lookupErr.Load().(string)
	info["onlineLookups"] = map[string]any{"keySaved": s.setting("tmdb_key") != "", "on": s.lookupsOn(), "lastProblem": clean.text(lastProblem)}
	info["converter"] = map[string]any{"found": s.hls != nil, "inspectorFound": s.ffprobe != ""}
	add("info.json", info)
	add("not-found-online.json", unmatched)
	// What players and the converter reported is scrubbed like the log:
	// either can quote an address or a link.
	problems := s.events.all()
	for i := range problems {
		problems[i].Kind, problems[i].Detail = clean.text(problems[i].Kind), clean.text(problems[i].Detail)
		problems[i].File, problems[i].UserAgent = clean.name(problems[i].File), clean.name(problems[i].UserAgent)
	}
	add("playback-problems.json", problems)
	devices := s.deviceReports()
	for _, d := range devices {
		if browser, ok := d["browser"].(string); ok {
			d["browser"] = clean.name(browser)
		}
	}
	add("devices.json", devices)
	if f, err := zw.Create("log.txt"); err == nil {
		f.Write([]byte(clean.text(string(s.log.tail(512 << 10)))))
	}
	if f, err := zw.Create("README.txt"); err == nil {
		f.Write([]byte("Local Media support bundle.\r\n\r\nContains: program version, counts of files by type, the names of films that failed to play or\r\nwere not found online, what each signed-in browser said it can play (devices.json), and recent\r\nlog lines.\r\nTaken out of all of it: network addresses, whatever could be a secret, and the names of the\r\npeople who sign in (a film with such a name in its title has [name] there).\r\nContains no video, no passwords and no list of your whole library.\r\n\r\nAttach this file to the chat. Do not post it on GitHub.\r\n"))
	}
}

var _ = errors.New
