// want: data race on hits
package main

import "sync/atomic"

var hits int64

// One goroutine updates the counter atomically and the other reads it
// plainly, which is still a race.
func main() {
	done := make(chan bool)
	go func() {
		atomic.AddInt64(&hits, 1)
		done <- true
	}()
	_ = hits
	<-done
}
