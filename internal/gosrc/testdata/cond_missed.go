// want: data race on ready
package main

import "sync"

var (
	mu    sync.Mutex
	ready bool
)

// The waiter checks ready without holding the lock, so the signal can come
// between the check and the Wait and be missed.
func main() {
	cond := sync.NewCond(&mu)
	done := make(chan bool)
	go func() {
		if !ready {
			mu.Lock()
			cond.Wait()
			mu.Unlock()
		}
		done <- true
	}()
	mu.Lock()
	ready = true
	cond.Signal()
	mu.Unlock()
	<-done
}
