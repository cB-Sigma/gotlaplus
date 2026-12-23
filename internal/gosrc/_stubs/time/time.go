// Package time is gotlaplus's stand-in for the standard time package.
//
// There is no clock. A timer or a ticker can fire at any moment, a sleep
// takes no time, and the functions that read the real clock are refused.
package time

type Duration int64

const (
	Nanosecond  Duration = 1
	Microsecond          = 1000 * Nanosecond
	Millisecond          = 1000 * Microsecond
	Second               = 1000 * Millisecond
	Minute               = 60 * Second
	Hour                 = 60 * Minute
)

// Time is a moment. Without a clock all moments are the same.
type Time struct{}

type (
	Month    int
	Weekday  int
	Location struct{}
)

var UTC = &Location{}

// After is understood as a case of a select: a timeout that can fire at any
// moment.
func After(d Duration) <-chan Time { panic("gotlaplus: intrinsic") }

// Sleep takes no time.
func Sleep(d Duration) { panic("gotlaplus: intrinsic") }

func Now() Time             { panic("gotlaplus: intrinsic") }
func Since(t Time) Duration { panic("gotlaplus: intrinsic") }
func Until(t Time) Duration { panic("gotlaplus: intrinsic") }

// Timer fires once, at any moment, unless it is stopped first.
type Timer struct {
	C    <-chan Time
	c    chan Time
	lock chan struct{} // a one-slot channel used as a mutex
	stop chan struct{}
	done bool // fired or stopped
}

func NewTimer(d Duration) *Timer {
	c := make(chan Time, 1)
	t := &Timer{C: c, c: c, lock: make(chan struct{}, 1), stop: make(chan struct{})}
	go func() {
		select {
		case <-After(d):
			t.lock <- struct{}{}
			if !t.done {
				t.done = true
				t.c <- Time{}
			}
			<-t.lock
		case <-t.stop:
		}
	}()
	return t
}

// Stop prevents the timer from firing. It reports whether it did.
func (t *Timer) Stop() bool {
	t.lock <- struct{}{}
	active := !t.done
	if active {
		t.done = true
		close(t.stop)
	}
	<-t.lock
	return active
}

// AfterFunc calls f in its own goroutine at any moment, unless the timer is
// stopped first.
func AfterFunc(d Duration, f func()) *Timer {
	t := &Timer{lock: make(chan struct{}, 1), stop: make(chan struct{})}
	go func() {
		select {
		case <-After(d):
			t.lock <- struct{}{}
			run := !t.done
			t.done = true
			<-t.lock
			if run {
				f()
			}
		case <-t.stop:
		}
	}()
	return t
}

// Ticker fires again and again, at any moments, until it is stopped.
type Ticker struct {
	C    <-chan Time
	c    chan Time
	stop chan struct{}
}

func NewTicker(d Duration) *Ticker {
	c := make(chan Time, 1)
	t := &Ticker{C: c, c: c, stop: make(chan struct{})}
	go func() {
		for {
			select {
			case <-After(d):
				select {
				case t.c <- Time{}:
				default: // nobody took the last tick; drop this one
				}
			case <-t.stop:
				return
			}
		}
	}()
	return t
}

// Stop ends the ticker. Call it once.
func (t *Ticker) Stop() { close(t.stop) }

// Tick is a ticker that is never stopped.
func Tick(d Duration) <-chan Time { return NewTicker(d).C }
