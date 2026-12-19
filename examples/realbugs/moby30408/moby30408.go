// Package moby30408 models a wait for a plugin activation that had failed.
//
//	Upstream: https://github.com/moby/moby/pull/30408
//	Kind:     deadlock (a condition variable wait whose condition can never become true)
//
// After an earlier fix, a v1 plugin counted as activated once it had a
// manifest. A failed activation records an error and leaves the manifest
// unset, so waitActive kept waiting after the broadcast that announced the
// failure, and no further broadcast was coming. The fix makes the wait loop
// also stop when an activation error has been recorded.
package moby30408

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one activation attempt, which may fail, and one caller waiting
// for it. With fixed true the waiter also checks for an activation error.
func Model(fixed bool) func() {
	return func() {
		activateLock := tla.NewMutex("plugin.activateWait.L")
		activateWait := tla.NewCond("plugin.activateWait", activateLock)
		hasManifest := tla.NewVar("plugin.hasManifest", false)
		activateErr := tla.NewVar("plugin.activateErr", "")

		tla.GoNamed("activate", func() {
			activateLock.Lock()
			// Calling the plugin's activation endpoint works or not.
			if reachable := tla.Choose(true, false); reachable {
				hasManifest.Store(true)
			} else {
				activateErr.Store("plugin did not answer")
			}
			activateLock.Unlock()
			activateWait.Broadcast()
		})

		// waitActive
		activateLock.Lock()
		for !hasManifest.Load() && !(fixed && activateErr.Load() != "") {
			activateWait.Wait()
		}
		activateLock.Unlock()
	}
}
