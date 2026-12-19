// Package istio8144 models a data race fixed in Istio's TTL cache test.
//
//	Upstream: https://github.com/istio/istio/pull/8144
//	Kind:     data race
//
// The cache runs an evicter goroutine that calls a user callback for every
// expired entry. The test's callback counted its calls in a plain int with
// callbacks++, and the test goroutine read that int to check the count
// while the evicter could still be running. The fix makes the counter
// atomic on both sides.
package istio8144

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the eviction callback test. With fixed true the counter is
// atomic, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		entries := tla.NewVar("cache entries", 0)
		stop := tla.NewChan[struct{}]("stop evicter", 0)

		// In the fixed version the counter is a single atomic variable,
		// so there is no plain memory left to race on.
		var plain *race.Memory
		atomicCount := tla.NewVar("callbacks", 0)
		if !fixed {
			plain = race.New("callbackRecorder.callbacks")
		}
		callback := func() {
			if fixed {
				atomicCount.Update(func(n int) int { return n + 1 })
				return
			}
			// callbacks++
			plain.Read()
			plain.Write()
		}
		readCount := func() {
			if fixed {
				atomicCount.Load()
				return
			}
			plain.Read()
		}

		tla.GoNamed("evicter", func() {
			// Two ticks of the eviction timer, unless the cache is
			// stopped first.
			running := true
			for tick := 0; tick < 2 && running; tick++ {
				if entries.Load() > 0 {
					// The entry has expired: drop it and tell the user.
					entries.Store(0)
					callback()
				}
				tla.Select(
					stop.OnRecv(func(struct{}, bool) { running = false }),
					tla.Default(func() {}),
				)
			}
		})

		// The test adds an entry, lets it expire and checks the count.
		entries.Store(1)
		readCount()
		stop.Close()
	}
}
