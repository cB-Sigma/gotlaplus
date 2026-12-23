// Package time is gotlaplus's stand-in for the standard time package.
//
// There is no clock. A timer or a ticker can fire at any moment, a sleep
// takes no time, and the functions that read the real clock are refused.
// Durations keep their order but not their size: TLC's integers are 32 bits
// wide, and an hour in nanoseconds would not fit.
package time

import "math/rand"

type Duration int64

const (
	Nanosecond  Duration = 1
	Microsecond          = 10 * Nanosecond
	Millisecond          = 10 * Microsecond
	Second               = 10 * Millisecond
	Minute               = 10 * Second
	Hour                 = 10 * Minute
)

// Time is a moment. Without a clock all moments are the same.
type Time struct{}

type (
	Month    int
	Weekday  int
	Location struct{}
)

var UTC = &Location{}

// After returns a channel that a value can arrive on at any moment.
func After(d Duration) <-chan Time { panic("gotlaplus: intrinsic") }

// Sleep takes no time.
func Sleep(d Duration) { panic("gotlaplus: intrinsic") }

func Now() Time             { panic("gotlaplus: intrinsic") }
func Since(t Time) Duration { panic("gotlaplus: intrinsic") }
func Until(t Time) Duration { panic("gotlaplus: intrinsic") }

// The channel of a timer or ticker is special: while it is armed, a receive
// from it can succeed at any moment. These four are built into the
// translator.
func newTimerChan() chan Time  { panic("gotlaplus: intrinsic") }
func newTickerChan() chan Time { panic("gotlaplus: intrinsic") }
func disarm(c chan Time) bool  { panic("gotlaplus: intrinsic") } // reports whether it was armed
func arm(c chan Time) bool     { panic("gotlaplus: intrinsic") } // reports whether it was armed

// Timer fires once, at any moment, unless it is stopped first.
type Timer struct {
	C <-chan Time
	c chan Time

	// For AfterFunc, which runs a function instead of sending on C.
	fn   func()
	stop chan struct{}
	done bool
}

func NewTimer(d Duration) *Timer {
	c := newTimerChan()
	return &Timer{C: c, c: c}
}

// Stop prevents the timer from firing and reports whether it did. When it
// reports false the timer had already fired; as in Go before 1.23, the
// value may then still be waiting in C.
func (t *Timer) Stop() bool {
	if t.fn != nil {
		return t.halt()
	}
	if !disarm(t.c) {
		return false // already fired and received, or already stopped
	}
	if rand.Intn(2) == 0 {
		return true
	}
	// It fired just before Stop: the value is in the channel.
	select {
	case t.c <- Time{}:
	default:
	}
	return false
}

// Reset arms the timer again and reports whether it was still armed.
func (t *Timer) Reset(d Duration) bool { return arm(t.c) }

// AfterFunc calls f in its own goroutine at any moment, unless the timer is
// stopped first.
func AfterFunc(d Duration, f func()) *Timer {
	t := &Timer{fn: f, stop: make(chan struct{})}
	go func() {
		select {
		case <-After(d):
			if t.fire() {
				f()
			}
		case <-t.stop:
		}
	}()
	return t
}

//gotlaplus:onestep
func (t *Timer) fire() bool {
	if t.done {
		return false
	}
	t.done = true
	return true
}

//gotlaplus:onestep
func (t *Timer) halt() bool {
	if t.done {
		return false
	}
	t.done = true
	close(t.stop)
	return true
}

// Ticker fires again and again, at any moments, until it is stopped.
type Ticker struct {
	C <-chan Time
	c chan Time
}

func NewTicker(d Duration) *Ticker {
	c := newTickerChan()
	return &Ticker{C: c, c: c}
}

func (t *Ticker) Stop()            { disarm(t.c) }
func (t *Ticker) Reset(d Duration) {}

// Tick is a ticker that is never stopped.
func Tick(d Duration) <-chan Time { return NewTicker(d).C }
