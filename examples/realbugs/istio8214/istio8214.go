// Package istio8214 models a data race fixed in Istio's LRU cache.
//
//	Upstream: https://github.com/istio/istio/pull/8214
//	Kind:     data race
//
// The cache bumped its Writes statistic with an atomic add after it had
// released the cache lock, while Stats returned a plain copy of the whole
// statistics struct without any lock. Mixer's Check path does a Set and
// then records the stats, so two concurrent requests had one of them
// copying the struct while the other was adding to it. The fix moves the
// add inside the cache lock and makes Stats take the read lock.
package istio8214

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is two concurrent Check requests on one cache. With fixed true the
// statistics are only touched under the cache lock.
func Model(fixed bool) func() {
	return func() {
		stats := race.New("lruCache.stats")
		cache := tla.NewRWMutex("lruCache lock")
		// Atomic adds do not race with each other, only with the plain
		// read in Stats. This lock stands for that: it keeps two adds
		// apart and nothing else takes it.
		atomics := tla.NewMutex("atomic add")

		addWrite := func() {
			atomics.Lock()
			stats.Write()
			atomics.Unlock()
		}
		set := func() {
			cache.Lock()
			// The entry is stored here.
			if fixed {
				addWrite()
				cache.Unlock()
			} else {
				cache.Unlock()
				addWrite()
			}
		}
		readStats := func() {
			if fixed {
				cache.RLock()
				defer cache.RUnlock()
			}
			stats.Read()
		}

		var requests tla.WaitGroup
		for i := 0; i < 2; i++ {
			requests.Go(func() {
				set()
				readStats()
			})
		}
		requests.Wait()
	}
}
