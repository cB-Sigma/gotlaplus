// cockroach24808 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/24808
//
// The compactor wakes its worker through a channel with room for one signal.
// Start sent a signal and only then started the worker. If a compaction had
// already been suggested before Start, the channel was full and Start
// blocked for ever, because the only reader had not been started yet.
// The fix makes the send in Start non-blocking.
//
// want: ok
package main

import "math/rand"

type Compactor struct {
	ch chan struct{}
}

// Suggest never blocks: it drops the signal if one is already waiting.
func (c *Compactor) Suggest() {
	select {
	case c.ch <- struct{}{}:
	default:
	}
}

func (c *Compactor) Start(shouldStop chan struct{}) {
	// Wake up immediately to look at the queue.
	select {
	case c.ch <- struct{}{}:
	default:
	}

	go func() {
		for {
			select {
			case <-shouldStop:
				return
			case <-c.ch:
			}
		}
	}()
}

func main() {
	c := &Compactor{ch: make(chan struct{}, 1)}
	shouldStop := make(chan struct{})

	// A suggestion may or may not arrive before Start.
	if rand.Intn(2) == 0 {
		c.Suggest()
	}
	c.Start(shouldStop)
	close(shouldStop)
}
