// moby17176 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/17176
//
// In the devicemapper driver, cleanupDeletedDevices took the device set lock
// and returned straight away when there were no deleted devices, without
// dropping the lock. With deferred deletion enabled, the next operation that
// needed the lock hung for ever. The fix unlocks before the early return.
//
// want: ok
package main

import (
	"math/rand"
	"sync"
)

type DeviceSet struct {
	sync.Mutex
	nrDeletedDevices int
}

func (devices *DeviceSet) cleanupDeletedDevices() {
	devices.Lock()

	// If there are no deleted devices, there is nothing to do.
	if devices.nrDeletedDevices == 0 {
		devices.Unlock()
		return
	}

	// Collect the deleted devices, then delete them without holding the
	// lock.
	devices.Unlock()
}

func (devices *DeviceSet) AddDevice() {
	devices.Lock()
	defer devices.Unlock()
}

func main() {
	devices := &DeviceSet{}
	// How many devices are waiting for deferred deletion varies.
	if rand.Intn(2) == 0 {
		devices.nrDeletedDevices = 1
	}

	devices.cleanupDeletedDevices()

	acquired := make(chan bool)
	go func() {
		devices.AddDevice()
		acquired <- true
	}()
	<-acquired
}
