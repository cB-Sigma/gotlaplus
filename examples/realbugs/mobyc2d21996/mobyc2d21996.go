// Package mobyc2d21996 models a data race in Docker's volume store.
//
//	Upstream: https://github.com/moby/moby/commit/2d21996eec8d3e6100f19fa0d0fa7adad25285ca
//	Kind:     data race (a map is read without the lock that guards its writers)
//
// The volume store kept its volumes in a map guarded by a mutex. Increment
// and Decrement took the mutex, but Count and List read the map without it,
// so a lookup could run while another goroutine was inserting. The fix takes
// the mutex in Count and List as well.
package mobyc2d21996

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs one Increment against one Count.
func Model(fixed bool) func() {
	return func() {
		vols := race.New("volumeStore.vols")
		mu := tla.NewMutex("volumeStore.mu")

		var wg tla.WaitGroup
		wg.Go(func() { // Increment
			mu.Lock()
			vols.Write()
			mu.Unlock()
		})
		wg.Go(func() { // Count
			if fixed {
				mu.Lock()
				defer mu.Unlock()
			}
			vols.Read()
		})
		wg.Wait()
	}
}
