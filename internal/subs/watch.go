package subs

import (
	"context"
	"fmt"
	"os/exec"
	"sync/atomic"
	"time"
)

// Nothing here waits for ever. A film can be on a drive that stops
// answering without saying so (a network drive whose PC has gone to sleep,
// a disk that is failing), and then the program that reads it hangs, and
// so would whoever waits for that program. The films of such a drive are to
// be tried again later, so an extraction that hangs has to end by itself.
//
// What is watched is whether anything still moves, not how long it takes:
// a large film on a slow drive takes its time.

// patience says how long is waited for what.
type patience struct {
	// tick is how often a running converter is looked at. What follows is
	// counted in such looks and not in time by the clock: a laptop that was
	// asleep for a night in the middle of a film has not been hanging for a
	// night.
	tick time.Duration
	// quiet is after how many looks in a row at which nothing had moved the
	// converter is taken to hang. blind is the same where it cannot be seen
	// how much the converter has read (see bytesRead), and it may be busy
	// with a long stretch of film that nothing is written for.
	quiet, blind int
	// look is how long anything may take that has only to look at the
	// film's file, ffprobe among it.
	look time.Duration
	// stop is how long a program that was told to end is waited for. One
	// that hangs in reading may not be able to end until that is over. It
	// is left behind then, and ends when it can.
	stop time.Duration
}

// usualPatience is three minutes without a sign of life: far longer than a
// disk takes to start turning, or a network drive to come back.
var usualPatience = patience{tick: 5 * time.Second, quiet: 36, blind: 120, look: time.Minute, stop: 10 * time.Second}

// most is after how many looks a reading is ended although something still
// moves: ffmpeg can go round in circles in a file that is damaged in just
// the wrong way. A film is read far faster than it plays, from anything it
// could be watched from, so twice its length is ample, and never less than
// an hour. (A film can say that it is months long. It is not believed.)
func (p patience) most(lengthMs int64) int64 {
	limit := 6 * time.Hour // for a film that does not say how long it is
	if lengthMs > 0 {
		const day = 24 * time.Hour
		limit = max(time.Hour, 2*time.Duration(min(lengthMs, day.Milliseconds()))*time.Millisecond)
	}
	return int64(limit / p.tick)
}

// inTime runs fn for as long as it may take and returns what it returned.
// If fn has not come back by then it is left to itself: whatever it does
// has to be harmless when it comes back later. ctx also ends the waiting,
// and is what fn should go by.
func inTime[T any](ctx context.Context, most time.Duration, fn func(ctx context.Context) (T, error)) (T, error) {
	type answer struct {
		value T
		err   error
	}
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	back := make(chan answer, 1)
	go func() {
		v, err := fn(ctx)
		back <- answer{v, err}
	}()
	select {
	case a := <-back:
		return a.value, a.err
	case <-ctx.Done():
	}
	// It may be about to say so itself, and better.
	select {
	case a := <-back:
		return a.value, a.err
	case <-time.After(min(most, time.Second)):
		var none T
		return none, ctx.Err()
	}
}

// attend runs a program and stays with it until it ends, or is stopped:
// because ctx has ended, because nothing has moved for too long, or because
// it has taken too long altogether. (The last two are ErrNotReadThrough.)
//
// follow reads what the program writes, in a goroutine of its own, and
// hands on whatever is to be told; tell is called with that, here in the
// caller's goroutine. signs returns a number that changes whenever the
// program has got something done that can be seen from outside.
func (p patience) attend(ctx context.Context, cmd *exec.Cmd, most int64, follow func(say func(int)), tell func(int), signs func() int64) error {
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("the converter could not be started: %w", err)
	}
	said, left := make(chan int), make(chan struct{})
	defer close(left) // whoever is still talking then talks to nobody
	ended := make(chan error, 1)
	go func() {
		follow(func(v int) {
			select {
			case said <- v:
			case <-left:
			}
		})
		// (All that a program writes must have been read before it is
		// waited for.)
		ended <- cmd.Wait()
	}()

	look := time.NewTicker(p.tick)
	defer look.Stop()
	var looks int64
	var last int64 = -1
	still := 0
	var reason error
	var enough <-chan time.Time
	stop := func(why error) {
		if reason == nil {
			reason = why
			cmd.Process.Kill()
			enough = time.After(p.stop)
		}
	}
	over := ctx.Done()
	for {
		select {
		case v := <-said:
			if reason == nil {
				tell(v)
			}
		case err := <-ended:
			if reason != nil {
				return reason
			}
			return err
		case <-over:
			over = nil
			stop(ctx.Err())
		case <-enough:
			return reason
		case <-look.C:
			looks++
			read, seen := bytesRead(cmd.Process)
			now := read + signs()
			if now == last {
				still++
			} else {
				still, last = 0, now
			}
			limit := p.blind
			if seen {
				limit = p.quiet
			}
			switch {
			case still >= limit:
				stop(fmt.Errorf("%w: nothing has moved for %v", ErrNotReadThrough, (time.Duration(still) * p.tick).Round(time.Second)))
			case looks >= most:
				stop(fmt.Errorf("%w: it was still being read after %v", ErrNotReadThrough, (time.Duration(looks) * p.tick).Round(time.Second)))
			}
		}
	}
}

// tally counts what goes through it.
type tally struct{ n atomic.Int64 }

func (c *tally) Write(b []byte) (int, error) {
	c.n.Add(int64(len(b)))
	return len(b), nil
}
