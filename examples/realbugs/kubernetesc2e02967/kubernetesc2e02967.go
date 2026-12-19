// Package kubernetesc2e02967 models a data race in the userspace proxy's
// Proxier.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/2e02967acae23126402560a246bafc16d364a52d
//	Kind:     data race (a mutex copied along with its struct)
//
// OnUpdate was declared with a value receiver, so every call worked on a
// copy of the Proxier. The copy shares the service map with the original,
// because a map is a reference, but it has its own copy of the mutex.
// OnUpdate therefore locked a private mutex before changing the map, which
// excluded nobody, while the proxy goroutines read the same map under the
// original mutex. The fix changes the receiver to a pointer.
package kubernetesc2e02967

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs one OnUpdate against one service lookup. With fixed true
// OnUpdate uses the Proxier's own mutex.
func Model(fixed bool) func() {
	return func() {
		serviceMap := race.New("Proxier.serviceMap")
		mu := tla.NewMutex("Proxier.mu")

		tla.GoNamed("OnUpdate", func() {
			// With a value receiver, "proxier.mu" is the copy's mutex.
			receiverMu := mu
			if !fixed {
				receiverMu = tla.NewMutex("copy of Proxier.mu")
			}
			receiverMu.Lock()
			serviceMap.Write() // add, replace or remove service entries
			receiverMu.Unlock()
		})

		// A proxy goroutine looks up the service it is serving.
		mu.Lock()
		serviceMap.Read()
		mu.Unlock()
	}
}
