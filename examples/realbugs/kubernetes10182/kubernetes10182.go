// Package kubernetes10182 models a deadlock in the kubelet status manager.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/10182
//	Kind:     deadlock (a channel send made while holding a lock)
//
// SetPodStatus sent each new status to the sync loop over an unbuffered
// channel while still holding the status lock. When the sync loop failed to
// write a status to the API server it called DeletePodStatus, which takes the
// same lock. If a second pod worker had taken the lock in the meantime and
// was waiting to send, the two waited on each other. The fix runs the delete
// in its own goroutine so the sync loop goes straight back to receiving.
package kubernetes10182

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is two pod workers reporting a status and a sync loop that handles
// both reports. With fixed true the cache entry is deleted asynchronously.
func Model(fixed bool) func() {
	return func() {
		const workers = 2

		podStatusesLock := tla.NewRWMutex("podStatusesLock")
		podStatusChannel := tla.NewChan[int]("podStatusChannel", 0)

		deletePodStatus := func() {
			podStatusesLock.Lock()
			podStatusesLock.Unlock()
		}

		setPodStatus := func(status int) {
			podStatusesLock.Lock()
			podStatusChannel.Send(status)
			podStatusesLock.Unlock()
		}

		tla.GoNamed("syncLoop", func() {
			for i := 0; i < workers; i++ {
				podStatusChannel.Recv()
				// Writing the status to the API server can fail; that is
				// outside our control.
				if updateFailed := tla.Choose(false, true); !updateFailed {
					continue
				}
				// Forget the cached status so the next report is retried.
				if fixed {
					tla.GoNamed("delete", deletePodStatus)
				} else {
					deletePodStatus()
				}
			}
		})

		for w := 0; w < workers; w++ {
			tla.GoNamed("podWorker", func() { setPodStatus(w) })
		}
	}
}
