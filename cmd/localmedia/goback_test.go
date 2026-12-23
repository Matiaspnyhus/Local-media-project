package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/update"
)

// installedOver makes a program folder and a data folder as they are after an
// update from an earlier version, with the same layout of the database.
func installedOver(t *testing.T) (install, data string, state update.State) {
	t.Helper()
	install, data = t.TempDir(), t.TempDir()
	for name, holds := range map[string]string{"localmedia.exe": "the newer one", "localmedia.exe.previous": "the earlier one"} {
		if err := os.WriteFile(filepath.Join(install, name), []byte(holds), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	state = update.State{From: "v0.9.0", To: version, SchemaBefore: db.SchemaVersion(), Result: "ok"}
	if err := update.WriteState(data, state); err != nil {
		t.Fatal(err)
	}
	return install, data, state
}

func program(t *testing.T, install string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(install, "localmedia.exe"))
	if err != nil {
		t.Fatal("there is no program any more: ", err)
	}
	return string(b)
}

// The note for the earlier version is there before that version is: it reads
// the note as soon as it starts, and installs again what has not failed.
func TestTheNoteIsWrittenBeforeTheProgramIsExchanged(t *testing.T) {
	install, data, state := installedOver(t)
	// The note cannot be written.
	if err := os.Mkdir(filepath.Join(data, "update-state.json.tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := goBack(install, data, state); err == nil || program(t, install) != "the newer one" {
		t.Fatalf("it went back without leaving a note (%v)", err)
	}
	os.Remove(filepath.Join(data, "update-state.json.tmp"))
	if err := goBack(install, data, state); err != nil || program(t, install) != "the earlier one" {
		t.Fatalf("it did not go back (%v)", err)
	}
	if st := update.ReadState(data); st.Result != "failed" || st.To != version || !st.WentBack || !strings.HasPrefix(st.Problem, "You went back from version ") {
		t.Fatalf("the note says %+v", st)
	}
}

// If the power goes after the note is written and before the program is
// exchanged, this version starts again. It has not been left, and going back
// is still on offer.
func TestGoingBackThatWasCutShort(t *testing.T) {
	_, data, state := installedOver(t)
	state.Result, state.Problem, state.WentBack = "failed", wentBack(version, ""), true
	update.WriteState(data, state)
	stillHere(data)
	if st := update.ReadState(data); st.Result != "ok" || st.Problem != "" || st.WentBack {
		t.Fatalf("the note says %+v", st)
	}
	// A version that has truly failed, and one that was left for good, stay
	// what they are.
	for _, other := range []update.State{{To: version, Result: "failed", Problem: "it did not start"}, {To: "v0.9.9", Result: "failed", Problem: "left", WentBack: true}} {
		update.WriteState(data, other)
		stillHere(data)
		if st := update.ReadState(data); st != other {
			t.Errorf("%+v became %+v", other, st)
		}
	}
}

// Why it could not be done is said where the settings page shows it, also
// after the restart, until the next attempt.
func TestTheOwnerReadsWhyItStayed(t *testing.T) {
	_, data, state := installedOver(t)
	u := newUpdater(&app{opts: options{dataDir: data}}, nil)
	u.stays(state, errors.New("the disk is full."))
	for name, u := range map[string]*updater{"at once": u, "after the restart": newUpdater(&app{opts: options{dataDir: data}}, nil)} {
		if st := u.Status(); !strings.Contains(st.Problem, "could not go back to version v0.9.0") || !strings.Contains(st.Problem, "the disk is full.") || st.LastResult != "ok" {
			t.Errorf("%s: %+v", name, st)
		}
	}
}
