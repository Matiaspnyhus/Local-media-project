// Command localmedia is the whole program: the server and, inside it, the
// web app. On Windows it also shows an icon beside the clock.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/db"
	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
	"github.com/Matiaspnyhus/Local-media-project/internal/server"
	"github.com/Matiaspnyhus/Local-media-project/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// failStart is set in a test build to make a version that cannot start,
// which is how the "a broken update is undone" test gets its broken update.
var failStart = ""

type options struct {
	dataDir   string
	port      int
	noBrowser bool
	noTray    bool
	noUpdate  bool
	after     bool // started by the previous version as the last step of an update
	password  bool // begin with the page for setting a new password, see newpassword.go
}

func main() {
	var o options
	flag.StringVar(&o.dataDir, "data", defaultDataDir(), "folder for the database and logs (never inside a media folder)")
	flag.IntVar(&o.port, "port", 8177, "port to listen on")
	flag.BoolVar(&o.noBrowser, "no-browser", false, "do not open the browser at start")
	flag.BoolVar(&o.noTray, "no-tray", false, "do not show the icon beside the clock")
	flag.BoolVar(&o.noUpdate, "no-update", false, "never look for or install new versions")
	flag.BoolVar(&o.after, "after-update", false, "internal: this start is the last step of an update")
	flag.BoolVar(&o.password, "new-password", false, "open the page on which the owner sets a new password, when the old one is forgotten; works while Local Media is running too")
	showVer := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVer {
		fmt.Println(version)
		return
	}
	if failStart != "" {
		fmt.Fprintln(os.Stderr, "this build is deliberately broken")
		os.Exit(3)
	}

	o.password = o.password && !o.after
	if o.password {
		// Usually a copy is running already, and it is that one's page.
		page, err := newPasswordFromRunningCopy(o)
		if err != nil {
			reportFatal("Local Media could not open the page for a new password.\n\n" + err.Error())
			os.Exit(1)
		}
		if page != "" {
			showNewPassword(page, o)
			return
		}
	}

	app := &app{opts: o, quit: make(chan struct{}), ready: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- app.run() }()

	// The icon beside the clock needs the program's first thread; where
	// there is no icon this simply waits for the server to finish.
	runTray(app, done)

	if err := app.err; err != nil {
		reportFatal("Local Media could not start:\n\n" + err.Error())
		os.Exit(1)
	}
	if app.next != nil {
		// An update or an undo: the files are in place, hand over.
		if err := app.next(); err != nil {
			reportFatal("Local Media could not restart after an update:\n\n" + err.Error())
			os.Exit(1)
		}
	}
}

// app is one run of the program.
type app struct {
	opts  options
	srv   *server.Server
	upd   *updater
	quit  chan struct{} // closed to stop the server
	ready chan struct{} // closed once the server is listening
	err   error
	// next, when set, runs after everything is shut down: it swaps the
	// program's files and starts the other version.
	next func() error
}

func (a *app) stop() {
	select {
	case <-a.quit:
	default:
		close(a.quit)
	}
}

func (a *app) localURL() string { return fmt.Sprintf("http://localhost:%d", a.opts.port) }

func (a *app) run() (err error) {
	defer func() { a.err = err }()
	o := a.opts
	// The port is taken before anything else. If it is in use, a copy of
	// the program is most likely running already (it starts with Windows
	// and hides among the icons, and the Start-menu entry starts another).
	// This copy must then stop before it touches the data folder: starting
	// up empties the folder the running copy keeps its converted chunks
	// in, and may upgrade the database under it.
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", o.port))
	if err != nil {
		return fmt.Errorf("port %d is in use. Is Local Media already running? Look for its icon beside the clock. (%w)", o.port, err)
	}
	defer ln.Close() // for the ways out before the server takes it over
	d, err := db.Open(o.dataDir)
	if err != nil {
		return err
	}
	defer d.Close()

	a.upd = newUpdater(a, d)
	ffprobe, ffmpeg := probe.Find(), probe.FindFFmpeg()
	// No helper program may outlive this one (see helpers_windows.go).
	// Set up before the server, so that it is undone after it: the server
	// stops the helpers it knows of, and this ends whatever is left.
	helpers := tieHelpers(ffprobe, ffmpeg)
	defer helpers.end()
	srv, err := server.New(server.Config{
		DB: d, DataDir: o.dataDir, Version: version, Port: o.port, Assets: web.Assets(), LogOut: os.Stdout, FFprobe: ffprobe, FFmpeg: ffmpeg,
		Update: a.upd.forServer(),
	})
	if err != nil {
		return err
	}
	defer srv.Close()
	a.srv = srv
	// While someone is watching, the PC is asked not to go to sleep (see
	// awake.go). Stopped, and waited for, before the server closes.
	awakeCtx, stopAwake := context.WithCancel(context.Background())
	awakeDone := make(chan struct{})
	go func() {
		defer close(awakeDone)
		stayAwakeWhileWatched(awakeCtx, func() int { return srv.ActiveViewers(awakeFor) }, newAwakeHolder(), srv.Note, awakeLook, time.Now)
	}()
	defer func() { stopAwake(); <-awakeDone }()

	httpSrv := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}

	fmt.Printf("\nLocal Media %s is running.\n\n  On this PC:        %s\n", version, a.localURL())
	for _, u := range srv.LANURLs() {
		fmt.Printf("  On other devices:  %s\n", u)
	}
	if ffprobe == "" {
		fmt.Println("\nNote: ffprobe was not found, so files cannot be inspected. The app will not\nknow in advance which files your browser can play.")
	}
	if ffmpeg == "" {
		fmt.Println("\nNote: ffmpeg was not found, so files cannot be repackaged or have their sound\nconverted. Only files a device can play as they are will play.")
	}
	fmt.Printf("\nData folder: %s\n\n", o.dataDir)

	go func() {
		srv.ScanAll()
		for range time.Tick(15 * time.Minute) {
			srv.ScanAll()
		}
	}()
	errc := make(chan error, 1)
	go func() { errc <- httpSrv.Serve(ln) }()
	// A note of which process is running, removed again on the way out.
	// It is written before the program says it is ready, so that whoever
	// waits for "ready" finds the data folder as it will stay.
	pidFile := filepath.Join(o.dataDir, "localmedia.pid")
	os.WriteFile(pidFile, []byte(fmt.Sprint(os.Getpid())), 0o600)
	defer os.Remove(pidFile)
	close(a.ready)
	a.upd.started()
	if o.password {
		go showNewPassword(a.newPasswordURL(), o)
	} else if !o.noBrowser && !o.after {
		go openBrowser(a.localURL())
	}

	// Every way of being told to stop ends the same way: the server is
	// closed, which stops the helper programs, and what the program keeps
	// on disk while it runs is removed.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	// A terminal that is closed says so with a hang-up, which would
	// otherwise end the program on the spot, with its helpers left
	// running. A program started so as to survive its terminal (with
	// nohup) has hang-ups switched off, and they stay off.
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Notify(stop, syscall.SIGHUP)
	}
	// Nothing gives these signals back when this function returns, and
	// that is wanted. After it comes the hand-over to a new version, which
	// can take a minute, and through that minute the program must not be
	// ended by a polite request: it is still there to put the earlier
	// version back if the new one does not start.
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-stop:
	case <-a.quit:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
	return nil
}

// defaultDataDir is a per-user folder on local disk. Its name, localmedia,
// is fixed and never changes, whatever the app ends up being called.
func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "localmedia")
		}
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "localmedia")
	}
	return "localmedia-data"
}

func openBrowser(url string) {
	time.Sleep(400 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
