// Package kubernetes62464 models a deadlock in the kubelet CPU manager's
// in-memory state.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/62464
//	Kind:     deadlock (a read lock taken twice by one goroutine)
//
// GetCPUSetOrDefault took the read lock and then called GetCPUSet and
// GetDefaultCPUSet, each of which takes the read lock again. That works until
// a writer arrives between the two acquisitions: a waiting writer blocks new
// readers, so the inner RLock waits for the writer and the writer waits for
// the outer RLock. The fix removes the outer lock, since the two getters
// already protect themselves.
package kubernetes62464

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs the reconcile loop's lookup against a container removal that
// rewrites the default CPU set. With fixed true GetCPUSetOrDefault does not
// lock.
func Model(fixed bool) func() {
	return func() {
		state := tla.NewRWMutex("state")

		getCPUSet := func() (found bool) {
			state.RLock()
			defer state.RUnlock()
			// Whether the container has its own assignment is not up to us.
			return tla.Choose(true, false)
		}

		getDefaultCPUSet := func() {
			state.RLock()
			state.RUnlock()
		}

		setDefaultCPUSet := func() {
			state.Lock()
			state.Unlock()
		}

		getCPUSetOrDefault := func() {
			if !fixed {
				state.RLock()
				defer state.RUnlock()
			}
			if getCPUSet() {
				return
			}
			getDefaultCPUSet()
		}

		tla.GoNamed("reconcileState", getCPUSetOrDefault)

		tla.GoNamed("removeContainer", func() {
			// Return the container's CPUs to the shared pool.
			getDefaultCPUSet()
			setDefaultCPUSet()
		})
	}
}
