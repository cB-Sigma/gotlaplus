// Package kubernetesc9a2089a models a deadlock in the kubelet status manager
// when the status of a deleted pod is synced.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/9a2089adc8b60e9a33ca59cdc931e21d956f1ff8
//	Kind:     deadlock (a channel send made while holding a lock)
//
// SetPodStatus sent each new status to the sync loop on a buffered channel
// while holding the status lock. The sync loop, after writing the status of a
// terminated pod to the API server and deleting the pod there, called
// DeletePodStatus, which takes the same lock. Once the channel was full, a
// pod worker sat on its send with the lock held and the sync loop, the only
// receiver, waited for that lock. The fix makes the send non-blocking and
// leaves a dropped update to the periodic sync.
package kubernetesc9a2089a

import "github.com/cB-Sigma/gotlaplus/tla"

// Model has one pod worker report three statuses through a channel with room
// for one, and a sync loop that removes the pod from the cache after each
// update. With fixed true SetPodStatus never blocks on the channel.
func Model(fixed bool) func() {
	return func() {
		podStatusesLock := tla.NewMutex("podStatusesLock")
		// Upstream buffers 1000 requests; one is enough to show the problem.
		podStatusChannel := tla.NewChan[int]("podStatusChannel", 1)
		shutdown := tla.NewChan[struct{}]("shutdown", 0)

		setPodStatus := func(status int) {
			podStatusesLock.Lock()
			// record the status in the cache, then tell the sync loop
			if fixed {
				tla.Select(
					podStatusChannel.OnSend(status, func() {}),
					tla.Default(func() {}),
				)
			} else {
				podStatusChannel.Send(status)
			}
			podStatusesLock.Unlock()
		}

		tla.GoNamed("pod worker", func() {
			for status := 1; status <= 3; status++ {
				setPodStatus(status)
			}
			shutdown.Close()
		})

		tla.GoNamed("status sync", func() {
			for {
				stop := false
				tla.Select(
					podStatusChannel.OnRecv(func(int, bool) {}),
					shutdown.OnRecv(func(struct{}, bool) { stop = true }),
				)
				if stop {
					return
				}
				// The pod has terminated: its status is written, the pod is
				// deleted on the API server, and then DeletePodStatus drops
				// it from the cache.
				podStatusesLock.Lock()
				podStatusesLock.Unlock()
			}
		})
	}
}
