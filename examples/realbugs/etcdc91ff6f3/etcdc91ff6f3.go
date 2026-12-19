// Package etcdc91ff6f3 models a self-deadlock in the etcd gRPC proxy's watch
// broadcast.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/91ff6f30b50a14158ec10cdd24836d775a336f52
//	Kind:     deadlock (a read lock taken while holding the write lock)
//
// A watchBroadcast guards its set of receivers with a read-write mutex, and
// its size and empty helpers take the read lock. delete removed a watcher
// with the write lock held and then called empty to decide whether to
// adjust a metric, so it waited for a lock it was holding itself. The fix
// looks at the length of the receiver set directly while the lock is held.
package etcdc91ff6f3

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one broadcast with two watchers, one of which is deleted.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewRWMutex("watchBroadcast.mu")
		receivers := tla.NewVar("receivers", 2)
		coalescing := tla.NewVar("watchersCoalescing", 1)

		size := func() int {
			mu.RLock()
			defer mu.RUnlock()
			return receivers.Load()
		}
		empty := func() bool { return size() == 0 }

		// delete(w)
		mu.Lock()
		receivers.Update(func(n int) int { return n - 1 })
		var others bool
		if fixed {
			others = receivers.Load() > 0
		} else {
			others = !empty()
		}
		if others {
			coalescing.Update(func(n int) int { return n - 1 })
		}
		mu.Unlock()
	}
}
