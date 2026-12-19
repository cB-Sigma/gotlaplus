// Package mobyc46b1194 models an atomicity violation in Docker's signal trap.
//
//	Upstream: https://github.com/moby/moby/commit/46b1194d996f6535e657bcb88428303305d3fe68
//	Kind:     atomicity violation (an atomic add followed by a separate atomic load)
//
// Every interrupt was handled in its own goroutine, which incremented a
// counter and then loaded it again to see whether this was the first
// interrupt. With two interrupts close together both increments could land
// before either load, so both handlers read 2 and the cleanup never ran. The
// fix uses the value returned by the increment itself.
package mobyc46b1194

import "github.com/cB-Sigma/gotlaplus/tla"

// Model delivers two interrupts.
func Model(fixed bool) func() {
	return func() {
		interruptCount := tla.NewVar("interruptCount", uint32(0))
		cleanups := tla.NewVar("cleanups", 0)
		add := func(v uint32) uint32 { return v + 1 }

		handle := func() {
			if interruptCount.Load() >= 3 {
				return
			}
			var count uint32
			if fixed {
				count = interruptCount.Update(add)
			} else {
				interruptCount.Update(add)
				count = interruptCount.Load()
			}
			if count == 1 {
				cleanups.Update(func(n int) int { return n + 1 })
			}
		}

		var wg tla.WaitGroup
		wg.Go(handle)
		wg.Go(handle)
		wg.Wait()
		tla.Assert(cleanups.Load() == 1, "two interrupts ran the cleanup %d times", cleanups.Load())
	}
}
