package server

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/ids"
)

func newID() string { return ids.New() }

// logger writes plain lines to a file in the data folder and to the console.
// Handlers log paths, never query strings, so signed links and tokens do not
// end up in the log.
type logger struct {
	mu   sync.Mutex
	file *os.File
	out  io.Writer
	path string
}

func newLogger(dataDir string, out io.Writer) (*logger, error) {
	dir := filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "localmedia.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 5<<20 {
		os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &logger{file: f, out: out, path: path}, nil
}

func (l *logger) Printf(format string, args ...any) {
	line := time.Now().UTC().Format("2006-01-02T15:04:05Z") + " " + setIn.Replace(fmt.Sprintf(format, args...)) + "\n"
	l.mu.Lock()
	defer l.mu.Unlock()
	l.file.WriteString(line)
	if l.out != nil {
		io.WriteString(l.out, line)
	}
}

// setIn moves all lines of a message but the first in from the edge. Only
// the program begins a line there, with the time. What it writes down may
// hold line breaks that are not its own (in what somebody's page reports, in
// what a helper complains of, in a film's name), and what comes after one
// must not pass for something the program said.
var setIn = strings.NewReplacer("\r\n", "\n    ", "\n", "\n    ", "\r", "\n    ", "\v", "\n    ", "\f", "\n    ",
	"\u0085", "\n    ", "\u2028", "\n    ", "\u2029", "\n    ")

var (
	reIPv4  = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
	reToken = regexp.MustCompile(`[A-Za-z0-9_-]{32,}`)
)

// redact removes addresses and anything long enough to be a secret. (Names
// are taken out too before anything leaves the house: see scrubber.)
func redact(b []byte) []byte {
	b = reIPv4.ReplaceAll([]byte(withoutIPv6(string(b))), []byte("[address]"))
	return reToken.ReplaceAll(b, []byte("[removed]"))
}

// tail returns the last max bytes of the log, redacted.
func (l *logger) tail(max int64) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.Open(l.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cut := false
	if st, err := f.Stat(); err == nil && st.Size() > max {
		f.Seek(-max, io.SeekEnd)
		cut = true
	}
	b, _ := io.ReadAll(f)
	if cut {
		// It begins in the middle of a line, which may be the middle of an
		// address, and half an address would not be known for one.
		_, b, _ = bytes.Cut(b, []byte("\n"))
	}
	return redact(b)
}

// clientEvent is something a player reported, usually a file that would not
// play. These are what the support bundle is mostly for.
type clientEvent struct {
	Time      string `json:"time"`
	Kind      string `json:"kind"`
	File      string `json:"file,omitempty"`
	Detail    string `json:"detail,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
}

type eventLog struct {
	mu     sync.Mutex
	events []clientEvent
}

func (e *eventLog) add(ev clientEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = append(e.events, ev)
	if len(e.events) > 500 {
		e.events = e.events[len(e.events)-500:]
	}
}

func (e *eventLog) all() []clientEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]clientEvent{}, e.events...)
}

var mediaTypes = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
	".mkv": "video/x-matroska", ".avi": "video/x-msvideo", ".ts": "video/mp2t", ".m2ts": "video/mp2t",
	".wmv": "video/x-ms-wmv", ".mpg": "video/mpeg", ".mpeg": "video/mpeg",
}

// mediaType is what kind of file a browser is told it is getting: by the
// file's name, except that a file found to be WebM inside (see package
// probe) is called WebM whatever its name. Browsers that play WebM and not
// MKV go by this, not by what is in the file.
func mediaType(relPath, container string) string {
	if container == "webm" {
		return "video/webm"
	}
	return mediaTypes[strings.ToLower(filepath.Ext(relPath))]
}

func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "private, no-store") }
