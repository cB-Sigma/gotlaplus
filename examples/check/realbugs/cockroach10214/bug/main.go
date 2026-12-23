// cockroach10214 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/10214
//
// The store sent its queued heartbeats while holding coalescedMu, and when a
// send failed it reported the peer as unreachable, which takes the replica's
// raftMu. A raft tick takes raftMu first and then coalescedMu to queue a
// heartbeat, so the two could block each other.
//
// want: deadlock
package main

import "sync"

type Store struct {
	coalescedMu struct {
		sync.Mutex
		heartbeats int
	}
}

type Replica struct {
	store  *Store
	raftMu sync.Mutex
	mu     sync.Mutex
}

func (r *Replica) reportUnreachable() {
	r.raftMu.Lock()
	r.raftMu.Unlock()
}

func (s *Store) sendQueuedHeartbeats(r *Replica) {
	s.coalescedMu.Lock()
	beats := s.coalescedMu.heartbeats
	for i := 0; i < beats; i++ {
		// The send fails, so the peer is reported unreachable.
		r.reportUnreachable()
	}
	s.coalescedMu.heartbeats = 0
	s.coalescedMu.Unlock()
}

func (r *Replica) tick() {
	r.raftMu.Lock()
	defer r.raftMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	// The replica is not quiescent, so it queues a heartbeat.
	r.store.coalescedMu.Lock()
	r.store.coalescedMu.heartbeats++
	r.store.coalescedMu.Unlock()
}

func main() {
	s := &Store{}
	s.coalescedMu.heartbeats = 1
	r := &Replica{store: s}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.sendQueuedHeartbeats(r)
	}()
	go func() {
		defer wg.Done()
		r.tick()
	}()
	wg.Wait()
}
