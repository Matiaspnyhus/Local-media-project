package hls

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"time"
)

// Starting a converter and, above all, ending it. ffmpeg dies within a few
// thousandths of a second when it is told to, and its output ends with it.
// But it may be waiting for a disk that has gone away, and then the system
// cannot end it before the disk answers; what stands in ffmpeg's place on
// this PC may have started something else that holds on to its output; and
// one that has sent everything may not leave. Nobody is to wait for any of
// that for longer than a few seconds: neither the viewer who jumped, nor
// the program when it is closed.
type grace struct {
	// parting is how long a converter that has been told to end, or is gone,
	// may keep its output open. After that nobody listens any more.
	parting time.Duration
	// farewell is how long one that has closed its output may take to leave
	// by itself.
	farewell time.Duration
	// all is the longest anybody waits for a converter that has been told to
	// end. It is a little more than twice parting: once for its output, once
	// for itself.
	all time.Duration
}

var usualGrace = grace{parting: time.Second, farewell: 3 * time.Second, all: 3 * time.Second}

// A process is one ffmpeg that has been started. Reading from it takes what
// it sends.
type process struct {
	cmd   *exec.Cmd
	out   *os.File
	gone  chan struct{} // closed when it is no longer there; how it ended is known then
	grace grace
	// took is how much of what it sent has been taken, and waits says that
	// whoever takes it is waiting for more at this moment.
	took  atomic.Int64
	waits atomic.Bool
	// lingers says that it did not leave by itself when all it sent had been
	// taken, and had to be told to.
	lingers atomic.Bool
}

// start starts ffmpeg. left is called when it is no longer there.
func start(cmd *exec.Cmd, g grace, left func()) (*process, error) {
	hideWindow(cmd)
	apart(cmd)
	cmd.WaitDelay = g.parting // for its error output, if something else holds on to that
	out, in, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = in
	err = cmd.Start()
	in.Close()
	if err != nil {
		out.Close()
		return nil, err
	}
	p := &process{cmd: cmd, out: out, gone: make(chan struct{}), grace: g}
	go func() {
		cmd.Wait()
		left()
		close(p.gone)
	}()
	return p, nil
}

// Read takes what ffmpeg sends. When its output has been closed from this
// side, that is the end of it.
func (p *process) Read(b []byte) (int, error) {
	p.waits.Store(true)
	n, err := p.out.Read(b)
	p.waits.Store(false)
	p.took.Add(int64(n))
	if errors.Is(err, os.ErrClosed) {
		err = io.EOF
	}
	return n, err
}

// close gives up on what ffmpeg sends. Whoever is waiting for it stops, and
// whatever still sends finds that nobody takes it, and ends for that.
func (p *process) close() { p.out.Close() }

func (p *process) isGone() bool {
	select {
	case <-p.gone:
		return true
	default:
		return false
	}
}

// end tells ffmpeg to end, in the way that cannot be refused, and does not
// wait for it.
func (p *process) end() {
	if !p.isGone() {
		end(p.cmd.Process)
	}
}

// leave waits for ffmpeg to be gone once all it sent has been taken. One
// that does not go by itself is told to. It returns how ffmpeg ended, or
// nil if it is still there: then it waits for something the system cannot
// take it away from.
func (p *process) leave(told <-chan struct{}) *os.ProcessState {
	select {
	case <-p.gone:
	case <-told:
	case <-time.After(p.grace.farewell):
		p.lingers.Store(true)
	}
	p.end()
	select {
	case <-p.gone:
		return p.cmd.ProcessState
	case <-time.After(p.grace.parting):
		return nil
	}
}
