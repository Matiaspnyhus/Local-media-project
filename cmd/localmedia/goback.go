package main

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/update"
)

// Undo implements server.Updater: go back to the version before the last
// update. If it cannot be done, this version stays, starts again and says
// why: going back never goes on with less than it should have taken along.
func (u *updater) Undo() error {
	st := u.Status()
	if !st.CanUndo {
		return errors.New("there is no earlier version to go back to")
	}
	dataDir := u.app.opts.dataDir
	state := update.ReadState(dataDir)
	if state.Problem != "" {
		// Said of an earlier attempt. The page would take it for this one's.
		state.Problem = ""
		if err := update.WriteState(dataDir, state); err != nil {
			return u.stays(state, fmt.Errorf("nothing can be written to the folder in which Local Media keeps its own files: %w", err))
		}
	}
	u.app.next = func() error {
		if err := goBack(u.installDir, dataDir, state); err != nil {
			u.stays(state, err)
		}
		_, err := spawn(u.exe, u.childArgs())
		return err
	}
	u.app.stop()
	return nil
}

// stays notes for the owner that this version is still the one in use.
func (u *updater) stays(state update.State, why error) error {
	why = fmt.Errorf("Local Media could not go back to version %s, so everything is as it was. The reason: %w", state.From, why)
	u.mu.Lock()
	u.problem = why.Error()
	u.mu.Unlock()
	state.Result, state.Problem, state.WentBack = "ok", why.Error(), false
	update.WriteState(u.app.opts.dataDir, state)
	return why
}

// goBack puts the version before the last update in place, and a database
// that it can read. The server and the database are closed. Either all of it
// is done or, with an error, none.
//
// The order counts, should the power go in the middle. The database comes
// first, because this version can read the earlier layout and the earlier
// version cannot read this one. The note about it comes before the program's
// files, because the earlier version reads it as soon as it starts.
func goBack(installDir, dataDir string, state update.State) error {
	kept := ""
	if state.SchemaBefore != db.SchemaVersion() {
		var err error
		if kept, err = db.GoBack(dataDir, state.DBBackup); err != nil {
			return err
		}
	}
	stay := func(why error) error {
		if kept != "" {
			if err := db.ComeBack(dataDir, kept); err != nil {
				// The other one is as good as the one it took the place of,
				// but for what is new in this version.
				return fmt.Errorf("%w (What was noted since the update is in %s.)", why, kept)
			}
		}
		return why
	}
	before := state
	state.Result, state.Problem, state.WentBack = "failed", wentBack(state.To, kept), true
	if err := update.WriteState(dataDir, state); err != nil {
		return stay(fmt.Errorf("nothing can be written to the folder in which Local Media keeps its own files: %w", err))
	}
	if err := update.Rollback(installDir); err != nil {
		update.WriteState(dataDir, before)
		return stay(fmt.Errorf("the program's files could not be exchanged: %w", err))
	}
	return nil
}

// wentBack is what the earlier version tells its owner. Its result has to be
// "failed": v0.3.0 and v0.3.1 install every newer version by themselves but
// one that has failed, and would be this version again 20 seconds later.
// They show it on their settings page, and add "Nothing was lost."
func wentBack(from, kept string) string {
	said := "You went back from version " + from + ", so it does not install itself again."
	if kept != "" {
		said += " Passwords, devices, people and what has been watched came along. Only films added since that update start from the beginning; how far you had got in those is kept in a copy, " + filepath.Base(kept) + "."
	}
	return said
}

// stillHere puts the note right when going back was cut short, by a power
// cut for example: a version that is running has not been left.
func stillHere(dataDir string) {
	db.TidyGoBack(dataDir)
	if st := update.ReadState(dataDir); st.WentBack && st.To == version {
		st.Result, st.Problem, st.WentBack = "ok", "", false
		update.WriteState(dataDir, st)
	}
}
