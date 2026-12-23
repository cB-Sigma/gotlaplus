// grpc660 reproduces a goroutine leak that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/660
//
// The closed-loop benchmark client runs each RPC in its own goroutine, which
// reports the outcome on an unbuffered done channel. The loop that starts
// them waits for either that report or the stop signal. When the stop signal
// won, the loop returned and the RPC goroutine stayed blocked on its send.
//
// want: goroutine leak
package main

import "math/rand"

type benchmarkClient struct {
	stop chan bool
}

func (bc *benchmarkClient) doCloseLoopUnary() {
	done := make(chan bool)
	for i := 0; i < 2; i++ {
		go func() {
			// The call either succeeds or fails.
			if rand.Intn(2) == 0 {
				done <- false
				return
			}
			done <- true
		}()
		select {
		case <-bc.stop:
			return
		case <-done:
		}
	}
}

func main() {
	bc := &benchmarkClient{stop: make(chan bool)}
	go bc.doCloseLoopUnary()
	// The benchmark is shut down.
	close(bc.stop)
}
