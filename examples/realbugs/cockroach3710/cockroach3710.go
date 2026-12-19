// Package cockroach3710 models a read-lock deadlock fixed in CockroachDB's
// store.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/3710
//	Kind:     deadlock (a read lock taken twice with a writer in between)
//
// ForceRaftLogScanAndProcess held the store's read lock while it offered
// every replica to the raft log queue. Deciding whether to queue a replica
// calls back into the store's RaftStatus, which takes the same read lock
// again. If the raft processing loop asked for the write lock in between,
// the second read lock waited behind the writer and the writer waited for
// the first. The fix copies the replicas under the read lock and releases it
// before calling into the queue.
package cockroach3710

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one forced scan over a single replica against one pass of the
// raft loop. With fixed true the scan drops the store lock first.
func Model(fixed bool) func() {
	return func() {
		storeMu := tla.NewRWMutex("store.mu")
		queueMu := tla.NewMutex("raftLogQueue")

		maybeAdd := func() {
			queueMu.Lock()
			// shouldQueue -> getTruncatableIndexes -> store.RaftStatus
			storeMu.RLock()
			storeMu.RUnlock()
			queueMu.Unlock()
		}

		tla.GoNamed("forceRaftLogScan", func() {
			if fixed {
				storeMu.RLock()
				// copy the replicas
				storeMu.RUnlock()
				maybeAdd()
				return
			}
			storeMu.RLock()
			maybeAdd()
			storeMu.RUnlock()
		})

		tla.GoNamed("processRaft", func() {
			storeMu.Lock()
			storeMu.Unlock()
		})
	}
}
