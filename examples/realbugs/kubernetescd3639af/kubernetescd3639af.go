// Package kubernetescd3639af models a deadlock in the API server's watch
// cache.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/d3639aff7397dd0f0d3553b82043401ff834a356
//	Kind:     deadlock (a lock that an error path forgets to release)
//
// WaitUntilFreshAndList takes the cache's read lock and waits on a condition
// variable until the cache has caught up with the requested resource version.
// A timer goroutine broadcasts after the maximum wait so that the caller can
// give up. The read unlock was deferred only after the wait loop, so the
// "time limit exceeded" return left the read lock held and the next writer,
// the goroutine that applies watch events to the cache, blocked for ever. The
// fix moves the defer to just after the RLock.
package kubernetescd3639af

import "github.com/cB-Sigma/gotlaplus/tla"

// Model has one list request waiting for resource version 1, the timer that
// bounds the wait, and the writer that brings the cache to version 1. With
// fixed true the read lock is released on the timeout path.
func Model(fixed bool) func() {
	return func() {
		cache := tla.NewRWMutex("watchCache")
		cond := tla.NewCond("watchCache.cond", cache.RLocker())
		resourceVersion := tla.NewVar("resourceVersion", 0)
		timeLimitExceeded := tla.NewVar("time limit exceeded", false)

		tla.GoNamed("timer", func() {
			timeLimitExceeded.Store(true)
			cond.Broadcast()
		})

		tla.GoNamed("WaitUntilFreshAndList", func() {
			cache.RLock()
			for resourceVersion.Load() < 1 {
				if timeLimitExceeded.Load() {
					if fixed {
						cache.RUnlock()
					}
					return
				}
				cond.Wait()
			}
			// list the store
			cache.RUnlock()
		})

		// processEvent: a watch event arrives and is applied to the cache.
		cache.Lock()
		resourceVersion.Store(1)
		cond.Broadcast()
		cache.Unlock()
	}
}
