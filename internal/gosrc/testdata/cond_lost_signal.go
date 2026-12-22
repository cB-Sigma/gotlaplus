// want: deadlock
package main

import "sync"

var mu sync.Mutex

// The signal is sent before the other goroutine waits, and nothing records
// that it happened, so the wait never ends.
func main() {
	cond := sync.NewCond(&mu)
	done := make(chan bool)
	started := make(chan bool)
	go func() {
		started <- true
		mu.Lock()
		cond.Wait()
		mu.Unlock()
		done <- true
	}()
	<-started
	mu.Lock()
	cond.Signal()
	mu.Unlock()
	<-done
}
