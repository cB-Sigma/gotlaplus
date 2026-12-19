// Package kubernetesc9b00b7e models a deadlock in the mock pod ListWatch used
// by the Mesos scheduler tests in the Kubernetes contrib tree.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/9b00b7ef354725ffa57b3087c8add1990183f205
//	Kind:     deadlock (a channel send made while holding a lock)
//
// MockPodsListWatch.Add, Modify and Delete changed the pod list under the
// mock's lock and, still holding it, pushed a watch event into the fake
// watcher, whose channel is unbuffered. The only reader of that channel is
// the reflector, and before it starts watching it lists the pods, which takes
// the same lock. If the test added a pod while the reflector was about to
// list, the send waited for the reflector and the reflector waited for the
// lock. The fix releases the lock before notifying the watcher.
package kubernetesc9b00b7e

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a reflector doing its list-then-watch against the mock while the
// test adds one pod. With fixed true the event is sent after the lock has
// been released.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewMutex("MockPodsListWatch.lock")
		events := tla.NewChan[string]("fakeWatcher.result", 0)

		tla.GoNamed("reflector", func() {
			// ListFunc copies the pod list under the lock.
			lock.Lock()
			lock.Unlock()
			// Then the watch loop reads events.
			events.Recv()
		})

		// The test calls Add(pod, notify=true).
		lock.Lock()
		// append the pod to the list
		if fixed {
			lock.Unlock()
			events.Send("ADDED")
		} else {
			events.Send("ADDED")
			lock.Unlock()
		}
	}
}
