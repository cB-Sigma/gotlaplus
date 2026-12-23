// mobycce9e9ff reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/ce9e9ff4a101eec5632704003fae772e8762eb15
//
// The daemon started a new goroutine for every shutdown signal it received.
// Those goroutines all incremented and tested a plain interruptCount
// variable, and they read the loop variable sig, which the receiving loop
// overwrites with the next signal. The fix uses atomic operations on the
// counter and passes sig to the goroutine as an argument.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

func main() {
	c := make(chan string, 2)
	c <- "SIGINT"
	c <- "SIGTERM"
	close(c)

	var interruptCount int32
	var cleanups int32
	var wg sync.WaitGroup
	// When the program was written, one sig variable was shared by every
	// iteration of "for sig := range c".
	var sig string
	for sig = range c {
		wg.Add(1)
		go func(sig string) {
			defer wg.Done()
			if sig == "SIGQUIT" {
				return
			}
			// If the user really wants to interrupt, let them do so.
			if atomic.LoadInt32(&interruptCount) < 3 {
				// Initiate the cleanup only once.
				if atomic.AddInt32(&interruptCount, 1) == 1 {
					atomic.AddInt32(&cleanups, 1)
				}
			}
		}(sig)
	}
	wg.Wait()
}
