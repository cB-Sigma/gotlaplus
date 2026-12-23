// mobycce9e9ff reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/ce9e9ff4a101eec5632704003fae772e8762eb15
//
// The daemon started a new goroutine for every shutdown signal it received.
// Those goroutines all incremented and tested a plain interruptCount
// variable, and they read the loop variable sig, which the receiving loop
// overwrites with the next signal.
//
// want: data race
package main

import "sync"

func main() {
	c := make(chan string, 2)
	c <- "SIGINT"
	c <- "SIGTERM"
	close(c)

	interruptCount := 0
	cleanups := 0
	var wg sync.WaitGroup
	// When the program was written, one sig variable was shared by every
	// iteration of "for sig := range c".
	var sig string
	for sig = range c {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if sig == "SIGQUIT" {
				return
			}
			// If the user really wants to interrupt, let them do so.
			if interruptCount < 3 {
				interruptCount++
				// Initiate the cleanup only once.
				if interruptCount == 1 {
					cleanups++
				}
			}
		}()
	}
	wg.Wait()
}
