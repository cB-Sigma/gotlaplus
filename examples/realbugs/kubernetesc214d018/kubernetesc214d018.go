// Package kubernetesc214d018 models a self-deadlock in the network tester
// web server used by the Kubernetes e2e tests.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/214d0189113347a5475c227feff23330196613f5
//	Kind:     deadlock (a non-reentrant lock taken twice by one goroutine)
//
// serveStatus holds the state lock for the whole request. When it decided
// the test had failed it called Logf to record why, and Logf takes the same
// lock to append to the log. Go mutexes are not reentrant, so the handler
// blocked on itself and, with the lock never released, so did every later
// request. The fix runs Logf in its own goroutine, which gets the lock once
// the handler has returned.
package kubernetesc214d018

import "github.com/cB-Sigma/gotlaplus/tla"

// Model serves one status request. With fixed true the log call is handed to
// a new goroutine, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewMutex("State.lock")

		logf := func() {
			lock.Lock()
			// append the message to State.Errors
			lock.Unlock()
		}

		// serveStatus
		lock.Lock()
		// What the handler answers depends on how many peers have reported
		// and on whether the deadline has passed.
		if status := tla.Choose("pass", "running", "fail"); status == "fail" {
			if fixed {
				tla.GoNamed("Logf", logf)
			} else {
				logf()
			}
		}
		lock.Unlock()
	}
}
