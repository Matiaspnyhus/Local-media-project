package main

import (
	"errors"
	"fmt"

	"github.com/Matiaspnyhus/Local-media-project/internal/server"
)

// A forgotten password is replaced on the PC itself, on a page that only
// the program can open (see newpassword.go in internal/server). There are
// two ways to it: "Set a new password" in the menu of the icon beside the
// clock, and a start of the program with --new-password, for a system
// without that icon or a day on which it cannot be found.

// newPasswordURL makes a one-time code and returns the address of the page
// that takes it. While the program has not been set up there is no
// password, and it is the ordinary address, which shows the setup. The
// icon can be there a little before the server is, so this waits for it.
func (a *app) newPasswordURL() string {
	<-a.ready
	code, err := a.srv.NewPasswordCode()
	if err != nil {
		return a.localURL()
	}
	return server.NewPasswordPage(a.opts.port, code)
}

// newPasswordFromRunningCopy gets the address of the page from the copy of
// the program that is running, or "" if none is. It touches nothing that
// belongs to that copy.
func newPasswordFromRunningCopy(o options) (page string, err error) {
	code, err := server.AskForNewPassword(o.dataDir, o.port)
	if errors.Is(err, server.ErrNotRunning) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return server.NewPasswordPage(o.port, code), nil
}

// showNewPassword opens the page, and writes its address down where there
// is a window to read it in: the start option is also for a PC that has no
// browser of its own and is reached from another one.
func showNewPassword(page string, o options) {
	fmt.Printf("\nTo set a new password, open this address on this PC within 15 minutes:\n\n  %s\n\n", page)
	if !o.noBrowser {
		openBrowser(page)
	}
}
