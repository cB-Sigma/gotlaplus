// Package mobyc985175f models a broken waiter count in Docker's named locker.
//
//	Upstream: https://github.com/moby/moby/commit/985175fd8f8f662d5067bd62a89330e9a437375c
//	Kind:     atomicity violation (a counter is read, then decremented by what was read)
//
// The locker keeps one mutex per name and deletes it from its map when a
// holder unlocks and nobody else is waiting. The waiter count was an unsigned
// atomic, and dec read it without synchronisation and then added the two's
// complement of that reading, which takes off however many waiters it saw
// rather than one. With a second goroutine already waiting, the count dropped
// to zero, the first Unlock deleted the entry, and the second goroutine's
// Unlock could not find its lock. The fix makes the count signed and adds -1.
package mobyc985175f

import "github.com/cB-Sigma/gotlaplus/tla"

// Model has two goroutines that lock and unlock the same name.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("Locker.mu")
		exists := tla.NewVar("locks[name] exists", false)
		nameLock := tla.NewMutex("lockCtr.mu")
		waiters := tla.NewVar("lockCtr.waiters", uint32(0))

		dec := func() {
			if fixed {
				waiters.Update(func(v uint32) uint32 { return v - 1 })
				return
			}
			seen := waiters.Load()
			waiters.Update(func(v uint32) uint32 { return v + ^(seen - 1) })
		}

		lock := func() {
			mu.Lock()
			if !exists.Load() {
				exists.Store(true)
			}
			waiters.Update(func(v uint32) uint32 { return v + 1 })
			mu.Unlock()

			nameLock.Lock()
			dec()
		}

		unlock := func() {
			mu.Lock()
			defer mu.Unlock()
			found := exists.Load()
			tla.Assert(found, "Unlock: no such lock, although the caller holds it")
			if !found {
				return
			}
			if waiters.Load() == 0 {
				exists.Store(false)
			}
			nameLock.Unlock()
		}

		var wg tla.WaitGroup
		for range 2 {
			wg.Go(func() {
				lock()
				unlock()
			})
		}
		wg.Wait()
	}
}
