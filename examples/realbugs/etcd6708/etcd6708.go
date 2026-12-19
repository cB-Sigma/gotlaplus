// Package etcd6708 models a self-deadlock in the etcd v2 HTTP client.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/6708
//	Kind:     deadlock (a read lock taken while holding the write lock)
//
// With the PrioritizeLeader endpoint selection mode, Sync took the cluster
// client's write lock and then called SetEndpoints, which asked the members
// API for the leader. That request went out through the same client, whose
// Do method takes the read lock, so Sync blocked on itself. The fix looks
// the leader up through a private copy of the client before taking the
// write lock, and only installs the result under the lock.
package etcd6708

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to Sync on a client in PrioritizeLeader mode.
func Model(fixed bool) func() {
	return func() {
		clientMu := tla.NewRWMutex("httpClusterClient")
		copyMu := tla.NewRWMutex("clientCopy")
		pinned := tla.NewVar("pinned", 0)

		// do sends one HTTP request through the client guarded by mu.
		do := func(mu *tla.RWMutex) {
			mu.RLock()
			mu.RUnlock()
		}
		// leaderEndpoint asks the members API, through the given
		// client, which endpoint is the leader.
		leaderEndpoint := func(mu *tla.RWMutex) int {
			do(mu)
			return 1
		}

		if !fixed {
			clientMu.Lock()
			pinned.Store(leaderEndpoint(clientMu)) // SetEndpoints, lock held
			clientMu.Unlock()
			return
		}
		leader := leaderEndpoint(copyMu)
		clientMu.Lock()
		pinned.Store(leader)
		clientMu.Unlock()
	}
}
