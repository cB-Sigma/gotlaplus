// want: goroutine leak
package main

import "context"

// The worker waits for a result or for cancellation, and main forgets to
// cancel.
func main() {
	ctx, cancel := context.WithCancel(context.Background())
	_ = cancel
	results := make(chan int)
	go func() {
		select {
		case <-ctx.Done():
		case v := <-results:
			_ = v
		}
	}()
}
