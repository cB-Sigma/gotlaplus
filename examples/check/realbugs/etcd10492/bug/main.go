// etcd10492 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/10492
//
// The lessor's Renew held the lessor's mutex while it called the
// checkpointer callback. The checkpointer ends up in Lessor.Checkpoint, which
// takes the same mutex, so a renew of a lease with a remaining TTL blocked
// on itself.
//
// want: deadlock
package main

import "sync"

type LeaseID int

type Lease struct {
	ID           LeaseID
	remainingTTL int
	expiry       int
}

// Checkpointer persists the remaining TTL of a lease through consensus.
type Checkpointer func(id LeaseID, remainingTTL int)

type lessor struct {
	mu       sync.RWMutex
	leaseMap map[LeaseID]*Lease
	cp       Checkpointer
}

func (le *lessor) SetCheckpointer(cp Checkpointer) {
	le.mu.Lock()
	defer le.mu.Unlock()
	le.cp = cp
}

// Checkpoint is where the checkpointer's request ends up once it is applied.
func (le *lessor) Checkpoint(id LeaseID, remainingTTL int) {
	le.mu.Lock()
	defer le.mu.Unlock()
	if l, ok := le.leaseMap[id]; ok {
		l.remainingTTL = remainingTTL
	}
}

func (le *lessor) Renew(id LeaseID) {
	le.mu.Lock()
	defer le.mu.Unlock()

	l, ok := le.leaseMap[id]
	if !ok {
		return
	}
	// Clear the remaining TTL so the lease gets its full TTL again.
	if le.cp != nil && l.remainingTTL > 0 {
		le.cp(l.ID, 0)
	}
	l.expiry++
}

func main() {
	le := &lessor{leaseMap: map[LeaseID]*Lease{1: {ID: 1, remainingTTL: 5}}}
	le.SetCheckpointer(func(id LeaseID, remainingTTL int) {
		le.Checkpoint(id, remainingTTL)
	})
	le.Renew(1)
}
