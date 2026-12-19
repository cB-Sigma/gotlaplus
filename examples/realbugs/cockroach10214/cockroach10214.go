// Package cockroach10214 models a lock-order deadlock fixed in CockroachDB.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/10214
//	Kind:     deadlock (two mutexes taken in opposite orders)
//
// The store sent its queued heartbeats while holding coalescedMu, and when a
// send failed it reported the peer as unreachable, which takes the replica's
// raftMu. A raft tick takes raftMu first and then coalescedMu to queue a
// heartbeat, so the two could block each other. The fix holds coalescedMu
// only long enough to take the queued heartbeats, and records unreachable
// peers in a small set with its own mutex that the next tick drains.
package cockroach10214

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one heartbeat flush against one raft tick on the same replica.
// With fixed true the flush follows the upstream patch.
func Model(fixed bool) func() {
	return func() {
		coalescedMu := tla.NewMutex("store.coalescedMu")
		raftMu := tla.NewMutex("replica.raftMu")
		replicaMu := tla.NewMutex("replica.mu")
		unreachablesMu := tla.NewMutex("replica.unreachablesMu")
		queued := tla.NewVar("queuedHeartbeats", 1)
		unreachable := tla.NewVar("unreachableRemotes", 0)

		tla.GoNamed("sendQueuedHeartbeats", func() {
			if !fixed {
				coalescedMu.Lock()
				beats := queued.Load()
				for i := 0; i < beats; i++ {
					// The send fails, so the peer is reported unreachable.
					raftMu.Lock()
					raftMu.Unlock()
				}
				queued.Store(0)
				coalescedMu.Unlock()
				return
			}
			coalescedMu.Lock()
			beats := queued.Load()
			queued.Store(0)
			coalescedMu.Unlock()
			for i := 0; i < beats; i++ {
				// The send fails; only note it for the next tick.
				unreachablesMu.Lock()
				unreachable.Update(func(n int) int { return n + 1 })
				unreachablesMu.Unlock()
			}
		})

		tla.GoNamed("tick", func() {
			raftMu.Lock()
			if fixed {
				unreachablesMu.Lock()
				unreachable.Store(0)
				unreachablesMu.Unlock()
			}
			replicaMu.Lock()
			// The replica is not quiescent, so it queues a heartbeat.
			coalescedMu.Lock()
			queued.Update(func(n int) int { return n + 1 })
			coalescedMu.Unlock()
			replicaMu.Unlock()
			raftMu.Unlock()
		})
	}
}
