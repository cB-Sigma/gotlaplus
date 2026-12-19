// Package moby4951 models a lock order deadlock in Docker's devicemapper driver.
//
//	Upstream: https://github.com/moby/moby/pull/4951
//	Kind:     deadlock (two locks taken in opposite orders)
//
// DeleteDevice took the global device set lock and then the lock of the
// device. While waiting for the kernel to remove the device it dropped the
// global lock, kept the device lock, and took the global lock again
// afterwards. A second operation on the same device could grab the global
// lock in that window and then block on the device lock, leaving each side
// holding what the other needed. The fix always takes the device lock before
// the global lock; device lookups got a separate lock so they need neither.
package moby4951

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is two concurrent DeleteDevice calls for the same device. With fixed
// true the device lock is taken before the global lock.
func Model(fixed bool) func() {
	return func() {
		global := tla.NewMutex("devices")
		device := tla.NewMutex("device")

		removeDeviceAndWait := func() {
			// The removal is retried with sleeps in between, and the
			// global lock is dropped for the sleep so that other
			// devices are not held up.
			global.Unlock()
			tla.Yield("sleep while the kernel removes the device")
			global.Lock()
		}

		deleteDevice := func() {
			if fixed {
				device.Lock()
				defer device.Unlock()
				global.Lock()
				defer global.Unlock()
			} else {
				global.Lock()
				defer global.Unlock()
				device.Lock()
				defer device.Unlock()
			}
			removeDeviceAndWait()
		}

		tla.GoNamed("rm1", deleteDevice)
		tla.GoNamed("rm2", deleteDevice)
	}
}
