package hwprobe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Version is the version of the report. It is raised when a field changes its
// meaning, not when one is added.
const Version = 1

// Report is everything one test found out. It is written to the disk after
// every run and before every run that opens a card, so that whatever happens
// there is one that says what was being tried.
//
// While a test runs, an empty file (runningName) lies beside its report. It is
// what tells a test that went down from one that ended and could not write that
// any more: taking a file away needs no room on a disk that is full. So a report
// that says "running" without that file beside it is over, and nothing went down.
//
// Everything in it is a number, a fixed word of this package, or text that went
// through the cleaner (clean.go). What the file holds is told to the owner
// beside the button that downloads it: whoever adds a field at the top has to
// look at that sentence (docs/design/M4-hardware.md, section 4). A test keeps
// the list.
type Report struct {
	Version int       `json:"version"`
	App     string    `json:"app"`
	State   string    `json:"state"`
	Cause   string    `json:"cause,omitempty"` // who or what stopped it: film, owner, closing
	Started time.Time `json:"started"`
	TookMs  int64     `json:"tookMs"`
	// SinceLastTestSec is how long ago the test before this one ended. A card
	// that was used a minute ago starts faster than one that has been asleep.
	SinceLastTestSec int64 `json:"sinceLastTestSec,omitempty"`
	// InFlight is the run that is going on, while the report is not finished.
	InFlight *Marker `json:"inFlight,omitempty"`
	// Slept says that the PC slept in the middle of something, whether that was a
	// run or not.
	Slept bool `json:"slept,omitempty"`

	PC          PC                   `json:"pc"`
	NvidiaSmi   []NvidiaSmi          `json:"nvidiaSmi,omitempty"`
	Converter   Converter            `json:"converter"`
	Films       []Film               `json:"films"`
	Runs        []*Entry             `json:"runs"`
	Comparisons []*Comparison        `json:"comparisons"`
	Decoding    map[string][]Decoded `json:"decoding,omitempty"`
	NotTried    []NotTried           `json:"notTried"`
	NotKnown    []string             `json:"notKnown"`
	// PrivateWordsNotSearchable is how many private words (names of accounts
	// and of the PC) could not be looked for, because they are too short, only a
	// number, or words of the report itself.
	PrivateWordsNotSearchable int `json:"privateWordsNotSearchable"`
	// Stills are last because they are long, and unreadable as they stand here.
	Stills []Still `json:"stills,omitempty"`
}

// How a test ended, in Report.State.
const (
	stateRunning   = "running"
	stateFinished  = "finished"
	stateCancelled = "cancelled"
	stateOutOfTime = "out of time"
	stateUnwritten = "could not write" // the disk is full, or would not take a file for another reason
	stateNoStart   = "could not start" // the converter could not be started any more
	stateWentDown  = "went down"
)

// Marker names the run that is about to open a card.
type Marker struct {
	ID      string    `json:"id"`
	Vendor  string    `json:"vendor"`
	Args    []string  `json:"args,omitempty"`
	Started time.Time `json:"started"`
}

// PC is what the test ran on, as far as it matters for its numbers.
type PC struct {
	System        string    `json:"system"`
	Build         int       `json:"build,omitempty"`
	Processor     string    `json:"processor,omitempty"`
	Cores         int       `json:"cores"`
	MemoryMB      int64     `json:"memoryMB,omitempty"`
	Service       bool      `json:"service"`       // started as a service, not by someone who signed in
	RemoteDesktop bool      `json:"remoteDesktop"` // used from another PC
	PowerAtStart  *Power    `json:"powerAtStart,omitempty"`
	PowerAtEnd    *Power    `json:"powerAtEnd,omitempty"`
	Adapters      []Adapter `json:"adapters,omitempty"`
}

// Power is where the PC gets its power from. Laptops hold a graphics card back
// on battery.
type Power struct {
	Source  string `json:"source"`            // mains, battery or unknown
	Percent *int   `json:"percent,omitempty"` // of the battery
	Saver   bool   `json:"saver"`
	Mode    string `json:"mode,omitempty"` // the setting in Windows, in a fixed word
}

// Adapter is a graphics card, or the graphics part of a processor, that Windows
// has now.
type Adapter struct {
	Vendor       string `json:"vendor"`         // nvidia, intel, amd or other
	Name         string `json:"name,omitempty"` // only of the three vendors
	Driver       string `json:"driver,omitempty"`
	PublicDriver string `json:"publicDriver,omitempty"` // the number NVIDIA itself gives that driver
	DriverDate   string `json:"driverDate,omitempty"`
	Problem      int    `json:"problem,omitempty"` // Windows' own number for what is wrong with it
	Works        bool   `json:"works"`
}

// NvidiaSmi is what NVIDIA's own small program says of the card at a moment.
type NvidiaSmi struct {
	When        string `json:"when"` // after opening, during the long run, at the end
	Name        string `json:"name,omitempty"`
	Driver      string `json:"driver,omitempty"`
	MemoryMB    int    `json:"memoryMB,omitempty"`
	UsedMB      int    `json:"usedMB,omitempty"`
	BusyPercent *int   `json:"busyPercent,omitempty"`
	State       string `json:"state,omitempty"` // P0 is awake and fast, P8 resting
	Celsius     int    `json:"celsius,omitempty"`
}

// Converter is what ffmpeg and ffprobe say of themselves. The lists are cut
// down to the names that have to do with this test.
type Converter struct {
	FFmpeg   string   `json:"ffmpeg"`
	FFprobe  string   `json:"ffprobe"`
	Hwaccels []string `json:"hwaccels"`
	Devices  []string `json:"devices"`
	Encoders []string `json:"encoders"`
	Filters  []string `json:"filters"`
}

// Film is one of the test films, or a sample.
type Film struct {
	ID         string   `json:"id"`
	Made       bool     `json:"made"`
	AsExpected bool     `json:"asExpected"` // as many frames as it should have, at the times it should
	TookMs     int64    `json:"tookMs"`
	Bytes      int64    `json:"bytes,omitempty"`
	Ended      string   `json:"ended,omitempty"` // how making or looking at it ended, when not well
	Class      string   `json:"class,omitempty"`
	Said       []string `json:"said,omitempty"`
	Removed    int      `json:"removed,omitempty"`
}

// Entry is one run of the converter. Fields that do not apply are left out. A
// run that was made twice, because the PC slept in the middle of it or it could
// not be started at that moment, is there twice, and the later one counts.
type Entry struct {
	ID      string    `json:"id"` // the path, the film and the kind of run
	Args    []string  `json:"args,omitempty"`
	Started time.Time `json:"started"`
	StartMs int64     `json:"startMs,omitempty"` // how long the system took over starting it, which counts in the rest
	TookMs  int64     `json:"tookMs"`
	Ended   string    `json:"ended"`
	// Exit is the number the process ended with, when it ended by itself. On
	// Windows ffmpeg's own numbers are seen as they are (-22), elsewhere only
	// their last eight bits (234).
	Exit    *int     `json:"exit,omitempty"`
	Slept   bool     `json:"slept,omitempty"`
	Class   string   `json:"class,omitempty"`
	Said    []string `json:"said,omitempty"`
	Removed int      `json:"removed,omitempty"` // lines left out because a private word was in them

	FirstOutputMs *int64 `json:"firstOutputMs,omitempty"`
	FirstChunkMs  *int64 `json:"firstChunkMs,omitempty"` // when the first chunk a viewer could be sent was whole
	Bytes         int64  `json:"bytes,omitempty"`
	Frames        int    `json:"frames,omitempty"`
	// Unread says how ffprobe ended when it could not list what the run made.
	Unread    string  `json:"unread,omitempty"`
	KeysMs    []int64 `json:"keysMs,omitempty"`    // every key frame, on the film's own clock
	MissingMs []int64 `json:"missingMs,omitempty"` // cuts without one
	ExtraMs   []int64 `json:"extraMs,omitempty"`   // and key frames without a cut
	LeadOK    *bool   `json:"leadOk,omitempty"`    // a jump began a little before its chunk
	OrderOK   *bool   `json:"orderOk,omitempty"`
	TimesSame *bool   `json:"timesSame,omitempty"`
	// FirstDifferenceMs is where the times first differ from the processor's.
	FirstDifferenceMs *int64   `json:"firstDifferenceMs,omitempty"`
	HeaderBytes       int      `json:"headerBytes,omitempty"`
	Header            string   `json:"header,omitempty"` // the first 16 digits of its SHA-256
	Marks             *Marks   `json:"marks,omitempty"`
	AverageKbit       int      `json:"averageKbit,omitempty"`
	HighestKbit       int      `json:"highestKbit,omitempty"`
	Speed             *float64 `json:"speed,omitempty"` // times playing speed
	SpeedFirst4s      *float64 `json:"speedFirst4s,omitempty"`
	SpeedLast4s       *float64 `json:"speedLast4s,omitempty"`
	FirstFrameMs      *int64   `json:"firstFrameMs,omitempty"`
}

// Marks is what a converted film says of itself, in ffprobe's words. It says it
// twice, in the file and once more in the picture data, and players differ in
// which of the two they go by.
type Marks struct {
	Profile string `json:"profile"`
	Level   int    `json:"level"` // how much it asks of a device: 40 is 4.0
	// Reordered is how many frames a device may have to wait for before it can
	// show one. ffprobe guesses when a film does not say.
	Reordered int  `json:"reordered"`
	File      Look `json:"file"`
	Frame     Look `json:"frame"` // the first
}

// Look is what a picture is said to look like.
type Look struct {
	Format    string `json:"format"` // how a dot is stored: "yuv420p" has eight bits, "yuv420p10le" ten
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Shape     string `json:"shape,omitempty"` // of a dot: "1:1" is a square
	Range     string `json:"range,omitempty"`
	Space     string `json:"space,omitempty"`
	Transfer  string `json:"transfer,omitempty"`
	Primaries string `json:"primaries,omitempty"`
}

// Comparison is what two pictures held against each other came to, in decibels.
type Comparison struct {
	ID          string   `json:"id"` // the run, and what of it: picture, join or source
	With        string   `json:"with"`
	Frames      int      `json:"frames"`
	Wanted      int      `json:"wanted"`
	Average     float64  `json:"average"`
	Lowest      float64  `json:"lowest"`
	LowestFrame int      `json:"lowestFrame"` // which of the compared frames that was, from 0
	Y           float64  `json:"y"`
	U           float64  `json:"u"`
	V           float64  `json:"v"`
	Ended       string   `json:"ended"`
	Class       string   `json:"class,omitempty"`
	Said        []string `json:"said,omitempty"`
	Removed     int      `json:"removed,omitempty"`
}

// Still is one small picture out of two films made by the test: on the left what a
// card made of a test film, on the right what the processor did, at the moment
// where the two were furthest apart.
type Still struct {
	Of   string  `json:"of"`   // the path and the film
	Run  string  `json:"run"`  // the run it was taken from
	AtMs int64   `json:"atMs"` // on the test film's own clock
	Like float64 `json:"like"` // how close the two are there, in decibels
	JPEG []byte  `json:"jpeg"`
}

// Decoded is a line of the table that says which formats a card decodes.
type Decoded struct {
	Sample  string  `json:"sample"`
	OnCard  bool    `json:"onCard"`
	Frames  int     `json:"frames"`
	Average float64 `json:"average"`
	Class   string  `json:"class,omitempty"`
}

// NotTried is a run that was not made, and why.
type NotTried struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}

// Why a run was not made.
const (
	notHere     = "not in this converter"
	onlyWindows = "only on Windows"
	noCard      = "the card did not start"
	noFilm      = "no film"
	noTime      = "out of time"
	stopped     = "cancelled"
	noStart     = "could not start"
	cardStuck   = "stuck"
	cardBusy    = "busy"
	cardGone    = "the card stopped answering"
	pathGone    = "this path kept failing"
	notPassed   = "this path has not passed"
	notWritten  = "could not write"
)

// The files the reports are kept in: the newest, and the three before it.
var reportNames = [...]string{"hardware-report.json", "hardware-report-1.json", "hardware-report-2.json", "hardware-report-3.json"}

const (
	// newName is what a report is called while it is being written, and
	// runningName the empty file that is there while its test runs.
	newName     = "hardware-report.new"
	runningName = "hardware-report.running"
	// maxReport is the most a report may take on the disk.
	maxReport = 512 << 10
	// writePatience is how long is tried to put a report in its place while
	// something else, such as a virus scanner, has the old one open.
	writePatience = 2 * time.Second
)

// encode makes the file's contents, and keeps them within maxReport: what goes
// first is what runs said that ended well, then the middle of what the others
// said, and then the stills, the last of them first.
func (r *Report) encode() ([]byte, error) {
	b, err := marshal(r, "")
	if err != nil || len(b) <= maxReport {
		return b, err
	}
	c := *r
	c.Runs, c.Comparisons = nil, nil
	for _, e := range r.Runs {
		e := *e
		c.Runs = append(c.Runs, &e)
	}
	for _, x := range r.Comparisons {
		x := *x
		c.Comparisons = append(c.Comparisons, &x)
	}
	for _, most := range []int{0, 5, 1} { // so many lines from each end; 0 leaves them all
		for _, e := range c.Runs {
			if n := len(e.Said); e.Ended == endedOK && e.Class == "" {
				e.Said = nil
			} else if most > 0 && n > 2*most {
				e.Said = append(append([]string(nil), e.Said[:most]...), e.Said[n-most:]...)
			}
		}
		if most > 0 {
			for _, x := range c.Comparisons {
				x.Said = nil
			}
		}
		if b, err = marshal(&c, ""); err != nil || len(b) <= maxReport {
			return b, err
		}
	}
	for len(c.Stills) > 0 && len(b) > maxReport {
		c.Stills = c.Stills[:len(c.Stills)-1]
		if b, err = marshal(&c, ""); err != nil {
			return b, err
		}
	}
	return b, nil
}

// marshal writes JSON as a person would want to read it: with "->" as it is,
// which Go otherwise spells out for the sake of web pages.
func marshal(v any, indent string) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	err := enc.Encode(v)
	return b.Bytes(), err
}

// writeNew writes the report beside the others, safely on the disk but not in
// its place yet.
func writeNew(dir string, r *Report) error {
	b, err := r.encode()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, newName), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		remove(dir, []string{newName}) // half a report, on a disk that may be full
	}
	return err
}

// write puts the report in the place of the newest one. The old one is there
// until the new one is, so that a PC that goes down at any moment leaves one of
// the two whole.
func write(dir string, r *Report) error {
	if err := writeNew(dir, r); err != nil {
		return err
	}
	return patiently(func() error { return replaceFile(filepath.Join(dir, newName), filepath.Join(dir, reportNames[0])) })
}

// patiently tries something again for a while.
func patiently(try func() error) error {
	for began := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		err := try()
		if err == nil || errors.Is(err, fs.ErrNotExist) || time.Since(began) > writePatience {
			return err
		}
	}
}

// begin writes the first report of a test. The older ones are moved along for
// it, the oldest of four going, but only once it is certain that there is
// something to put in their place. The newest one of a test that went to its end
// does not go for one that may not: otherwise four films started at the wrong
// moment would leave nothing that says what the card can do.
func begin(dir string, r *Report) (err error) {
	running, err := os.OpenFile(filepath.Join(dir, runningName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	switch {
	case err == nil:
		defer func() {
			if err != nil {
				remove(dir, []string{runningName})
			}
		}()
		if err = errors.Join(running.Sync(), running.Close()); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrExist): // (Recover may have had to leave it there.)
		return err
	}
	if err = writeNew(dir, r); err != nil {
		return err
	}
	last := len(reportNames) - 1
	if newestWhole(dir) == last {
		last--
	}
	for i := last; i > 0; i-- {
		older, newer := filepath.Join(dir, reportNames[i]), filepath.Join(dir, reportNames[i-1])
		err := patiently(func() error { return replaceFile(newer, older) })
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return patiently(func() error { return replaceFile(filepath.Join(dir, newName), filepath.Join(dir, reportNames[0])) })
}

// whole says whether a report is of a test that went on for as long as it was
// meant to.
func whole(r *Report) bool { return r.State == stateFinished || r.State == stateOutOfTime }

// newestWhole is where the newest one of those is, or below zero.
func newestWhole(dir string) int {
	for i, name := range reportNames {
		if r, err := read(dir, name); err == nil && whole(r) {
			return i
		}
	}
	return -1
}

// readAsItIs reads a report, and read puts right what it says when its test
// ended without a word on the disk.
func readAsItIs(dir, name string) (*Report, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	r := &Report{}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, fmt.Errorf("the report %s cannot be read: %w", name, err)
	}
	return r, nil
}

func read(dir, name string) (*Report, error) {
	r, err := readAsItIs(dir, name)
	if err == nil && r.State == stateRunning && (name != reportNames[0] || !isRunning(dir)) {
		r.endedUnwritten()
	}
	return r, err
}

// isRunning says whether a test is going on, or went down.
func isRunning(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, runningName))
	return !errors.Is(err, fs.ErrNotExist)
}

// endedUnwritten is for the report of a test that could not write its last one.
// The run it names as going on was over then, and took nothing down.
func (r *Report) endedUnwritten() { r.State, r.InFlight = stateUnwritten, nil }

// Latest returns the newest report there is, also one of a test that is going
// on, or nil when there is none. A file that cannot be read is passed over.
func Latest(dir string) (*Report, error) {
	var failed error
	for _, name := range reportNames {
		r, err := read(dir, name)
		switch {
		case err == nil:
			return r, nil
		case !errors.Is(err, fs.ErrNotExist) && failed == nil:
			failed = err
		}
	}
	return nil, failed
}

// LastWhole returns the newest report of a test that went to its end, or nil
// when there is none. It is what the page shows beside the newest when that one
// was cut short.
func LastWhole(dir string) (*Report, error) {
	if i := newestWhole(dir); i >= 0 {
		return read(dir, reportNames[i])
	}
	return nil, nil
}

// Bundle is what the owner downloads: the up to four reports as one list, the
// newest first.
func Bundle(dir string) ([]byte, error) {
	all := []*Report{}
	var failed error
	for _, name := range reportNames {
		r, err := read(dir, name)
		if err == nil {
			all = append(all, r)
		} else if !errors.Is(err, fs.ErrNotExist) && failed == nil {
			failed = err
		}
	}
	if len(all) == 0 && failed != nil {
		return nil, failed
	}
	return marshal(all, " ")
}

// Recover is for every start of the program, before any test. If the newest
// report still says that its test is running, the program or the PC went down in
// the middle of it. The report then says so, and names the run that a card was
// busy with at that moment, if there was one. That run may not have been to
// blame. But the card is not tried again until the owner asks for it.
//
// A test that ended and could not write that down any more took nothing with it.
// Its report says so too from then on, and names nobody.
//
// This holds for a program that waits for Run before it ends. One that does not
// is told from one that crashed by nothing.
func Recover(dir string) error {
	r, err := readAsItIs(dir, reportNames[0])
	if err == nil && r.State == stateRunning {
		if !isRunning(dir) {
			r.endedUnwritten()
		} else {
			r.State = stateWentDown
			if m := r.InFlight; m != nil {
				r.Runs = append(r.Runs, &Entry{ID: m.ID, Args: m.Args, Started: m.Started, Ended: wentDown})
				r.InFlight = nil
			}
		}
		err = write(dir, r)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	remove(dir, []string{runningName})
	return nil
}
