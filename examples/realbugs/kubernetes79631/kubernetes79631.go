// Package kubernetes79631 models a data race fixed in a Kubernetes scheduler
// test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/79631
//	Kind:     data race (test reads a heap that a background flush pops from)
//
// A scheduling queue starts a goroutine that periodically moves pods whose
// backoff has expired out of podBackoffQ, holding the queue lock. A test
// put pods into the backoff queue and then looked them up in podBackoffQ
// directly, without the lock. With the real clock a backoff could expire
// during the test, and the flush then popped from the heap while the test
// was reading it. The fix builds the queue with a fake clock that never
// advances, so the flush only ever peeks at the heap.
package kubernetes79631

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the test with one run of the periodic flush. With fixed true the
// queue uses a fake clock, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewRWMutex("queue lock")
		podBackoffQ := race.New("podBackoffQ")

		tla.GoNamed("flushBackoffQCompleted", func() {
			lock.Lock()
			defer lock.Unlock()

			podBackoffQ.Read() // peek at the pod with the earliest backoff

			// On the real clock the backoff may or may not be over by
			// now. The fake clock stands still, so it never is.
			backoffOver := !fixed && tla.Choose(false, true)
			if backoffOver {
				podBackoffQ.Write() // pop it
			}
		})

		// AddUnschedulableIfNotPresent puts the pod into the backoff queue.
		lock.Lock()
		podBackoffQ.Write()
		lock.Unlock()

		// The test then checks the heap directly.
		podBackoffQ.Read()
	}
}
