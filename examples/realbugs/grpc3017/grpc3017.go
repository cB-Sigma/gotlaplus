// Package grpc3017 models a mutex that is never released in grpclb's
// sub-connection cache.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/3017
//	Kind:     deadlock (a missing unlock on an early return)
//
// Removing a sub-connection parks it in a cache and starts a timer that
// deletes it for good. Asking for the same address again cancels the timer,
// and if the timer has already fired it sets an abort flag instead. The
// timer callback took the cache mutex, saw the abort flag and returned
// without unlocking, so the next call on the cache blocked for ever. The fix
// defers the unlock in the callback.
package grpc3017

import "github.com/cB-Sigma/gotlaplus/tla"

const (
	timerPending = iota
	timerFired
	timerStopped
)

// Model removes a sub-connection and asks for it again, twice in a row.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("lbCacheClientConn.mu")
		cached := tla.NewVar("subConnCache has entry", false)

		for range 2 {
			timer := tla.NewVar("timer", timerPending)
			abortDeleting := tla.NewVar("entry.abortDeleting", false)

			// RemoveSubConn
			mu.Lock()
			cached.Store(true)
			tla.GoNamed("timer", func() {
				// The timer fires unless it was stopped first.
				if !timer.CompareAndSwap(timerPending, timerFired) {
					return
				}
				mu.Lock()
				if abortDeleting.Load() {
					if fixed {
						mu.Unlock()
					}
					return
				}
				cached.Store(false)
				mu.Unlock()
			})
			mu.Unlock()

			// NewSubConn for the same address
			mu.Lock()
			if cached.Load() {
				// entry.cancel: timer.Stop reports false if the
				// timer has fired.
				if !timer.CompareAndSwap(timerPending, timerStopped) {
					abortDeleting.Store(true)
				}
				cached.Store(false)
			}
			mu.Unlock()
		}
	}
}
