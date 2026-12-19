// Package kubernetesc3c345ab models a data race in the attach/detach
// reconciler tests.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/3c345abafd024853d8ff0fb332db6076cfc610c5
//	Kind:     data race (a read that skips the lock the writer uses)
//
// The fake volume plugin appends to its Attachers slice, under its lock,
// every time the reconciler asks it for a new attacher. The test's wait
// helpers read that slice directly from the struct field, without the lock,
// while the reconciler goroutine was still running. The fix adds
// GetAttachers and GetDetachers, which take the read lock, and makes the
// test use them.
package kubernetesc3c345ab

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs the reconciler's NewAttacher call against the test's look at
// the list. With fixed true the test reads through the locked getter.
func Model(fixed bool) func() {
	return func() {
		attachers := race.New("FakeVolumePlugin.Attachers")
		lock := tla.NewRWMutex("FakeVolumePlugin")

		tla.GoNamed("reconciler", func() {
			// NewAttacher
			lock.Lock()
			attachers.Write()
			lock.Unlock()
		})

		// waitForAttachCallCount
		if fixed {
			lock.RLock()
		}
		attachers.Read()
		if fixed {
			lock.RUnlock()
		}
	}
}
