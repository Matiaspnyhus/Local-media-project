// Package server is the HTTP layer. Every route is declared in routes.go
// with a policy that says who may call it; a route without one stops the
// server from starting.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/hls"
	"github.com/Matiaspnyhus/Local-media-project/internal/library"
	"github.com/Matiaspnyhus/Local-media-project/internal/metadata"
	"github.com/Matiaspnyhus/Local-media-project/internal/playback"
)

// Policy says who may call a route.
type Policy int

const (
	// PolicyUnset is the zero value; a route left at it is a startup error.
	PolicyUnset Policy = iota
	// Public needs no sign-in. Only the sign-in page, its assets, the
	// health check and the sign-in call itself are public.
	Public
	// SetupLocal is allowed only before setup is finished, and only from
	// the PC the server runs on.
	SetupLocal
	// Session needs a signed-in user.
	Session
	// Owner needs the signed-in owner.
	Owner
	// SignedLink needs a valid, unexpired signature in the address. It is
	// for players that fetch media without the browser's sign-in.
	SignedLink
	// ThisPC is allowed only from the PC the server runs on, once setup is
	// finished, and needs no sign-in: it is for setting a new password when
	// the old one is forgotten. Each of its handlers asks for a proof of
	// its own besides (see newpassword.go).
	ThisPC
)

func (p Policy) String() string {
	return [...]string{"unset", "public", "setup-local", "session", "owner", "signed-link", "this-pc"}[p]
}

// Route is one entry in the route table.
type Route struct {
	Method  string
	Pattern string
	Policy  Policy
	Handler http.HandlerFunc
}

// Config is what New needs.
type Config struct {
	DB      *sql.DB
	DataDir string
	Version string
	Port    int
	Assets  fs.FS // the built web app
	LogOut  io.Writer
	FFprobe string  // path to ffprobe; "" means files are not inspected
	FFmpeg  string  // path to ffmpeg; "" means nothing can be repackaged or converted
	Update  Updater // nil when this copy cannot update itself
}

// Server holds the state behind the routes.
type Server struct {
	db         *sql.DB
	dataDir    string
	version    string
	port       int
	assets     fs.FS
	linkKey    []byte
	setupDone  atomic.Bool
	limiter    *loginLimiter
	log        *logger
	events     *eventLog
	folders    turn // held while the library folders are looked through or changed, see looks.go
	keep       *keeper
	saves      saves // whether what viewers do can be saved, see notices.go
	ffprobe    string
	ffmpeg     string
	hls        *hls.Manager // nil when there is no ffmpeg
	inspectMu  sync.Mutex
	inspecting atomic.Bool
	inspectAsk atomic.Bool // files are to be inspected
	inspectRun atomic.Bool // and somebody is at it
	background sync.WaitGroup
	update     Updater
	lastStream atomic.Int64
	enriching  atomic.Bool
	lookupErr  atomic.Value // string: why the last round of lookups stopped
	// newTMDB builds the lookup client; tests replace it.
	newTMDB func(key string) *metadata.Client
	capsMu  sync.Mutex
	caps    map[string]*playback.Caps // by session; the database holds them too (see capsFor)
	// converting is the file each open conversion reads, by chunk token.
	// It is how the file's folder is taken out of anything the converter
	// says about it before that is logged (see pathless).
	convMu     sync.Mutex
	converting map[string]string
	helpers    *helpers        // shared and limited runs of ffmpeg and ffprobe, see helpers.go
	watch      *watchers       // who is watching right now, see watching.go
	names      map[string]bool // what the PC is called on the network, see answersTo
	opens      *openLimiter    // how often the PC's video player may be started, see routes_handoff.go
	uses       *useNotes       // when each sign-in was last used, see signins.go
	reset      *passwordCode   // the way back in when the password is forgotten, see newpassword.go
	ctx        context.Context
	stop       context.CancelFunc
	handler    http.Handler
	routes     []Route
}

type ctxKey int

const userKey ctxKey = 1

// User is the signed-in user attached to a request.
type User struct {
	ID        string
	Name      string
	Role      string
	SessionID string
	// SignInEnds is when this sign-in runs out if it is not used again
	// (Unix seconds). Nothing handed out under it may claim to last longer.
	SignInEnds int64
}

const (
	cookieName  = "lm_session"
	sessionLife = 180 * 24 * time.Hour // counted from the last use, see signins.go
	linkLife    = 12 * time.Hour
)

// New builds the server and checks the route table.
func New(cfg Config) (*Server, error) {
	s := &Server{
		db: cfg.DB, dataDir: cfg.DataDir, version: cfg.Version, port: cfg.Port, assets: cfg.Assets,
		limiter: newLoginLimiter(), events: &eventLog{}, update: cfg.Update, ffprobe: cfg.FFprobe, caps: map[string]*playback.Caps{},
		helpers: newHelpers(), watch: newWatchers(), opens: newOpenLimiter(), uses: newUseNotes(), reset: newPasswordCode(),
	}
	if name, err := pcName(); err == nil {
		s.names = namesOf(name)
	}
	s.keep, s.folders = newKeeper(), make(turn, 1)
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.newTMDB = metadata.New
	s.lookupErr.Store("")
	var err error
	if s.log, err = newLogger(cfg.DataDir, cfg.LogOut); err != nil {
		return nil, err
	}
	if s.linkKey, err = s.loadOrCreateKey("link_key"); err != nil {
		return nil, err
	}
	// Before anything can be written to the cache. The program takes its
	// port before it comes here, which stops the usual second copy (the
	// Start-menu entry pressed while a copy is running) before it can
	// remove that copy's chunks. Nothing stops a copy started on purpose
	// with another port on the same data folder: it removes them here,
	// whether or not it finds a converter, as the converter's own start
	// below always has when there is one.
	removeLeftovers(cfg.DataDir)
	if cfg.FFmpeg != "" {
		s.ffmpeg = cfg.FFmpeg
		if s.hls, err = hls.New(cfg.FFmpeg, filepath.Join(cfg.DataDir, "cache", "chunks")); err != nil {
			return nil, err
		}
		// The converter's own lines quote ffmpeg, which names files by
		// their full path.
		s.hls.Log = func(format string, args ...any) { s.log.Printf("%s", s.pathless(fmt.Sprintf(format, args...))) }
		s.askConverterSoon()
	}
	var users int
	if err := s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil {
		return nil, err
	}
	s.setupDone.Store(users > 0)

	s.routes = s.routeTable()
	if err := checkRoutes(s.routes); err != nil {
		return nil, err
	}
	mux := chi.NewRouter()
	for _, rt := range s.routes {
		mux.Method(rt.Method, rt.Pattern, s.guard(rt))
	}
	mux.NotFound(s.guard(Route{Method: "GET", Pattern: "/*", Policy: Public, Handler: s.handleAsset}))
	s.handler = mux
	return s, nil
}

// checkRoutes refuses a table in which any route lacks a policy.
func checkRoutes(routes []Route) error {
	for _, rt := range routes {
		if rt.Policy <= PolicyUnset || rt.Policy > ThisPC || rt.Handler == nil {
			return fmt.Errorf("route %s %s has no access policy; refusing to start", rt.Method, rt.Pattern)
		}
	}
	return nil
}

// Close releases the log file. The database belongs to the caller.
func (s *Server) Close() error {
	s.stop()
	if s.hls != nil {
		s.hls.Close() // stops every conversion and removes its chunks
	}
	s.letGo() // let running inspection and lookups notice
	return s.log.file.Close()
}

// closePatience is how long the program waits, when it is being closed, for
// what it is doing by itself.
var closePatience = 10 * time.Second

// letGo waits until everything the program does by itself has ended. All of
// it ends as soon as it is told to. But should something hang after all, on a
// drive that does not answer for one, it must not keep the program from being
// closed: nobody could then start it again, and no update could be put in.
func (s *Server) letGo() {
	ended := make(chan struct{})
	go func() { s.background.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(closePatience):
		s.log.Printf("closed while something was still going on that did not end when it was told to")
	}
}

// inspectSoon has new and changed files inspected in the background. If
// that is going on already, those that have turned up since come after it.
func (s *Server) inspectSoon() {
	s.inspectAsk.Store(true)
	if !s.inspectRun.CompareAndSwap(false, true) {
		return
	}
	s.background.Add(1)
	ffprobe := s.ffprobe
	go func() {
		defer s.background.Done()
		defer func() {
			s.inspectRun.Store(false)
			if s.inspectAsk.Load() && s.ctx.Err() == nil {
				s.inspectSoon() // it was asked for at the last moment
			}
		}()
		defer s.survive("inspecting files")
		for s.inspectAsk.Swap(false) && s.ctx.Err() == nil {
			s.inspect(ffprobe)
			// By its fingerprint a file is known again when it has been
			// moved. That is found out also where there is no inspector.
			// (It can take long, and new films are inspected first.)
			if err := library.PrintPending(s.ctx, s.db, s.inspectAsk.Load); err != nil && s.ctx.Err() == nil {
				s.cannot("remember what the files look like", err)
			}
		}
	}()
}

func (s *Server) inspect(ffprobe string) {
	if ffprobe == "" {
		return
	}
	s.inspectMu.Lock() // one background job at a time
	defer s.inspectMu.Unlock()
	s.inspecting.Store(true)
	defer s.inspecting.Store(false)
	res, err := library.Inspect(s.ctx, s.db, ffprobe, s.version)
	if err != nil && s.ctx.Err() == nil {
		s.cannot("inspect files", err)
	}
	if res.Inspected+res.Failed > 0 {
		s.log.Printf("inspected %d files, %d could not be read", res.Inspected, res.Failed)
	}
	if res.GivenUp > 0 {
		s.log.Printf("%d files cannot be opened; they are tried again less and less often", res.GivenUp)
	}
	for _, line := range strings.Split(strings.TrimSpace(res.Crashed), "\n") {
		if line != "" {
			s.log.Printf("left out: %s", oneLine(line))
		}
	}
	s.inspectorFails(res)
	if next, err := library.NextTry(s.db); err == nil {
		s.keep.inspectIn(next)
	}
}

// survive is deferred by everything the program does by itself, beside
// answering requests. A fault there would otherwise end the program for
// everyone in the house, and again soon after every start, as the same
// file is still there. It is written to the log instead, and the work is
// taken up again the next time it is due.
func (s *Server) survive(doing string) {
	if fault := recover(); fault != nil {
		s.log.Printf("a fault in the program while %s: %v\n%s", doing, fault, debug.Stack())
	}
}

func (s *Server) setting(key string) string {
	var v []byte
	s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	return string(v)
}

func (s *Server) setSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, []byte(value))
	return err
}

func (s *Server) artworkDir() string { return filepath.Join(s.dataDir, "artwork") }

// lookupsOn reports whether online lookups may run: a key is saved and the
// owner has not switched them off.
func (s *Server) lookupsOn() bool {
	return s.setting("tmdb_key") != "" && s.setting("online_lookups") != "off"
}

// enrichSoon looks new films and shows up in the background.
func (s *Server) enrichSoon() {
	if !s.lookupsOn() || !s.enriching.CompareAndSwap(false, true) {
		return
	}
	s.background.Add(1)
	go func() {
		defer s.background.Done()
		defer s.survive("looking titles up")
		defer s.enriching.Store(false)
		s.inspectMu.Lock()
		defer s.inspectMu.Unlock()
		s.lookupErr.Store("")
		sum, err := metadata.Enrich(s.ctx, s.db, s.newTMDB(s.setting("tmdb_key")), s.artworkDir())
		if err != nil && s.ctx.Err() == nil {
			s.lookupErr.Store(err.Error())
			s.log.Printf("online lookups stopped: %v", err)
		}
		if sum.Found+sum.NotFound > 0 {
			s.log.Printf("online lookups: %d found, %d not found", sum.Found, sum.NotFound)
		}
	}()
}

// EnrichNow runs lookups and waits; tests use it.
func (s *Server) EnrichNow() {
	if s.lookupsOn() {
		metadata.Enrich(s.ctx, s.db, s.newTMDB(s.setting("tmdb_key")), s.artworkDir())
	}
}

// InspectNow inspects pending files and waits; tests use it.
func (s *Server) InspectNow() {
	s.inspect(s.ffprobe)
	library.PrintPending(s.ctx, s.db, func() bool { return false })
}

// Routes returns the route table (used by tests to prove nothing is open).
func (s *Server) Routes() []Route { return s.routes }

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func (s *Server) loadOrCreateKey(name string) ([]byte, error) {
	var key []byte
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, name).Scan(&key)
	if err == nil && len(key) == 32 {
		return key, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	key = make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	_, err = s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, name, key)
	return key, err
}

// barePage begins a page the server writes itself: one message for somebody
// it does not let in, who gets nothing of the web app. So the app's colours,
// by day and in the evening, are repeated here; web/colours_test.go holds
// them against the list in web/src/styles.css.
const barePage = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark"><title>Local Media</title><style>
body{background:#e8ebdf;color:#1d2822;font:1rem/1.5 system-ui,sans-serif;margin:2rem;max-width:32rem}
h1{font:700 1.7rem/1.25 Cambria,Georgia,serif}
@media(prefers-color-scheme:dark){body{background:#18211d;color:#f1eee2}}
</style>`

// guard wraps a handler with the checks its policy demands.
func (s *Server) guard(rt Route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src 'self' blob:; worker-src 'self' blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")

		// Before anything else: was the request sent to an address that is
		// this server's own? (See answersTo for why that matters.)
		if !s.answersTo(r.Host) {
			s.refuseName(w, r)
			return
		}
		local := onThisPC(r)
		// Until the owner has finished setup, the server answers only the
		// PC it runs on. Otherwise anyone on the Wi-Fi could claim it.
		if !s.setupDone.Load() && !local && rt.Pattern != "/health" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, barePage+`<h1>Setup is not finished</h1><p>Finish the setup in the browser on the PC that runs Local Media, then open this page again.</p>`)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !sameOrigin(r) || r.Header.Get("X-Requested-With") != "localmedia" {
				writeErr(w, http.StatusForbidden, notOurPage)
				return
			}
		}
		switch rt.Policy {
		case Public:
		case SetupLocal:
			if s.setupDone.Load() {
				writeErr(w, http.StatusConflict, "Setup is already finished.")
				return
			}
			if !local {
				writeErr(w, http.StatusForbidden, "Setup can only be done on the PC that runs Local Media.")
				return
			}
		case Session, Owner:
			u, err := s.userFromRequest(r)
			if err != nil {
				s.cannotSignIn(w, err)
				return
			}
			if u == nil {
				writeErr(w, http.StatusUnauthorized, "Please sign in.")
				return
			}
			if rt.Policy == Owner && u.Role != "owner" {
				writeErr(w, http.StatusForbidden, "Only the owner can do this.")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				s.renewCookie(w, r, u)
			}
			r = r.WithContext(context.WithValue(r.Context(), userKey, u))
		case ThisPC:
			if !s.setupDone.Load() {
				writeErr(w, http.StatusConflict, "Local Media has not been set up yet.")
				return
			}
			if !local {
				writeErr(w, http.StatusForbidden, fmt.Sprintf("This can only be done on the PC that runs Local Media, at http://localhost:%d there.", s.port))
				return
			}
		case SignedLink:
			// The handler verifies the signature; it needs the route's
			// own parameters to do so.
		default:
			writeErr(w, http.StatusInternalServerError, "Route has no policy.")
			return
		}
		rt.Handler(s.watched(w, r, rt), r)
	}
}

func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(userKey).(*User)
	return u
}

// userFromRequest says who is asking, by the sign-in cookie, or nil if that
// is nobody who is signed in. Being asked with a sign-in is a use of it. An
// error says that it cannot be found out: to be told to sign in would then
// send people to look for the fault with themselves.
func (s *Server) userFromRequest(r *http.Request) (*User, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, nil
	}
	var u User
	var used int64
	err = s.db.QueryRow(`SELECT u.id, u.name, u.role, s.id, s.last_seen_at FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL`, auth.HashToken(c.Value)).Scan(&u.ID, &u.Name, &u.Role, &u.SessionID, &used)
	if notThere(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if signInExpired(used) {
		return nil, nil
	}
	u.SignInEnds = time.Unix(used, 0).Add(sessionLife).Unix()
	s.noteUse(u.SessionID, used)
	return &u, nil
}

// cannotSignIn answers when the accounts or the sign-ins cannot be read or
// written. It is nothing that the person who asks has got wrong, and the
// owner cannot be told on the first screen: nobody gets that far.
func (s *Server) cannotSignIn(w http.ResponseWriter, err error) {
	s.cannot("look up who is signed in", err)
	cause := db.Cause(err)
	text := "Nobody can be signed in at the moment, because " + cannotSave[cause] + "."
	if cause == db.Damaged {
		text = "Nobody can be signed in at the moment, because the file in which Local Media keeps the accounts is damaged. Close Local Media on the PC and start it again: it then uses the newest good copy of that file."
	}
	writeErr(w, http.StatusInternalServerError, text)
}

// notThere reports whether the database has answered, and what was asked for
// is not in it.
func notThere(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// signInExpired reports whether a sign-in last used at used (in Unix
// seconds) has run out.
func signInExpired(used int64) bool {
	return time.Since(time.Unix(used, 0)) > sessionLife
}

// signInAlive reports whether the sign-in with this id may still be used:
// it exists, has not been signed out and has not run out. Everything
// handed out under a sign-in ends with it, by this one test: links to
// original files and the addresses of chunks, which work without the
// cookie, as much as the cookie itself.
func (s *Server) signInAlive(sessionID string) bool {
	var used int64
	var revoked sql.NullInt64
	if err := s.db.QueryRow(`SELECT last_seen_at, revoked_at FROM sessions WHERE id=?`, sessionID).Scan(&used, &revoked); err != nil || revoked.Valid {
		return false
	}
	return !signInExpired(used)
}

// startSession signs a person in on the browser that sent r. hash is their
// password as it was stored when it was checked: if it has been replaced
// since, which ended every sign-in made with it, no new one is made.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID, hash string) error {
	secret, tokenHash := auth.NewToken()
	now := time.Now().Unix()
	device := clip(r.UserAgent(), 300)
	given, err := s.nameKept(userID, device)
	if err != nil { // not worth refusing a sign-in for
		s.log.Printf("the name of a program could not be looked up: %s", s.pathless(err.Error()))
	}
	res, err := s.db.Exec(`INSERT INTO sessions(id, token_hash, user_id, device_name, given_name, created_at, last_seen_at)
		SELECT ?, ?, id, ?, ?, ?, ? FROM users WHERE id=? AND password_hash=?`, newID(), tokenHash, device, given, now, now, userID, hash)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errPasswordMoved
	}
	setSignInCookie(w, secret)
	return nil
}

func setSignInCookie(w http.ResponseWriter, secret string) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(sessionLife.Seconds()),
		// No Secure flag: the server must work over plain HTTP at home.
	})
}

// isLoopback reports whether the request came from the PC itself. It looks
// only at the real connection, never at headers a client could forge.
func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// pcName is what the PC calls itself on the network. It is a variable so
// that tests do not depend on the machine they run on.
var pcName = os.Hostname

// namesOf lists the names other devices at home may know a PC by: its own
// name as it is, the short form of it, and the short form with ".local"
// (how phones and Macs find a PC by name on a home network). Nothing else:
// "mediapc.example.com" is somebody else's name to give out.
func namesOf(name string) map[string]bool {
	names := map[string]bool{}
	name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if name == "" {
		return names
	}
	short, _, _ := strings.Cut(name, ".")
	names[name] = true
	if short != "" {
		names[short], names[short+".local"] = true, true
	}
	return names
}

// hostName is the name part of the address a request was sent to (its Host
// header), in lower case, without the port and without the brackets around
// an IPv6 address. It is "" for anything that is not a name and a port.
func hostName(host string) string {
	if h, port, err := net.SplitHostPort(host); err == nil {
		for _, c := range port {
			if c < '0' || c > '9' {
				return ""
			}
		}
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return strings.ToLower(host)
}

// answersTo reports whether host, the address a request says it was sent
// to, is one of this server's own: an address written as numbers,
// "localhost", or the PC's own name.
//
// Why it matters. A browser decides which page may talk to which server by
// the name in the address. Somebody who owns a name on the internet can
// make it point at this PC, or at 127.0.0.1, after a page of theirs has
// loaded in a browser at home ("DNS rebinding"). Their page then talks to
// this server as if it were the server's own page, and on the PC itself it
// arrives from the PC. The one thing that gives it away is the name, which
// the browser sends along; so a name that is not this server's is answered
// with nothing. An address written as numbers cannot be pointed elsewhere.
func (s *Server) answersTo(host string) bool {
	name := hostName(host)
	if name == "" {
		return false
	}
	return name == "localhost" || net.ParseIP(name) != nil || s.names[name]
}

// refuseName answers a request sent to a name that is not this server's.
// It says how to get here, and nothing about the PC: whoever reads the
// answer may be a page that should not learn its addresses.
func (s *Server) refuseName(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		writeErr(w, http.StatusForbidden, "Local Media does not answer to this address. Use the address with numbers that the PC shows under \"Open on another device\".")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	fmt.Fprintf(w, "%s<h1>Local Media does not answer to this address</h1><p>On the PC that runs Local Media, open <b>http://localhost:%d</b>. On any other device at home, use the address with numbers that the PC shows under &ldquo;Open on another device&rdquo;.</p>", barePage, s.port)
}

// passedOn reports whether a request carries any of the marks that a
// program which passes requests on for others (a proxy, a tunnel) puts on
// them. A browser adds none of these itself.
func passedOn(r *http.Request) bool {
	for name := range r.Header { // names arrive in their standard spelling
		switch name {
		case "Forwarded", "Via", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip":
			return true
		}
		if strings.HasPrefix(name, "X-Forwarded-") {
			return true
		}
	}
	return false
}

// onThisPC reports whether a request was made on the PC the server runs
// on. Three things must all hold:
//
//   - the connection comes from the PC itself (see isLoopback);
//   - it was sent to the PC's address for itself, "localhost" or 127.0.0.1,
//     which is what the program opens and what no other device can use;
//   - nothing on it says it was passed on for somebody else. A program on
//     the PC that lets people in from outside (a tunnel, a reverse proxy)
//     connects from the PC too, and marks what it forwards (see passedOn).
//
// What it cannot tell apart: another person signed in to Windows on the
// same PC, and a tunnel that forwards without saying so.
func onThisPC(r *http.Request) bool {
	if !isLoopback(r) {
		return false
	}
	name := hostName(r.Host)
	if ip := net.ParseIP(name); name != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return false
	}
	return !passedOn(r)
}

const notOurPage = "This request did not come from the Local Media page."

// fromOurPage reports whether a question (a GET) was asked by the program's
// own page, and not by another website through the browser, a link or a
// picture somewhere. The page's own mark on a request shows it, which no
// other site can put there without asking this server first. So does the
// browser's own word that page and server are one: it puts that on the
// questions of a page that does not mark them, and no page can.
func fromOurPage(r *http.Request) bool {
	return sameOrigin(r) && (r.Header.Get("X-Requested-With") == "localmedia" || r.Header.Get("Sec-Fetch-Site") == "same-origin")
}

// sameOrigin rejects writes that another website tries to send through the
// owner's browser.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "That request could not be read.")
		return false
	}
	return true
}

// LANURLs lists the addresses other devices at home can use, home-network
// (private) addresses first.
func (s *Server) LANURLs() []string {
	var private, other []string
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			u := fmt.Sprintf("http://%s:%d", ip, s.port)
			if ip.IsPrivate() {
				private = append(private, u)
			} else {
				other = append(other, u)
			}
		}
	}
	return append(private, other...)
}

// handleAsset serves the built web app, falling back to its start page so
// that addresses inside the app work when opened directly.
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/stream/") {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if f, err := s.assets.Open(name); err == nil {
		st, _ := f.Stat()
		f.Close()
		if st != nil && !st.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			s.serveAsset(w, r, name)
			return
		}
	}
	if _, err := fs.Stat(s.assets, "index.html"); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, "The web app was not built into this program. Run `make web` and build again.\n")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.serveAsset(w, r, "index.html")
}

// serveAsset writes one embedded file. (http.ServeFileFS is avoided because
// it redirects /index.html to /, which breaks opening the page directly.)
func (s *Server) serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	b, err := fs.ReadFile(s.assets, name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
}

// openMedia opens a library file for reading through os.Root, which refuses
// any path that would leave the library folder.
func openMedia(libraryPath, rel string) (*os.File, os.FileInfo, error) {
	root, err := os.OpenRoot(libraryPath)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, nil, errors.New("not a regular file")
	}
	return f, st, nil
}
