// Package etcdcae062a0 models a self-deadlock in the etcd v2 HTTP client.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/ae062a0825a4100d0cf9ac7c8bb0fa1ca69c6814
//	Kind:     deadlock (a read lock taken while holding the write lock)
//
// Sync refreshes the cluster client's endpoint list from the members API.
// It took the client's write lock first and then listed the members, but
// the members API sends its request through that same client, whose Do
// method takes the read lock to pick an endpoint. Sync therefore blocked on
// itself. The fix lists the members first and takes the write lock only to
// install the new endpoints.
package etcdcae062a0

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to Sync.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewRWMutex("httpClusterClient")
		endpoints := tla.NewVar("endpoints", []string{"a"})

		// do is httpClusterClient.Do: copy the endpoints under the read
		// lock, then try them.
		do := func() []string {
			mu.RLock()
			eps := endpoints.Load()
			mu.RUnlock()
			return eps
		}
		// listMembers is MembersAPI.List, which goes through do.
		listMembers := func() []string {
			do()
			return []string{"a", "b"}
		}

		if !fixed {
			mu.Lock()
			members := listMembers()
			endpoints.Store(members)
			mu.Unlock()
			return
		}
		members := listMembers()
		mu.Lock()
		endpoints.Store(members)
		mu.Unlock()
	}
}
