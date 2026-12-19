// Package etcdc3edd363 models a data race on the revision of etcd's auth
// store.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/3edd36315d1f57c76deed13b5aacfa6403ff4dc0
//	Kind:     data race (a counter incremented by one goroutine and read by others)
//
// Every change to users, roles or permissions bumps authStore.revision
// with a plain increment, on the goroutine that applies the change.
// Request goroutines read the same field to stamp new tokens and to reject
// requests that carry an older revision. The field had no synchronisation
// of its own, so a permission check could read it in the middle of an
// increment. The fix makes every access an atomic load, store or add.
package etcdc3edd363

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one applied auth change next to one permission check.
func Model(fixed bool) func() {
	return func() {
		if fixed {
			revision := tla.NewVar("authStore.revision", uint64(1))
			tla.GoNamed("apply auth change", func() {
				// commitRevision
				revision.Update(func(r uint64) uint64 { return r + 1 })
				revision.Load()
			})
			tla.GoNamed("isOpPermitted", func() {
				revision.Load()
			})
			return
		}

		revision := race.New("authStore.revision")
		tla.GoNamed("apply auth change", func() {
			// commitRevision: as.revision++, then read it back
			revision.Read()
			revision.Write()
			revision.Read()
		})
		tla.GoNamed("isOpPermitted", func() {
			revision.Read()
		})
	}
}
