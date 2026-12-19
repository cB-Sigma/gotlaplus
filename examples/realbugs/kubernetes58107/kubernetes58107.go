// Package kubernetes58107 models a deadlock in the resource quota
// controller's worker pool.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/58107
//	Kind:     deadlock (a read lock held while waiting for work)
//
// Each worker took the read side of workerLock and then blocked in
// queue.Get until an item arrived, so an idle worker kept its read lock for
// as long as its queue stayed empty. Sync takes the write side to pause the
// workers, which meant it could not proceed until every idle worker had been
// given something to do. Worse, a pending writer keeps new readers out, so
// the workers on the other queue stopped too, with work waiting for them. The
// fix takes the read lock only after an item has been popped.
package kubernetes58107

import "github.com/cB-Sigma/gotlaplus/tla"

// Model has one worker on an empty queue, one worker on a queue with an item
// in it, and a controller that runs Sync once and then shuts the queues down.
// The work queues are channels: Get is a receive and ShutDown is a close.
// With fixed true the workers lock after Get instead of before.
func Model(fixed bool) func() {
	return func() {
		workerLock := tla.NewRWMutex("workerLock")
		queue := tla.NewChan[string]("queue", 1)
		missingUsageQueue := tla.NewChan[string]("missingUsageQueue", 1)

		worker := func(q *tla.Chan[string]) func() {
			return func() {
				for {
					if !fixed {
						workerLock.RLock()
					}
					_, ok := q.Recv() // blocks while the queue is empty
					if !ok {
						if !fixed {
							workerLock.RUnlock()
						}
						return
					}
					if fixed {
						workerLock.RLock()
					}
					tla.Yield("sync the quota")
					workerLock.RUnlock()
				}
			}
		}

		missingUsageQueue.Send("quota")
		tla.GoNamed("worker", worker(queue))
		tla.GoNamed("missingUsageWorker", worker(missingUsageQueue))

		// Sync: pause the workers while the monitors are resynced.
		workerLock.Lock()
		workerLock.Unlock()

		// The controller stops. Nothing was ever added to the first queue.
		queue.Close()
		missingUsageQueue.Close()
	}
}
