// want: deadlock
package main

import "sync"

var mu sync.RWMutex

// A reader that takes the read lock twice deadlocks when a writer arrives
// in between: the writer waits for the first read lock, and the second read
// lock waits for the writer.
func main() {
	done := make(chan bool)
	go func() {
		mu.Lock()
		mu.Unlock()
		done <- true
	}()
	mu.RLock()
	mu.RLock()
	mu.RUnlock()
	mu.RUnlock()
	<-done
}
