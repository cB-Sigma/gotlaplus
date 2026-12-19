// Package moby29733 models a lost activation in Docker's v1 plugin registry.
//
//	Upstream: https://github.com/moby/moby/pull/29733
//	Kind:     deadlock (a condition variable wait with nobody left to signal)
//
// Each plugin had an "activated" flag guarded by a condition variable, and
// callers such as GetAll wait on it before using the plugin. Registering a
// new handler with Handle cleared the flag on every known plugin so that the
// handlers would run again on the next activation. For a plugin that was
// already loaded no further activation was coming, so the next waiter slept
// for ever. The fix derives "activated" from the plugin's manifest, which is
// never unset, and has Handle clear a separate handlersRun flag instead.
package moby29733

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is an already activated plugin, a call to Handle, and a caller that
// waits for the plugin to be active. With fixed true Handle no longer
// touches the activation state.
func Model(fixed bool) func() {
	return func() {
		activateLock := tla.NewMutex("plugin.activateWait.L")
		activateWait := tla.NewCond("plugin.activateWait", activateLock)
		handlers := tla.NewRWMutex("handlers")

		// The plugin was loaded and activated some time ago.
		activatedFlag := tla.NewVar("plugin.activated", true)
		hasManifest := tla.NewVar("plugin.hasManifest", true)
		handlersRun := tla.NewVar("plugin.handlersRun", true)

		activated := func() bool {
			if fixed {
				return hasManifest.Load()
			}
			return activatedFlag.Load()
		}

		waitActive := func() {
			activateLock.Lock()
			for !activated() {
				activateWait.Wait()
			}
			activateLock.Unlock()
		}

		handle := func() {
			handlers.Lock()
			defer handlers.Unlock()
			// Add the handler to the table, then make sure it gets
			// run for the plugins that are already there.
			if fixed {
				activateLock.Lock()
				if activated() {
					handlersRun.Store(false)
				}
				activateLock.Unlock()
			} else {
				activatedFlag.Store(false)
			}
		}

		tla.GoNamed("Handle", handle)
		tla.GoNamed("GetAll", waitActive)
	}
}
