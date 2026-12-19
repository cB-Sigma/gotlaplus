// Package cockroach584 models a missing unlock fixed in CockroachDB's
// gossip.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/584
//	Kind:     deadlock (a mutex left locked on the way out of a loop)
//
// The gossip bootstrap and manage loops lock the gossip mutex on every
// iteration and leave the loop when they find the instance closed. That
// exit path did not unlock the mutex, so whichever loop noticed the
// shutdown first left the other one blocked on the lock. The fix adds the
// unlock before the break.
package cockroach584

import "github.com/cB-Sigma/gotlaplus/tla"

const iterations = 2

// Model runs both loops for a couple of iterations while the gossip
// instance is closed. With fixed true the loops unlock before leaving.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("gossip.mu")
		closed := tla.NewVar("gossip.closed", false)

		loop := func() {
			for i := 0; i < iterations; i++ {
				mu.Lock()
				if closed.Load() {
					if fixed {
						mu.Unlock()
					}
					break
				}
				mu.Unlock()
			}
		}
		tla.GoNamed("bootstrap", loop)
		tla.GoNamed("manage", loop)

		// Close.
		mu.Lock()
		closed.Store(true)
		mu.Unlock()
	}
}
