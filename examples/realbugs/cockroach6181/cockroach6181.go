// Package cockroach6181 models a read-lock deadlock fixed in CockroachDB's
// range descriptor cache.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/6181
//	Kind:     deadlock (a read lock taken twice with a writer in between)
//
// LookupRangeDescriptor logged the cache while holding its read lock, and
// formatting the cache calls String, which takes the read lock again.
// Another lookup that had finished reading and was waiting for the write
// lock could get in between, and then the nested read lock waited for the
// writer while the writer waited for the outer read lock. The fix logs with
// stringLocked, which assumes the lock is already held.
package cockroach6181

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs two concurrent lookups. With fixed true the log line does not
// lock again.
func Model(fixed bool) func() {
	return func() {
		cacheMu := tla.NewRWMutex("rangeCacheMu")
		lookups := tla.NewWaitGroup("lookups")

		for i := 0; i < 2; i++ {
			lookups.Go(func() {
				cacheMu.RLock()
				if !fixed {
					// The log statement formats the cache with String.
					cacheMu.RLock()
					cacheMu.RUnlock()
				}
				cacheMu.RUnlock()

				// Cache miss: take the write lock to do the lookup.
				cacheMu.Lock()
				cacheMu.Unlock()
			})
		}
		lookups.Wait()
	}
}
