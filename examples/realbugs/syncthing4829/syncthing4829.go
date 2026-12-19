// Package syncthing4829 models a self-deadlock in Syncthing's NAT mapping
// code.
//
//	Upstream: https://github.com/syncthing/syncthing/pull/4829
//	Kind:     deadlock (a read lock requested while holding the write lock)
//
// clearAddresses write-locked the mapping, collected the addresses it had
// removed and called notify to tell subscribers. notify read-locks the same
// mutex, which can never succeed while the caller holds the write lock, so
// removing a mapping that had any external address hung. The fix unlocks the
// mapping before calling notify.
package syncthing4829

import "github.com/cB-Sigma/gotlaplus/tla"

// Model removes a mapping that has one external address. With fixed true the
// mapping is unlocked before subscribers are notified.
func Model(fixed bool) func() {
	return func() {
		serviceMut := tla.NewRWMutex("service.mut")
		mappingMut := tla.NewRWMutex("mapping.mut")
		extAddresses := []string{"192.168.0.1:1024"}

		notify := func() {
			mappingMut.RLock()
			mappingMut.RUnlock()
		}

		clearAddresses := func() {
			mappingMut.Lock()
			removed := extAddresses
			extAddresses = nil
			if fixed {
				mappingMut.Unlock()
				if len(removed) > 0 {
					notify()
				}
				return
			}
			if len(removed) > 0 {
				notify()
			}
			mappingMut.Unlock()
		}

		// RemoveMapping.
		serviceMut.Lock()
		clearAddresses()
		serviceMut.Unlock()
	}
}
