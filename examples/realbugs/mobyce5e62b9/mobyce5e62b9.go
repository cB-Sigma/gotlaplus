// Package mobyce5e62b9 models a data race in Docker's exec command store.
//
//	Upstream: https://github.com/moby/moby/commit/e5e62b96ce0d4eb3934a386b07203830f55e07ce
//	Kind:     data race (a locked map is handed out and iterated without the lock)
//
// The store guards its map of exec commands with a read-write mutex, but
// Commands returned the map itself. The daemon's garbage collection goroutine
// ranged over that map with no lock held while requests kept adding commands
// under the lock. The fix makes Commands return a copy taken under the read
// lock.
package mobyce5e62b9

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs one garbage collection pass against one Add.
func Model(fixed bool) func() {
	return func() {
		commands := race.New("Store.commands")
		mu := tla.NewRWMutex("Store")

		var wg tla.WaitGroup
		wg.Go(func() { // Add
			mu.Lock()
			commands.Write()
			mu.Unlock()
		})
		wg.Go(func() { // execCommandGC
			if fixed {
				// Commands copies the map; the loop then ranges over
				// the copy.
				mu.RLock()
				commands.Read()
				mu.RUnlock()
				return
			}
			commands.Read()
		})
		wg.Wait()
	}
}
