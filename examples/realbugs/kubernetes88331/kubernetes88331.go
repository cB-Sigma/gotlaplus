// Package kubernetes88331 models a data race fixed in Kubernetes scheduler
// tests.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/88331
//	Kind:     data race (test reads queue internals without the queue lock)
//
// A running scheduling queue has a background goroutine that pops pods out
// of podBackoffQ once their backoff is over, holding the queue lock. Several
// tests started such a queue and then inspected its heaps directly (Len, Get)
// without the lock, so a read could overlap a pop. The fix takes the queue's
// read lock around every such inspection in the tests.
package kubernetes88331

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is a test looking at the backoff heap during one run of the periodic
// flush. With fixed true the test holds the read lock.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewRWMutex("queue lock")
		podBackoffQ := race.New("podBackoffQ")

		tla.GoNamed("flushBackoffQCompleted", func() {
			lock.Lock()
			defer lock.Unlock()
			podBackoffQ.Write() // pop a pod whose backoff is over
		})

		if fixed {
			lock.RLock()
			defer lock.RUnlock()
		}
		podBackoffQ.Read() // q.podBackoffQ.Len()
	}
}
