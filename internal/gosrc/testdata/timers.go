// want: panic: too slow
package main

import "time"

// The worker may answer before or after the timer fires; both orders are
// tried, so the slow one is found.
func main() {
	answer := make(chan int, 1)
	go func() { answer <- 1 }()
	timer := time.NewTimer(50 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-answer:
	case <-timer.C:
		panic("too slow")
	}
}
