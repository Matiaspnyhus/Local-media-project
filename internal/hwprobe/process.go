package hwprobe

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// How a run ended. These words stand in the report.
const (
	endedOK      = "ok"          // it ended well, or had shown enough and was ended
	endedFailed  = "failed"      // it ended with an error
	noOutput     = "no output"   // nothing came within the time for that
	timeLimit    = "time limit"  // it was not done in time
	tooMuch      = "too much"    // it wrote far more than any run should
	wasCancelled = "cancelled"   // the test was stopped
	wasStuck     = "stuck"       // it was killed and did not end
	notStarted   = "not started" // the system would not start it
	wentDown     = "went down"   // the program or the PC ended in the middle of it: only Recover writes this
)

const (
	// stopLimit is how long a killed process gets to be gone. A driver that
	// hangs can hold on to one for good, and then it is let go.
	stopLimit = 5 * time.Second
	// drainLimit is how long is waited for the rest of the words of a process
	// that is gone.
	drainLimit = 2 * time.Second
	// maxOutput is more than any run here writes: the largest is about 15 MB.
	maxOutput = 64 << 20
	// keepBytes is how much of the beginning and of the end of what a process
	// says is kept in memory.
	keepBytes = 128 << 10
)

// proc is one program to run, and what is wanted of it.
type proc struct {
	exe  string
	args []string
	// The first output has to come within early (0: whenever it likes), and
	// the end within whole.
	early, whole time.Duration
	// quiet is for work that is not measured. It may run below the normal
	// priority, so that the PC stays pleasant to use meanwhile.
	quiet bool
	// out is handed what the process writes, piece by piece as it comes, with
	// the time since the start. When it says true, that was enough: the process
	// is ended, and it ended well. It is never called after process returned.
	out func(at time.Duration, b []byte) (enough bool)
}

// outcome is what became of it.
type outcome struct {
	how   string
	exit  *int // nil when it was not the process itself that chose to end
	took  time.Duration
	first time.Duration // when its first output came; below zero if none did
	bytes int64
	said  *keeper
}

// process runs one program and always comes back: at the latest its time limit,
// stopLimit and drainLimit after it was called, whatever the program does. That
// is the one promise the whole test rests on, so nothing here waits for
// anything without an end to the waiting.
//
// It does not use exec.CommandContext, whose Wait has no end when the process
// has none. And it reads the process's output itself, from pipes of its own:
// what a killed process or its children leave behind can then never hold it up.
func (b *bench) process(ctx context.Context, dir string, p proc) (e outcome) {
	e = outcome{how: notStarted, first: -1, said: &keeper{}}
	began := time.Now()
	defer func() { e.took = time.Since(began) }()
	if ctx.Err() != nil {
		e.how = wasCancelled
		return e
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return e
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return e
	}
	// Closing a pipe that is being read waits for the read on Windows, and the
	// read may have no end. So nobody waits for the closing.
	defer func() {
		go outR.Close()
		go errR.Close()
	}()

	cmd := exec.Command(p.exe, p.args...)
	cmd.Dir, cmd.Env = dir, environment()
	cmd.Stdout, cmd.Stderr = outW, errW
	hideWindow(cmd, p.quiet)
	err = cmd.Start()
	outW.Close()
	errW.Close()
	if err != nil {
		e.said.add([]byte(err.Error()))
		return e
	}

	// Three helpers, each of which ends by itself once the process is gone, or
	// is left behind with it if it never goes.
	type piece struct {
		at time.Duration
		b  []byte
	}
	done := make(chan struct{})
	defer close(done)
	pieces := make(chan piece)
	go func() {
		defer close(pieces)
		b := make([]byte, 64<<10)
		for {
			n, err := outR.Read(b)
			if n > 0 {
				select {
				case pieces <- piece{time.Since(began), bytes.Clone(b[:n])}:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	heard := make(chan struct{})
	go func() {
		defer close(heard)
		b := make([]byte, 16<<10)
		for {
			n, err := errR.Read(b)
			e.said.add(b[:n])
			if err != nil {
				return
			}
		}
	}()
	gone := make(chan error, 1)
	go func() { gone <- cmd.Wait() }()

	// take deals with one piece of output, and says how the process is to be
	// ended if it is.
	take := func(c piece) (how string) {
		if e.first < 0 {
			e.first = c.at
		}
		e.bytes += int64(len(c.b))
		if e.bytes > maxOutput {
			return tooMuch
		}
		if p.out != nil && p.out(c.at, c.b) {
			return endedOK
		}
		return ""
	}
	// rest waits for the last words: until both pipes are at their end, or
	// nothing has come for a while. (Something else can have hold of a pipe.)
	rest := func(reading bool) {
		quiet := time.NewTimer(drainLimit)
		defer quiet.Stop()
		from, last := pieces, heard
		if !reading {
			from = nil
		}
		for from != nil || last != nil {
			select {
			case c, ok := <-from:
				if !ok || take(c) != "" {
					from = nil
				}
				quiet.Reset(drainLimit)
			case <-last:
				last = nil
			case <-quiet.C:
				return
			}
		}
	}
	// end stops the process and gives it stopLimit to be gone.
	end := func(how string) outcome {
		e.how = how
		b.kill(cmd.Process)
		select {
		case <-gone:
			rest(false)
		case <-time.After(b.stopLimit):
			e.how = wasStuck
		}
		return e
	}

	whole := time.NewTimer(p.whole)
	defer whole.Stop()
	var early <-chan time.Time
	if p.early > 0 {
		t := time.NewTimer(p.early)
		defer t.Stop()
		early = t.C
	}
	from := pieces
	for {
		select {
		case c, ok := <-from:
			if !ok {
				from = nil // it is about to end, or has closed its output
				continue
			}
			early = nil
			if how := take(c); how != "" {
				return end(how)
			}
		case <-early:
			return end(noOutput)
		case <-whole.C:
			return end(timeLimit)
		case <-ctx.Done():
			return end(wasCancelled)
		case err := <-gone:
			rest(from != nil)
			code := exitCode(cmd.ProcessState)
			e.how, e.exit = endedOK, &code
			if err != nil {
				e.how = endedFailed
			}
			if e.bytes > maxOutput {
				e.how = tooMuch
			}
			return e
		}
	}
}

// environment is what the test's processes get to see of the program's own.
// Two of ffmpeg's variables would spoil what is read here: one has it write a
// file of its own beside the films, the other puts colours into its lines.
func environment() []string {
	return slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return strings.EqualFold(name, "FFREPORT") || strings.EqualFold(name, "AV_LOG_FORCE_COLOR")
	})
}

// keeper keeps the beginning and the end of what a process says. It may be
// written to after process has given up on the process, hence the lock.
type keeper struct {
	mu         sync.Mutex
	head, tail []byte
	lost       bool // something between the two is gone
}

func (k *keeper) add(b []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if room := keepBytes - len(k.head); room > 0 {
		n := min(room, len(b))
		k.head = append(k.head, b[:n]...)
		b = b[n:]
	}
	k.tail = append(k.tail, b...)
	if len(k.tail) > 2*keepBytes {
		k.tail = append([]byte(nil), k.tail[len(k.tail)-keepBytes:]...)
		k.lost = true
	}
}

// lines returns it line by line. Where something is missing in the middle, the
// two lines that were cut there are left out as well: half a name would not be
// recognised as one when the lines are cleaned.
func (k *keeper) lines() [][]byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	all := slices.Clone(k.head)
	if k.lost {
		all = all[:bytes.LastIndexByte(all, '\n')+1]
		_, after, _ := bytes.Cut(k.tail, []byte("\n"))
		all = append(all, after...)
	} else {
		all = append(all, k.tail...)
	}
	return bytes.FieldsFunc(all, func(r rune) bool { return r == '\n' || r == '\r' })
}

// watcher notices when the PC slept, or stood still for so long that the times
// measured meanwhile mean nothing. It looks at the clock on the wall every
// second. Whether Go's own timers go on while a PC sleeps could not be found
// out, so nothing here relies on it either way.
type watcher struct {
	now  func() time.Time
	mu   sync.Mutex
	last time.Time
	gaps int
	lost time.Duration // how far the clock jumped, all jumps together
	quit chan struct{}
	once sync.Once
}

// sleepGap is a jump of the clock that is no longer explained by a busy PC.
const sleepGap = 10 * time.Second

func newWatcher(now func() time.Time) *watcher {
	w := &watcher{now: now, last: now().Round(0), quit: make(chan struct{})}
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				w.look()
			case <-w.quit:
				return
			}
		}
	}()
	return w
}

// look compares the clock with the last look and returns how many jumps there
// have been so far. A run that began and ended with different numbers had one in
// the middle. (Looked at once more when a run ends, because the run's own time
// limit may be the first thing to notice that the PC woke up.)
func (w *watcher) look() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now().Round(0) // the clock on the wall, without Go's own count
	gap := now.Sub(w.last)
	w.last = now
	switch {
	case gap > sleepGap:
		w.gaps++
		w.lost += gap
	case gap < -sleepGap: // somebody set the clock back
		w.lost += gap
	}
	return w.gaps
}

// awake is how long it is since the given moment, less the time that was slept.
func (w *watcher) awake(since time.Time) time.Duration {
	w.look()
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last.Sub(since.Round(0)) - w.lost
}

func (w *watcher) stop() { w.once.Do(func() { close(w.quit) }) }
