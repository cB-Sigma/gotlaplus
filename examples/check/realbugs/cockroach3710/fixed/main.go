// cockroach3710 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/3710
//
// ForceRaftLogScanAndProcess held the store's read lock while it offered
// every replica to the raft log queue. Deciding whether to queue a replica
// calls back into the store's RaftStatus, which takes the same read lock
// again. If the raft processing loop asked for the write lock in between,
// the second read lock waited behind the writer and the writer waited for
// the first.
// The fix copies the replicas under the read lock and releases it before
// calling into the queue.
//
// want: ok
package main

import "sync"

type Store struct {
	mu           sync.RWMutex
	replicas     []int
	raftLogQueue *raftLogQueue
}

type raftLogQueue struct {
	sync.Mutex
	store *Store
	queue []int
}

func (s *Store) RaftStatus(rangeID int) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return rangeID
}

func (q *raftLogQueue) MaybeAdd(rangeID int) {
	q.Lock()
	defer q.Unlock()
	// shouldQueue -> getTruncatableIndexes -> store.RaftStatus
	if q.store.RaftStatus(rangeID) > 0 {
		q.queue = append(q.queue, rangeID)
	}
}

func (s *Store) ForceRaftLogScanAndProcess() {
	s.mu.RLock()
	replicas := make([]int, len(s.replicas))
	copy(replicas, s.replicas)
	s.mu.RUnlock()
	for _, r := range replicas {
		s.raftLogQueue.MaybeAdd(r)
	}
}

func (s *Store) processRaft() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replicas = append(s.replicas, 2)
}

func main() {
	s := &Store{replicas: []int{1}}
	s.raftLogQueue = &raftLogQueue{store: s}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.ForceRaftLogScanAndProcess()
	}()
	go func() {
		defer wg.Done()
		s.processRaft()
	}()
	wg.Wait()
}
