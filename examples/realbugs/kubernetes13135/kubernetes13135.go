// Package kubernetes13135 models a lock-order deadlock in the API server's
// storage Cacher.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/13135
//	Kind:     deadlock (two locks taken in opposite orders)
//
// To keep readers out while the cache was being filled, startCaching took the
// Cacher lock and left it for the WatchCache's onReplace hook to release.
// That hook runs with the WatchCache lock held, so one path took Cacher then
// WatchCache. Events go the other way: WatchCache.Add holds its own lock and
// calls back into Cacher.processEvent, which takes the Cacher lock. When the
// reflector restarted while an event was being delivered, each side held the
// lock the other needed. The fix gates readers with a separate "usable" lock
// and has startCaching take the Cacher lock only briefly, never while calling
// into the WatchCache.
package kubernetes13135

import "github.com/cB-Sigma/gotlaplus/tla"

// Model starts a Cacher whose reflector lists twice (the second time stands
// for a restart after a watch error) while one event is delivered. With fixed
// true the usable lock from the upstream patch is used.
func Model(fixed bool) func() {
	return func() {
		const listRounds = 2

		cacherLock := tla.NewRWMutex("cacher")
		watchCacheLock := tla.NewRWMutex("watchCache")
		usable := tla.NewRWMutex("usable")
		initialized := tla.NewWaitGroup("initialized")
		initOnce := tla.NewOnce("initOnce")

		// Hook the WatchCache calls, under its own lock, once a list has
		// replaced its contents.
		onReplace := func() {
			if fixed {
				usable.Unlock()
				return
			}
			initOnce.Do(initialized.Done)
			cacherLock.Unlock()
		}

		// Hook the WatchCache calls, under its own lock, for every event.
		processEvent := func() {
			cacherLock.Lock()
			cacherLock.Unlock()
		}

		// What the reflector's ListAndWatch does to the store.
		replace := func() {
			watchCacheLock.Lock()
			onReplace()
			watchCacheLock.Unlock()
		}

		startCaching := func() {
			if fixed {
				cacherLock.Lock() // terminate all watchers
				cacherLock.Unlock()
				replace()
				// The watch has ended: block readers again until the
				// next list completes.
				usable.Lock()
				return
			}
			cacherLock.Lock() // released by onReplace
			replace()
		}

		// NewCacher.
		if fixed {
			usable.Lock()
		} else {
			initialized.Add(1)
		}
		tla.GoNamed("reflector", func() {
			for i := 0; i < listRounds; i++ {
				startCaching()
			}
		})
		if !fixed {
			initialized.Wait()
		}

		// An object changes in etcd and the event reaches the WatchCache.
		tla.GoNamed("event", func() {
			watchCacheLock.Lock()
			processEvent()
			watchCacheLock.Unlock()
		})
	}
}
