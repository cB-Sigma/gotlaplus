// Package moby17176 models a missing unlock in Docker's devicemapper driver.
//
//	Upstream: https://github.com/moby/moby/pull/17176
//	Kind:     deadlock (a mutex is not released on an early return)
//
// cleanupDeletedDevices took the device set lock and returned straight away
// when there were no deleted devices, without dropping the lock. With deferred
// deletion enabled, the next operation that needed the lock hung for ever.
// The fix unlocks before the early return.
package moby17176

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs the cleanup once and then lets another device operation take
// the lock. With fixed true the early return releases the lock.
func Model(fixed bool) func() {
	return func() {
		devices := tla.NewMutex("devices")
		// How many devices are waiting for deferred deletion is up to
		// the environment.
		deletedDevices := tla.Choose(0, 1)

		cleanupDeletedDevices := func() {
			devices.Lock()
			if deletedDevices == 0 {
				if fixed {
					devices.Unlock()
				}
				return
			}
			// Collect the deleted devices, then delete them without
			// holding the lock.
			devices.Unlock()
		}

		cleanupDeletedDevices()

		acquired := tla.NewChan[bool]("acquired", 0)
		tla.GoNamed("deviceOp", func() {
			devices.Lock()
			defer devices.Unlock()
			acquired.Send(true)
		})
		acquired.Recv()
	}
}
