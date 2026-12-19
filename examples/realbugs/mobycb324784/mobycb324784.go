// Package mobycb324784 models a data race in Docker's BytesPipe.
//
//	Upstream: https://github.com/moby/moby/commit/b32478488ce6d373e44bb8a6c9cb986c773ad48e
//	Kind:     data race (a field is read just after the lock that guards it is released)
//
// Read waits under the pipe's mutex until there is data or the pipe has been
// closed. On the closed path it unlocked the mutex and then returned
// bp.closeErr, reading the field once more without the lock. CloseWithError
// writes that field under the mutex, so a second close racing with the
// return was a data race. The fix copies the error before unlocking.
package mobycb324784

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model has one blocked reader and two calls to CloseWithError.
func Model(fixed bool) func() {
	return func() {
		closeErr := race.New("bp.closeErr")
		mu := tla.NewMutex("bp.mu")
		wait := tla.NewCond("bp.wait", mu)
		closed := tla.NewVar("closed", false)

		closeWithError := func() {
			mu.Lock()
			closeErr.Write()
			closed.Store(true)
			wait.Broadcast()
			mu.Unlock()
		}

		var wg tla.WaitGroup
		wg.Go(func() { // Read on an empty pipe
			mu.Lock()
			for !closed.Load() {
				wait.Wait()
			}
			// The check of closeErr, and with the fix the copy of it.
			closeErr.Read()
			mu.Unlock()
			if !fixed {
				// return 0, bp.closeErr
				closeErr.Read()
			}
		})
		wg.Go(closeWithError)
		wg.Go(closeWithError)
		wg.Wait()
	}
}
