// mobyc46b1194 reproduces an atomicity violation that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/46b1194d996f6535e657bcb88428303305d3fe68
//
// In the signal trap, every interrupt was handled in its own goroutine,
// which incremented a counter and then loaded it again to see whether this
// was the first interrupt. With two interrupts close together both
// increments could land before either load, so both handlers read 2 and the
// cleanup never ran.
//
// want: invariant: CleanupRanOnce is false
package main

import (
	"sync"
	"sync/atomic"
)

var (
	interruptCount int32
	cleanups       int32
	handled        bool
)

// CleanupRanOnce says that once both interrupts have been handled, the
// cleanup has run exactly once.
func CleanupRanOnce() bool {
	return !handled || cleanups == 1
}

func cleanup() {
	atomic.AddInt32(&cleanups, 1)
}

// handle is what Trap runs for one interrupt.
func handle() {
	// If the user really wants to interrupt, let them do so.
	if atomic.LoadInt32(&interruptCount) < 3 {
		atomic.AddInt32(&interruptCount, 1)
		// Initiate the cleanup only once.
		if atomic.LoadInt32(&interruptCount) == 1 {
			cleanup()
		}
	}
}

func main() {
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			handle()
		}()
	}
	wg.Wait()
	handled = true
}
