package server

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Matiaspnyhus/Local-media-project/internal/auth"
)

// The people of a household. One of them is the owner, who set the program
// up. The owner adds the others with a name and a first password, sets a
// new password for one who has forgotten theirs, and takes them out again.
//
// The others ("member" in the database) watch, and have places, marks,
// languages and devices of their own. Folders, the PC's settings, updates,
// the support file and the other people are the owner's alone, which is
// said once and for all by the policy Owner in the route table.
//
// Everything that is kept for a person hangs on their row in users and goes
// with it (ON DELETE CASCADE). A new table that keeps something for a
// person has to do the same; a test looks.

// person is one row of users, without the password.
type person struct {
	id, name, role string
	added          int64
}

func (s *Server) people() ([]person, error) {
	rows, err := s.db.Query(`SELECT id, name, role, created_at FROM users ORDER BY role <> 'owner', created_at, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []person
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.id, &p.name, &p.role, &p.added); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// personNamed finds a person by the name they sign in with, and their
// password as it is stored; both are "" if nobody has that name. Capitals
// make no difference. The database by itself knows that only of the letters
// A to Z, and a phone that begins every word with a capital would leave
// somebody called "åsa" wondering what is wrong with their password.
func (s *Server) personNamed(name string) (id, hash string, err error) {
	people, err := s.people()
	if err != nil {
		return "", "", err
	}
	for _, p := range people {
		if strings.EqualFold(p.name, strings.TrimSpace(name)) {
			err = s.db.QueryRow(`SELECT id, password_hash FROM users WHERE id=?`, p.id).Scan(&id, &hash)
			if errors.Is(err, sql.ErrNoRows) {
				err = nil // taken out in this very moment
			}
			return id, hash, err
		}
	}
	return "", "", nil
}

// errPasswordMoved says that a password was changed by somebody else while
// it was being checked.
var errPasswordMoved = errors.New("the password was changed in the meantime")

// setPassword stores a new password for a person and ends the sign-ins that
// meet a condition (as endSignIns takes it), all in one step. It returns
// how many that were. was, if given, is the password that is to be
// replaced: should it not be the one stored any more, nothing happens.
func (s *Server) setPassword(user, hash, was, end string, args ...any) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE users SET password_hash=? WHERE id=? AND (?='' OR password_hash=?)`, hash, user, was, was)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return 0, errPasswordMoved
	}
	done, err := endSignIns(tx, end, args...)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.ended(done)
	s.limiter.forgetFor(user) // tries at the old password
	return len(done), nil
}

// handleChangePassword lets somebody change their own password by giving
// the one they have now. It ends their other sign-ins: whoever changes a
// password because somebody else may know it wants that somebody out.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := auth.ValidatePassword(in.New); err != nil {
		writeErr(w, http.StatusBadRequest, sentence(err))
		return
	}
	var was string
	if s.db.QueryRow(`SELECT password_hash FROM users WHERE id=?`, u.ID).Scan(&was) != nil {
		writeErr(w, http.StatusInternalServerError, "Could not change the password. Try again.")
		return
	}
	// Counted for the account, not for the device: whoever has got hold of
	// a phone that is signed in gets five guesses, however they send them.
	switch s.tryPassword(w, r, "the password of "+u.ID, passwordTry{whom: u.ID, hash: was, given: in.Current}) {
	case tryAnswered:
		return
	case tryWrong, tryWrongAgain:
		writeErr(w, http.StatusForbidden, "That is not the password you have now, so nothing was changed.")
		return
	}
	hash, ok := s.readyPassword(w, r, in.New)
	if !ok {
		return
	}
	n, err := s.setPassword(u.ID, hash, was, `user_id=? AND id<>?`, u.ID, u.SessionID)
	if err != nil {
		if errors.Is(err, errPasswordMoved) {
			writeErr(w, http.StatusConflict, "Your password was changed somewhere else a moment ago. Sign in with the new one.")
			return
		}
		writeErr(w, http.StatusInternalServerError, "Could not change the password. Try again.")
		return
	}
	s.log.Printf("somebody changed their password, which ended %d other sign-ins", n)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ended": n})
}

// personView is one person as the owner sees them.
type personView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"` // "owner" or "member"
	// You marks the person who is asking.
	You     bool  `json:"you"`
	AddedAt int64 `json:"addedAt"` // Unix seconds
	// SignIns are the devices they are signed in on, the last used first.
	SignIns []signInView `json:"signIns"`
}

// handlePeople lists everybody, with the devices they are signed in on.
func (s *Server) handlePeople(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	people, err := s.people()
	var all []signIn
	if err == nil {
		all, err = s.signIns("")
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not read who may watch here.")
		return
	}
	theirs := map[string][]signIn{}
	for _, i := range all {
		theirs[i.user] = append(theirs[i.user], i)
	}
	out := []personView{}
	for _, p := range people {
		out = append(out, personView{ID: p.id, Name: p.name, Role: p.role, You: p.id == u.ID, AddedAt: p.added, SignIns: s.views(theirs[p.id], u.SessionID)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": out})
}

// handleAddPerson adds somebody who may watch, with a first password that
// they can change themselves.
func (s *Server) handleAddPerson(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, "Give the person a user name.")
		return
	}
	if problem := unfitName(in.Name); problem != "" {
		writeErr(w, http.StatusBadRequest, "That user name cannot be used. "+problem)
		return
	}
	taken := func() bool {
		id, _, _ := s.personNamed(in.Name)
		if id != "" {
			writeErr(w, http.StatusConflict, "There is somebody with that user name already. Choose another.")
		}
		return id != ""
	}
	if taken() {
		return
	}
	hash, ok := s.readyPassword(w, r, in.Password)
	if !ok {
		return
	}
	id := newID()
	if _, err := s.db.Exec(`INSERT INTO users(id,name,password_hash,role,created_at) VALUES(?,?,?,'member',?)`, id, in.Name, hash, time.Now().Unix()); err != nil {
		if !taken() { // by the same button, pressed twice
			writeErr(w, http.StatusInternalServerError, "Could not add the person. Try again.")
		}
		return
	}
	s.limiter.forgetFor("") // they may have tried to sign in before there was anybody by that name
	s.log.Printf("the owner added a person")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

// member finds the person an owner's route is about, who must be somebody
// other than the owner. When there is none it answers the request itself.
func (s *Server) member(w http.ResponseWriter, r *http.Request, ifOwner string) (id string, ok bool) {
	id, ok = validID(r, "id")
	var role string
	if ok {
		err := s.db.QueryRow(`SELECT role FROM users WHERE id=?`, id).Scan(&role)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusInternalServerError, "That did not work. Try again.")
			return "", false
		}
	}
	switch role {
	case "":
		writeErr(w, http.StatusNotFound, "There is nobody by that name here any more.")
		return "", false
	case "owner":
		writeErr(w, http.StatusConflict, ifOwner)
		return "", false
	}
	return id, true
}

// handleSetPersonPassword sets a new password for somebody who has
// forgotten theirs, and signs them out everywhere.
func (s *Server) handleSetPersonPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := s.member(w, r, "Your own password is changed by giving the one you have now.")
	if !ok {
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	hash, ok := s.readyPassword(w, r, in.Password)
	if !ok {
		return
	}
	n, err := s.setPassword(id, hash, "", `user_id=?`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not set the password. Try again.")
		return
	}
	s.limiter.forgetFor("") // it may have been the name that was wrong
	s.log.Printf("the owner set a new password for somebody, which ended %d sign-ins", n)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ended": n})
}

// handleRemovePerson takes somebody out, with everything that was kept for
// them: what they watched, how far they got, what they chose, and their
// devices. The page asks first; there is no way back.
func (s *Server) handleRemovePerson(w http.ResponseWriter, r *http.Request) {
	id, ok := s.member(w, r, "The owner cannot be taken out.")
	if !ok {
		return
	}
	done, err := func() ([]string, error) {
		tx, err := s.db.Begin()
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		done, err := endSignIns(tx, `user_id=?`, id)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`DELETE FROM users WHERE id=? AND role<>'owner'`, id); err != nil {
			return nil, err
		}
		return done, tx.Commit()
	}()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not take the person out. Try again.")
		return
	}
	s.ended(done)
	s.limiter.forgetFor(id) // they may be added again, with a new password
	s.log.Printf("the owner took a person out")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleEndPersonSignIn signs out one device of anybody's.
func (s *Server) handleEndPersonSignIn(w http.ResponseWriter, r *http.Request) {
	id, ok := validID(r, "id")
	if !ok {
		signedOutAlready(w)
		return
	}
	s.endLine(w, r, id, chi.URLParam(r, "signIn"))
}

// handleEndPersonSignIns signs somebody out everywhere. If it is the owner
// who is meant, the device that asks stays signed in.
func (s *Server) handleEndPersonSignIns(w http.ResponseWriter, r *http.Request) {
	id, ok := validID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "There is nobody by that name here any more.")
		return
	}
	s.endAllOf(w, r, id)
}
