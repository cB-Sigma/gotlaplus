// Package kubernetes80284 models a data race fixed in the client-go exec
// credential plugin.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/80284
//	Kind:     data race (two unsynchronised writes to a struct field)
//
// One exec Authenticator is shared by every client built from the same
// kubeconfig entry. UpdateTransportConfig stored the new dialer's CloseAll
// function in the authenticator's onRotate field without taking any lock, so
// two clients being built at the same time wrote the field concurrently (and
// the later one silently replaced the earlier callback). The fix keeps a list
// of callbacks and appends to it under the authenticator's mutex.
package kubernetes80284

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is two clients configuring their transports from one authenticator.
// With fixed true the field is a list appended to under the mutex.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("authenticator mu")
		onRotate := race.New("onRotate")

		updateTransportConfig := func() {
			if fixed {
				mu.Lock()
				defer mu.Unlock()
				onRotate.Read() // append reads the old list
			}
			onRotate.Write()
		}

		wg := tla.NewWaitGroup("clients")
		wg.Go(updateTransportConfig)
		wg.Go(updateTransportConfig)
		wg.Wait()
	}
}
