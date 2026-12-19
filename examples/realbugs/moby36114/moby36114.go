// Package moby36114 models a double lock in Docker's LCOW graph driver.
//
//	Upstream: https://github.com/moby/moby/pull/36114
//	Kind:     deadlock (a goroutine locks a mutex it already holds)
//
// hotAddVHDsAtStart holds the service VM's lock while it attaches disks. When
// one attach failed it rolled back by calling hotRemoveVHDsAtStart, which
// takes the same lock, and Go mutexes are not reentrant. The fix adds a
// variant of the remove function that expects the lock to be held and calls
// that from the rollback.
package moby36114

import "github.com/cB-Sigma/gotlaplus/tla"

// Model attaches two disks to a service VM; each attach may fail. With fixed
// true the rollback uses the variant that does not lock.
func Model(fixed bool) func() {
	return func() {
		svm := tla.NewMutex("svm")
		attached := 0 // only this goroutine touches it

		removeNoLock := func() {
			attached = 0
		}
		hotRemoveVHDs := func() {
			svm.Lock()
			defer svm.Unlock()
			removeNoLock()
		}

		hotAddVHDsAtStart := func() {
			svm.Lock()
			defer svm.Unlock()
			for i := 0; i < 2; i++ {
				if attachFailed := tla.Choose(false, true); attachFailed {
					if fixed {
						removeNoLock()
					} else {
						hotRemoveVHDs()
					}
					return
				}
				attached++
			}
		}

		hotAddVHDsAtStart()
	}
}
