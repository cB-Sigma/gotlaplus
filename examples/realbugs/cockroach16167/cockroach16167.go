// Package cockroach16167 models a read-lock deadlock fixed in CockroachDB's
// SQL executor.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/16167
//	Kind:     deadlock (a read lock taken twice with a writer in between)
//
// The executor guarded its system config with an RWMutex and used the read
// side of the same lock for a condition variable. Running a statement took
// that read lock and, further down the call chain, getDatabaseCache took it
// again. When a gossip update asked for the write lock between the two, the
// second read lock queued behind the writer and the writer waited for the
// first read lock. The fix makes the lock a plain mutex and keeps the
// database cache in an atomic value, so reading it takes no lock.
package cockroach16167

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one statement against one system config update. With fixed
// true the cache is read atomically under a plain mutex.
func Model(fixed bool) func() {
	return func() {
		databaseCache := tla.NewVar("databaseCache", 0)

		if !fixed {
			configMu := tla.NewRWMutex("systemConfigMu")
			tla.GoNamed("updateSystemConfig", func() {
				configMu.Lock()
				databaseCache.Store(1)
				configMu.Unlock()
			})
			// execParsed locks the condition variable's locker, which is
			// the read side of systemConfigMu.
			configMu.RLock()
			// ... down to Prepare, resetForBatch and getDatabaseCache:
			configMu.RLock()
			databaseCache.Load()
			configMu.RUnlock()
			configMu.RUnlock()
			return
		}

		configMu := tla.NewMutex("systemConfigMu")
		tla.GoNamed("updateSystemConfig", func() {
			configMu.Lock()
			databaseCache.Store(1)
			configMu.Unlock()
		})
		configMu.Lock()
		databaseCache.Load()
		configMu.Unlock()
	}
}
