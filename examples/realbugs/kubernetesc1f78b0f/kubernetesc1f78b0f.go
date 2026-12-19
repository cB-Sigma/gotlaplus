// Package kubernetesc1f78b0f models a data race in the kubelet's fake Docker
// client.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/1f78b0fc6fe497dc2bcee755cc28369756ac41d0
//	Kind:     data race (unsynchronised appends to a shared slice)
//
// The fake client records every call it receives by appending the method
// name to a slice. The kubelet syncs each container manifest in its own
// goroutine and all of them talk to the same client, so the appends ran
// concurrently with nothing to order them and the tests failed under the
// race detector. The fix adds a mutex to the fake and takes it in every
// method.
package kubernetesc1f78b0f

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model has two manifest sync goroutines each list the containers through
// the same fake client. With fixed true the client's methods take its lock.
func Model(fixed bool) func() {
	return func() {
		called := race.New("FakeDockerClient.called")
		lock := tla.NewMutex("FakeDockerClient.lock")

		listContainers := func() {
			if fixed {
				lock.Lock()
			}
			called.Write() // f.called = append(f.called, "list")
			if fixed {
				lock.Unlock()
			}
		}

		tla.GoNamed("sync manifest 1", listContainers)
		tla.GoNamed("sync manifest 2", listContainers)
	}
}
