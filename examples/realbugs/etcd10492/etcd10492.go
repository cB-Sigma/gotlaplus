// Package etcd10492 models a self-deadlock in the etcd lessor.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/10492
//	Kind:     deadlock (a mutex locked twice by the same goroutine)
//
// Renew held the lessor's mutex while it called the checkpointer callback.
// The checkpointer ends up in Lessor.Checkpoint, which takes the same mutex,
// so a renew of a lease with a remaining TTL blocked on itself. The fix
// reads what it needs under a read lock, releases it, calls the checkpointer
// with no lock held and only then takes the write lock to refresh the lease.
package etcd10492

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one Renew of a lease that has a checkpointed remaining TTL, on a
// lessor whose checkpointer calls back into Checkpoint.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewRWMutex("lessor.mu")
		hasCheckpointer := tla.NewVar("lessor.cp set", false)
		remainingTTL := tla.NewVar("lease.remainingTTL", 5)

		// Checkpoint is what the checkpointer eventually calls.
		checkpoint := func(ttl int) {
			mu.Lock()
			remainingTTL.Store(ttl)
			mu.Unlock()
		}

		setCheckpointer := func() {
			mu.Lock()
			hasCheckpointer.Store(true)
			mu.Unlock()
		}

		renew := func() {
			if !fixed {
				mu.Lock()
				if hasCheckpointer.Load() && remainingTTL.Load() > 0 {
					checkpoint(0) // still holding lessor.mu
				}
				mu.Unlock()
				return
			}
			mu.RLock()
			clearRemainingTTL := hasCheckpointer.Load() && remainingTTL.Load() > 0
			mu.RUnlock()
			if clearRemainingTTL {
				checkpoint(0)
			}
			mu.Lock() // refresh the lease expiry
			mu.Unlock()
		}

		setCheckpointer()
		renew()
	}
}
