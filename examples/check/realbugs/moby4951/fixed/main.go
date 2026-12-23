// moby4951 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/4951
//
// In the devicemapper driver, DeleteDevice took the global device set lock
// and then the lock of the device. While waiting for the kernel to remove
// the device it dropped the global lock, kept the device lock, and took the
// global lock again afterwards. A second operation on the same device could
// grab the global lock in that window and then block on the device lock,
// leaving each side holding what the other needed.
// The fix always takes the device lock before the global lock.
//
// want: ok
package main

import "sync"

type DevInfo struct {
	lock sync.Mutex
}

type DeviceSet struct {
	sync.Mutex
	Devices map[string]*DevInfo
}

// removeDeviceAndWait retries the removal with sleeps in between, and drops
// the global lock for the sleep so that other devices are not held up.
func (devices *DeviceSet) removeDeviceAndWait() {
	devices.Unlock()
	// time.Sleep(10 * time.Millisecond)
	devices.Lock()
}

func (devices *DeviceSet) DeleteDevice(hash string) {
	//B
	info := devices.Devices[hash]
	info.lock.Lock()
	defer info.lock.Unlock()

	devices.Lock()
	defer devices.Unlock()

	devices.removeDeviceAndWait()
}

func main() {
	devices := &DeviceSet{Devices: map[string]*DevInfo{"base": {}}}

	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			devices.DeleteDevice("base")
		}()
	}
	wg.Wait()
}
