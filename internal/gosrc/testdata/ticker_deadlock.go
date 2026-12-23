// want: deadlock
package main

import (
	"sync"
	"time"
)

// When the tick wins, main is holding the lock and blocked on its send,
// and the goroutine is waiting for the lock. A ticker that keeps running
// must not hide that.
func main() {
	var mu sync.Mutex
	ch := make(chan int)
	go func() {
		ticker := time.NewTicker(time.Millisecond)
		select {
		case <-ch:
			return
		case <-ticker.C:
			mu.Lock()
			mu.Unlock()
		}
		<-ch
	}()
	mu.Lock()
	ch <- 1
	mu.Unlock()
}
