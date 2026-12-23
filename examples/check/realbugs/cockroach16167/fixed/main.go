// cockroach16167 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/16167
//
// The SQL executor guarded its system config with an RWMutex. Running a
// statement took the read lock and, further down the call chain,
// getDatabaseCache took it again. When a gossip update asked for the write
// lock between the two, the second read lock queued behind the writer and
// the writer waited for the first read lock.
// The fix makes the lock a plain mutex and keeps the database cache in an
// atomic value, so reading it takes no lock.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

type databaseCache struct {
	version int
}

type Executor struct {
	systemConfigMu sync.Mutex
	databaseCache  atomic.Value
}

func (e *Executor) updateSystemConfig(version int) {
	e.systemConfigMu.Lock()
	defer e.systemConfigMu.Unlock()
	e.databaseCache.Store(&databaseCache{version: version})
}

func (e *Executor) getDatabaseCache() *databaseCache {
	return e.databaseCache.Load().(*databaseCache)
}

func (e *Executor) execParsed() int {
	e.systemConfigMu.Lock()
	defer e.systemConfigMu.Unlock()
	// ... down through Prepare and resetForBatch:
	return e.getDatabaseCache().version
}

func main() {
	e := &Executor{}
	e.databaseCache.Store(&databaseCache{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.updateSystemConfig(1)
	}()
	e.execParsed()
	wg.Wait()
}
