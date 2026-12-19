// Package kubernetes81148 models a data race fixed in a Kubernetes scheduler
// test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/81148
//	Kind:     data race (object modified after it was published)
//
// A test added a pod to the queue's unschedulable map under the queue lock
// and then reached into the map and back-dated the entry's Timestamp without
// the lock. The queue's periodic flushUnschedulableQLeftover goroutine walks
// that map under the lock and reads every Timestamp, so it could read the
// field while the test was writing it. The fix builds the PodInfo and sets
// its Timestamp first, and only then adds it to the queue.
package kubernetes81148

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the test with one run of the periodic flush. With fixed true the
// timestamp is set before the pod is added, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewRWMutex("queue lock")
		inUnschedulableQ := tla.NewVar("pod in unschedulableQ", false)
		timestamp := race.New("podInfo.Timestamp")

		tla.GoNamed("flushUnschedulableQLeftover", func() {
			lock.Lock()
			defer lock.Unlock()
			if inUnschedulableQ.Load() {
				timestamp.Read() // how long has the pod been waiting?
			}
		})

		addOrUpdateUnschedulablePod := func() {
			lock.Lock()
			inUnschedulableQ.Store(true)
			lock.Unlock()
		}

		if fixed {
			timestamp.Write()
			addOrUpdateUnschedulablePod()
		} else {
			addOrUpdateUnschedulablePod()
			timestamp.Write()
		}
	}
}
