// cockroach16167 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/16167
//
// The SQL executor guarded its system config with an RWMutex. Running a
// statement took the read lock and, further down the call chain,
// getDatabaseCache took it again. When a gossip update asked for the write
// lock between the two, the second read lock queued behind the writer and
// the writer waited for the first read lock.
//
// want: deadlock
package main

import (
	"sync"
)

type databaseCache struct {
	version int
}

type Executor struct {
	systemConfigMu sync.RWMutex
	databaseCache  *databaseCache
}

func (e *Executor) updateSystemConfig(version int) {
	e.systemConfigMu.Lock()
	defer e.systemConfigMu.Unlock()
	e.databaseCache = &databaseCache{version: version}
}

func (e *Executor) getDatabaseCache() *databaseCache {
	e.systemConfigMu.RLock()
	defer e.systemConfigMu.RUnlock()
	return e.databaseCache
}

func (e *Executor) execParsed() int {
	e.systemConfigMu.RLock()
	defer e.systemConfigMu.RUnlock()
	// ... down through Prepare and resetForBatch:
	return e.getDatabaseCache().version
}

func main() {
	e := &Executor{}
	e.databaseCache = &databaseCache{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.updateSystemConfig(1)
	}()
	e.execParsed()
	wg.Wait()
}
