// Package kubernetesc5cc841a models a deadlock in the scheduler's
// equivalence cache handling.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/5cc841a337fe2a8bcfe29450a6bc4650d9e348c2
//	Kind:     deadlock (a lock that an error path forgets to release)
//
// podFitsOnNode locked the equivalence cache before looking up a predicate
// result and unlocked it at the bottom of the loop body. If the cached entry
// was invalid it ran the predicate itself, and when the predicate returned an
// error the function returned from the middle of the loop without unlocking.
// The next predicate evaluation, and the event handlers that invalidate the
// cache, then waited for the lock for ever. The fix wraps the locked section
// in an inline function and unlocks with defer.
package kubernetesc5cc841a

import "github.com/cB-Sigma/gotlaplus/tla"

// Model lets the scheduler evaluate one predicate for each of two pods while
// an event handler invalidates the cache. With fixed true the lock is
// released on the error path too.
func Model(fixed bool) func() {
	return func() {
		ecache := tla.NewMutex("ecache")

		podFitsOnNode := func() {
			ecache.Lock()
			// The cached result is invalid, so the predicate runs. Whether
			// it fails is up to the predicate.
			if failed := tla.Choose(false, true); failed {
				if fixed {
					ecache.Unlock()
				}
				return
			}
			// store the fresh result in the cache
			ecache.Unlock()
		}

		tla.GoNamed("event handler", func() {
			ecache.Lock()
			// invalidate cached predicates for a node
			ecache.Unlock()
		})

		// The scheduling loop.
		podFitsOnNode()
		podFitsOnNode()
	}
}
