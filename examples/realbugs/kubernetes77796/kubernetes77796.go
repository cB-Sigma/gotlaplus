// Package kubernetes77796 models a data race fixed in a Kubernetes apiserver
// test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/77796
//	Kind:     data race (a single-caller method run by overlapping goroutines)
//
// Cacher.dispatchEvent truncates the watchersBuffer slice under the cacher
// lock and then walks it without the lock, because it is only ever meant to
// run on one goroutine at a time. A test called it from a new goroutine in
// every iteration of a loop and did not wait for that goroutine before the
// next iteration, so two calls could overlap. The fix adds a WaitGroup and
// waits at the end of each iteration.
package kubernetes77796

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

const iterations = 2

// Model is the test loop. With fixed true each iteration waits for its
// dispatch goroutine, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewRWMutex("cacher lock")
		watchersBuffer := race.New("watchersBuffer")

		dispatchEvent := func() {
			// startDispatching resets the buffer under the lock.
			lock.Lock()
			watchersBuffer.Write()
			lock.Unlock()

			// The buffer is then read without the lock.
			watchersBuffer.Read()
		}

		for range iterations {
			wg := tla.NewWaitGroup("iteration")
			wg.Go(dispatchEvent)
			if fixed {
				wg.Wait()
			}
		}
	}
}
