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
	size int64 // of the file, about
	out  io.Writer
	path string
}

// logMost is how large the log may grow. Then it is put aside under another
// name, in place of the one put aside before it, and a new one is begun. So
// the two together never take up more than twice this much of the disk,
// however much there is to say. (A variable, for the tests.)
var logMost = int64(5 << 20)

func newLogger(dataDir string, out io.Writer) (*logger, error) {
	dir := filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := &logger{out: out, path: filepath.Join(dir, "localmedia.log")}
	if err := l.open(); err != nil {
		return nil, err
	}
	l.putAside()
	return l, nil
}

// open opens the log to write at its end.
func (l *logger) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	l.file, l.size = f, 0
	if st, err := f.Stat(); err == nil {
		l.size = st.Size()
	}
	return nil
}

// putAside begins a new log if this one has grown too large. The caller
// holds mu, or is the only one who knows of the log.
func (l *logger) putAside() {
	if l.size <= logMost {
		return
	}
	was := l.file
	was.Close() // Windows gives no other name to a file that is open
	if os.Rename(l.path, l.path+".old") != nil && l.size > 2*logMost {
		// Somebody has one of the two open. That may last, but not for as
		// long as it takes to fill the disk.
		os.Truncate(l.path, 0)
	}
	if l.open() != nil {
		l.file, l.size = was, 0 // nothing can be written to it any more; it is tried again later
	}
}

func (l *logger) Printf(format string, args ...any) {
	// Only the program begins a line at the edge, with the time. What it
	// writes down may hold line breaks that are not its own (in what
	// somebody's page reports, in what a helper complains of, in a film's
	// name), and what follows one must not pass for a line of the program's.
	said := reLineEnd.ReplaceAllString(fmt.Sprintf(format, args...), "\n    ")
	line := time.Now().UTC().Format("2006-01-02T15:04:05Z") + " " + said + "\n"
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := l.file.WriteString(line)
	if err != nil {
		n = len(line)
	}
	l.size += int64(n)
	l.putAside()
	if l.out != nil {
		io.WriteString(l.out, line)
	}
}

var (
	reIPv4  = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
	reToken = regexp.MustCompile(`[A-Za-z0-9_-]{32,}`)
	// Whatever a reader of the log may take for the end of a line.
	reLineEnd = regexp.MustCompile("\r\n|[\n\r\v\f\u0085\u2028\u2029]")
)

// redact removes addresses and anything long enough to be a secret. (Names
// are taken out too before anything leaves the house: see scrubber.)
func redact(b []byte) []byte {
	b = reIPv4.ReplaceAll([]byte(withoutIPv6(string(b))), []byte("[address]"))
	return reToken.ReplaceAll(b, []byte("[removed]"))
}

// tail returns the last max bytes of the log, redacted. Where the log has
// only just been begun, the end of the one before it comes first.
func (l *logger) tail(max int64) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, whole := endOf(l.path, max)
	if whole {
		before, _ := endOf(l.path+".old", max-int64(len(b)))
		b = append(before, b...)
	}
	return redact(b)
}

// endOf reads the last max bytes of a file of lines, and reports whether that
// is all of it. If it is not, they begin with a whole line.
func endOf(path string, max int64) (b []byte, whole bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, true
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > max {
		f.Seek(-max, io.SeekEnd)
		b, _ = io.ReadAll(f)
		// It begins in the middle of a line, which may be the middle of an
		// address, and half an address would not be known for one.
		_, b, _ = bytes.Cut(b, []byte("\n"))
		return b, false
	}
	b, _ = io.ReadAll(f)
	return b, true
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
