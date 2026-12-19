// Package kubernetesc04e2dee models a deadlock in the Azure cloud provider's
// zone lookup.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/04e2deeb287f7d60372ed853a75acfff3668cedc
//	Kind:     deadlock (a lock that an error path forgets to release)
//
// GetZone took faultMutex, fetched the fault domain from the instance
// metadata service if it was not cached yet, and unlocked at the end of the
// function. When the fetch failed it returned the error straight away, with
// the mutex still held, so every later call blocked for ever. The fix unlocks
// with defer.
package kubernetesc04e2dee

import "github.com/cB-Sigma/gotlaplus/tla"

// Model calls GetZone twice, as a caller that retries after an error would.
// With fixed true the mutex is released on every return path.
func Model(fixed bool) func() {
	return func() {
		faultMutex := tla.NewMutex("faultMutex")
		cached := false // faultDomain != nil; only read with the mutex held

		getZone := func() (ok bool) {
			faultMutex.Lock()
			if !cached {
				// The metadata request can fail; that is up to the network.
				if failed := tla.Choose(false, true); failed {
					if fixed {
						faultMutex.Unlock()
					}
					return false
				}
				cached = true
			}
			faultMutex.Unlock()
			return true
		}

		getZone()
		getZone()
	}
}
