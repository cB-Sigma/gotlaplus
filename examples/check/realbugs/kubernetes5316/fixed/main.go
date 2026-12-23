// kubernetes5316 reproduces a goroutine leak that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/5316
//
// The API server ran each request in a goroutine and waited for its result
// with a timeout. The result channels were unbuffered, so when the timeout
// won, the worker stayed blocked on its send for ever. The fix gives each
// channel a buffer of one.
//
// want: ok
package main

import (
	"math/rand"
	"time"
)

func main() {
	done := make(chan bool, 1)
	errs := make(chan string, 1)
	go func() {
		// The request either fails or succeeds; both are possible.
		if rand.Intn(2) == 0 {
			errs <- "request failed"
		} else {
			done <- true
		}
	}()
	select {
	case <-done:
	case <-errs:
	case <-time.After(time.Second):
	}
}
