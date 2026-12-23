// etcdc3edd363 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/3edd36315d1f57c76deed13b5aacfa6403ff4dc0
//
// Every change to users, roles or permissions bumped authStore.revision with
// a plain increment on the goroutine applying the change. Request goroutines
// read the same field to reject requests that carry an older revision. The
// field had no synchronisation, so a permission check could read it in the
// middle of an increment. The fix makes every access an atomic load or add.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

type authStore struct {
	revision int64
}

func (as *authStore) commitRevision() {
	atomic.AddInt64(&as.revision, 1)
}

func (as *authStore) isOpPermitted(revision int64) bool {
	return revision >= atomic.LoadInt64(&as.revision)
}

func main() {
	as := &authStore{revision: 1}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// An auth change is applied.
		as.commitRevision()
	}()
	go func() {
		defer wg.Done()
		// A request stamped with revision 1 is checked.
		as.isOpPermitted(1)
	}()
	wg.Wait()
}
