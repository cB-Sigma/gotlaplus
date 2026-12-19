// Package mobycce9e9ff models data races in the Docker daemon's shutdown
// signal handling.
//
//	Upstream: https://github.com/moby/moby/commit/ce9e9ff4a101eec5632704003fae772e8762eb15
//	Kind:     data race (handler goroutines share a counter and the loop variable)
//
// The daemon started a new goroutine for every signal it received. Those
// goroutines all incremented and tested a plain interruptCount variable, and
// they read the loop variable sig, which the receiving loop overwrites with
// the next signal. The fix uses atomic operations on the counter and passes
// sig to the goroutine as an argument.
package mobycce9e9ff

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model receives two signals.
func Model(fixed bool) func() {
	return func() {
		sig := race.New("sig")
		var plainCount *race.Memory
		if !fixed {
			plainCount = race.New("interruptCount")
		}
		atomicCount := tla.NewVar("atomic interruptCount", uint32(0))

		for range 2 {
			sig.Write() // the loop receives the next signal
			if fixed {
				sig.Read() // passed as an argument
			}
			tla.GoNamed("handler", func() {
				if fixed {
					if atomicCount.Load() < 3 {
						atomicCount.Update(func(v uint32) uint32 { return v + 1 })
						atomicCount.Load()
					}
					return
				}
				sig.Read()
				plainCount.Read()  // interruptCount < 3
				plainCount.Write() // interruptCount++
				plainCount.Read()  // interruptCount == 1
			})
		}
	}
}
