// cockroach7504 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/7504
//
// Looking a table lease up by name locks the name cache and then the lease.
// Releasing a lease locked the lease and, still holding it, removed the
// lease from the name cache, which locks the cache. The two paths could
// each hold one lock and wait for the other.
// The fix settles on one order, name cache before lease: release updates the
// lease under its own mutex, lets go of it, and only then removes the lease
// from the cache.
//
// want: ok
package main

import "sync"

type LeaseState struct {
	mu       sync.Mutex
	name     string
	refcount int
	released bool
}

type tableNameCache struct {
	mu     sync.Mutex
	tables map[string]*LeaseState
}

type tableState struct {
	mu         sync.Mutex
	tableNames *tableNameCache
}

// get returns the lease for a table name, with one more reference.
func (c *tableNameCache) get(name string) *LeaseState {
	c.mu.Lock()
	defer c.mu.Unlock()
	lease, ok := c.tables[name]
	if !ok {
		return nil
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.released {
		return nil
	}
	lease.refcount++
	return lease
}

func (c *tableNameCache) remove(lease *LeaseState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tables, lease.name)
}

func (t *tableState) release(lease *LeaseState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	lease.mu.Lock()
	lease.refcount--
	unused := lease.refcount == 0
	if unused {
		lease.released = true
	}
	lease.mu.Unlock()
	if unused {
		t.tableNames.remove(lease)
	}
}

func main() {
	lease := &LeaseState{name: "t", refcount: 1}
	cache := &tableNameCache{tables: map[string]*LeaseState{"t": lease}}
	t := &tableState{tableNames: cache}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // AcquireByName
		defer wg.Done()
		cache.get("t")
	}()
	go func() { // Release
		defer wg.Done()
		t.release(lease)
	}()
	wg.Wait()
}
