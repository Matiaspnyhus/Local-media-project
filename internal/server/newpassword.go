package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

// A password nobody remembers is replaced on the PC itself. Whoever sits
// there chooses "Set a new password" in the menu of the icon beside the
// clock. The program makes a code and opens a page of its own with the
// code in the address; the page asks for a new password and sends it back
// together with the code. The owner has the new password then and is
// signed out everywhere else, and the browser that was used is signed in.
// The others stay signed in: a password that was forgotten is no sign that
// anybody has broken in, and the owner can sign people out one by one.
//
// Where there is no icon, a start of the program with --new-password does
// the same, also while another copy is running (see AskForNewPassword).
//
// What the code is worth. It shows that the page was opened by the program
// for somebody at this PC. So it is as long as a sign-in's own secret needs
// to be (128 bits), there is one at a time, it is good for a quarter of an
// hour and for one new password, and it is taken from this PC only, under
// the names the PC has for itself (the policy ThisPC). It cannot be
// guessed, so wrong ones are not counted, and nothing that somebody else
// does to the sign-in page (tries.go) can stand in the way here.
//
// It is in the address, where other programs of the same Windows user can
// see it while the browser starts. Such a program could read the database
// itself, so that gives nothing away.

const newPasswordLife = 15 * time.Minute

// passwordCode is the one code there can be at a time.
type passwordCode struct {
	mu   sync.Mutex
	now  func() time.Time // the PC's clock; tests replace it
	code string           // "" when there is none
	made time.Time
}

func newPasswordCode() *passwordCode { return &passwordCode{now: time.Now} }

// make makes a code. The one before it is worth nothing from then on.
func (c *passwordCode) make() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.code, c.made = ids.New(), c.now().Round(0)
	return c.code
}

// good reports whether code is the one that was made, and is still good.
// The caller holds mu. Time is taken by the PC's clock and not by how long
// the program has been awake (which is what Round is for): a code made
// just before the PC went to sleep is not good the next morning.
func (c *passwordCode) good(code string) bool {
	age := c.now().Round(0).Sub(c.made)
	return c.code != "" && subtle.ConstantTimeCompare([]byte(code), []byte(c.code)) == 1 && age >= 0 && age < newPasswordLife
}

// errNoPasswordYet says that the program has not been set up, so that there
// is no password to replace.
var errNoPasswordYet = errors.New("Local Media has not been set up yet, so there is no password to replace")

// NewPasswordCode makes the code that lets somebody set a new password for
// the owner. Whoever calls this has made sure that they are at the PC.
func (s *Server) NewPasswordCode() (string, error) {
	if !s.setupDone.Load() {
		return "", errNoPasswordYet
	}
	s.log.Printf("the page for setting a new password was asked for on this PC")
	return s.reset.make(), nil
}

// NewPasswordPage is the address of the page that takes a code.
func NewPasswordPage(port int, code string) string {
	return fmt.Sprintf("http://localhost:%d/new-password?code=%s", port, code)
}

const codeNoGood = "This page does not work any more: it can be used once, within 15 minutes. To get a new one, right-click the Local Media icon beside the clock and choose \"Set a new password\"."

// theOwner finds the person who set the program up.
func (s *Server) theOwner() (id, name string, err error) {
	err = s.db.QueryRow(`SELECT id, name FROM users WHERE role='owner' ORDER BY created_at LIMIT 1`).Scan(&id, &name)
	return id, name, err
}

// handleNewPasswordCheck tells the page whether its code is good, so that
// nobody types a password for nothing, and the owner's user name, which is
// as easily forgotten.
func (s *Server) handleNewPasswordCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.reset.mu.Lock()
	defer s.reset.mu.Unlock()
	if !s.reset.good(in.Code) {
		writeErr(w, http.StatusForbidden, codeNoGood)
		return
	}
	_, name, err := s.theOwner()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "That did not work. Try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
}

// handleNewPassword sets the owner's new password. The code is used up by
// that and by nothing less: a password that is too short, or a disk that
// cannot be written to, leaves it as good as it was.
func (s *Server) handleNewPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	// Held to the end, so that a button pressed twice sets one password.
	s.reset.mu.Lock()
	defer s.reset.mu.Unlock()
	if !s.reset.good(in.Code) {
		writeErr(w, http.StatusForbidden, codeNoGood)
		return
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		writeErr(w, http.StatusBadRequest, sentence(err))
		return
	}
	const failed = "Could not save the new password. Try again."
	owner, name, err := s.theOwner()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, failed)
		return
	}
	// Not in turn with the sign-ins (see tries.go): there is one of these at
	// a time anyway, and it has to work while others keep the turns busy.
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, failed)
		return
	}
	ended, err := s.setPassword(owner, hash, "", `user_id=?`, owner)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, failed)
		return
	}
	s.reset.code = ""
	// Wrong tries made before this, by whoever had forgotten the password,
	// are nothing to wait ten minutes for any more.
	s.limiter.forget()
	s.log.Printf("a new password was set for the owner on this PC, which ended %d of their sign-ins", ended)
	if err := s.startSession(w, r, owner, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "The new password is saved, but signing in did not work. Please sign in with it.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "ended": ended})
}

// proofFile is where somebody who asks a running copy for a code leaves the
// proof that they may (see AskForNewPassword).
func proofFile(dataDir, proof string) string {
	return filepath.Join(dataDir, "new-password-"+proof+".ask")
}

// handleNewPasswordCode makes a code for a copy of the program that was
// started with --new-password, on the strength of a file which that copy
// has left in the data folder. The file is used up by it.
func (s *Server) handleNewPasswordCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Proof string `json:"proof"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ok := ids.Valid(in.Proof)
	if ok {
		file := proofFile(s.dataDir, in.Proof)
		_, err := os.Lstat(file)
		os.Remove(file) // whoever left it does so too, should this not succeed
		ok = err == nil
	}
	if !ok {
		writeErr(w, http.StatusForbidden, "This was not asked for by somebody who may use the data folder of the Local Media that is running.")
		return
	}
	code, err := s.NewPasswordCode()
	if err != nil {
		writeErr(w, http.StatusConflict, sentence(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"code": code})
}

// ErrNotRunning says that no program answers on the port.
var ErrNotRunning = errors.New("Local Media is not running")

// AskForNewPassword gets a code from the copy of the program that is
// running on this PC, for a start with --new-password. It returns
// ErrNotRunning if there is no such copy.
//
// The running copy has to know that it is not being asked by somebody else
// who uses the same PC, under a Windows name of their own, or by a program
// that lets people in from outside. What tells them apart is the data
// folder, which belongs to the person who runs Local Media and to nobody
// else. So the asker puts an empty file there under a name nobody can
// guess, and says the name. Nothing secret is sent, in case it is another
// program that has the port, and nothing secret lies on the disk.
func AskForNewPassword(dataDir string, port int) (code string, err error) {
	const quitIt = " Quit it with the icon beside the clock, and try this again."
	// The time is this long because a copy that has just been started has
	// the port, and answers once its database is open.
	client := &http.Client{Timeout: time.Minute, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base := fmt.Sprintf("http://localhost:%d", port)

	res, err := client.Get(base + "/health")
	if err != nil {
		var step *net.OpError
		if errors.As(err, &step) && step.Op == "dial" {
			return "", ErrNotRunning
		}
	}
	if os.IsTimeout(err) {
		return "", fmt.Errorf("The program that uses port %d does not answer. If that is Local Media, quit it with the icon beside the clock, and try this again.", port)
	}
	var health struct{ Status, Version string }
	if err == nil {
		err = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&health)
		res.Body.Close()
	}
	if err != nil || health.Status != "ok" || health.Version == "" {
		return "", fmt.Errorf("Another program is using port %d, which Local Media needs. Quit that program, and try this again.", port)
	}

	proof := ids.New()
	file := proofFile(dataDir, proof)
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		return "", fmt.Errorf("Nothing can be written in the data folder of Local Media (%v).%s", err, quitIt)
	}
	defer os.Remove(file) // if the running copy has not taken it
	body, _ := json.Marshal(map[string]string{"proof": proof})
	req, err := http.NewRequest(http.MethodPost, base+"/api/new-password/code", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "localmedia")
	if res, err = client.Do(req); err != nil {
		return "", errors.New("The Local Media that is running does not answer." + quitIt)
	}
	defer res.Body.Close()
	var answer struct{ Code, Error string }
	json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&answer)
	switch {
	case res.StatusCode == http.StatusOK && ids.Valid(answer.Code):
		return answer.Code, nil
	case res.StatusCode == http.StatusConflict && answer.Error != "":
		return "", errors.New(answer.Error)
	case res.StatusCode == http.StatusForbidden:
		return "", errors.New("The Local Media that is running keeps its data in another folder than this one." + quitIt)
	}
	return "", errors.New("The Local Media that is running is of an earlier version, which cannot do this." + quitIt)
}
