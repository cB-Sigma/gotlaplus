// Package kubernetescde1f246 models a data race on the kubelet's global
// capabilities.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/de1f246e891fd6794185373f3d3722f80e1048d5
//	Kind:     data race (a global pointer read and written without a lock)
//
// The capabilities package keeps the process-wide settings behind a global
// pointer. Get read it and SetForTests replaced it, neither with any
// synchronisation, and in the kubelet tests the pod workers called Get from
// their own goroutines while the test goroutine called SetForTests. The fix
// adds a mutex that both functions take.
package kubernetescde1f246

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model has a pod worker read the capabilities while the test replaces
// them. With fixed true both sides take the package lock.
func Model(fixed bool) func() {
	return func() {
		capabilities := race.New("capabilities")
		lock := tla.NewMutex("capabilities lock")

		tla.GoNamed("pod worker", func() {
			// Get
			if fixed {
				lock.Lock()
			}
			capabilities.Read()
			if fixed {
				lock.Unlock()
			}
		})

		// SetForTests
		if fixed {
			lock.Lock()
		}
		capabilities.Write()
		if fixed {
			lock.Unlock()
		}
	}
}
