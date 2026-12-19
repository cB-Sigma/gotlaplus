// Package cockroachce9631ff models a data race fixed in CockroachDB's
// system config.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/e9631ff35d1418bd9cb18e56e3180bd195c64f89
//	Kind:     data race (a global read without the lock its writers take)
//
// The config package has global hooks that tests install and remove while
// holding testingLock. GetZoneConfigForID and GetLargestObjectID, which run
// on server goroutines, checked the hook for nil and then called it without
// taking that lock, so they could read the variable while a test was
// changing it. The fix copies the hook into a local under testingLock and
// uses the copy.
package cockroachce9631ff

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is a zone config lookup running while a test removes the hook.
// With fixed true the lookup reads the hook once, under testingLock.
func Model(fixed bool) func() {
	return func() {
		hook := race.New("ZoneConfigHook")
		testingLock := tla.NewMutex("testingLock")

		tla.GoNamed("GetZoneConfigForID", func() {
			if fixed {
				testingLock.Lock()
				hook.Read()
				testingLock.Unlock()
				return
			}
			hook.Read() // is it nil?
			hook.Read() // call it
		})

		// The test's cleanup clears the hook.
		testingLock.Lock()
		hook.Write()
		testingLock.Unlock()
	}
}
