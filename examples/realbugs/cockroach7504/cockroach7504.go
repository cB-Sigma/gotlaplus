// Package cockroach7504 models a lock-order deadlock fixed in CockroachDB's
// table lease manager.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/7504
//	Kind:     deadlock (two mutexes taken in opposite orders)
//
// Looking a lease up by table name locks the name cache and then the lease.
// Releasing a lease locked the lease and, still holding it, removed the
// lease from the name cache, which locks the cache. The two paths could
// each hold one lock and wait for the other. The fix settles on one order,
// name cache before lease: release updates the lease under its own mutex,
// lets go of it, and only then removes the lease from the cache.
package cockroach7504

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs AcquireByName against Release for the same lease. With fixed
// true release drops the lease mutex before touching the name cache.
func Model(fixed bool) func() {
	return func() {
		tableMu := tla.NewMutex("tableState.mu")
		cacheMu := tla.NewMutex("tableNameCache.mu")
		leaseMu := tla.NewMutex("lease.mu")
		inNameCache := tla.NewVar("inNameCache", true)
		refcount := tla.NewVar("lease.refcount", 1)
		released := tla.NewVar("lease.released", false)
		var calls tla.WaitGroup

		calls.Go(func() { // AcquireByName
			cacheMu.Lock()
			if inNameCache.Load() {
				leaseMu.Lock()
				if !released.Load() {
					refcount.Update(func(n int) int { return n + 1 })
				}
				leaseMu.Unlock()
			}
			cacheMu.Unlock()
		})

		calls.Go(func() { // Release
			removeFromNameCache := func() {
				cacheMu.Lock()
				inNameCache.Store(false)
				cacheMu.Unlock()
			}
			tableMu.Lock()
			leaseMu.Lock()
			unused := refcount.Update(func(n int) int { return n - 1 }) == 0
			if unused {
				released.Store(true)
			}
			if fixed {
				leaseMu.Unlock()
				if unused {
					removeFromNameCache()
				}
			} else {
				if unused {
					removeFromNameCache()
				}
				leaseMu.Unlock()
			}
			tableMu.Unlock()
		})

		calls.Wait()
	}
}
