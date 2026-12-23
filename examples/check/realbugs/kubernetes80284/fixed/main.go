// kubernetes80284 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/80284
//
// One client-go exec Authenticator is shared by every client built from the
// same kubeconfig entry. UpdateTransportConfig stored the new dialer's
// CloseAll function in the authenticator's onRotate field without taking any
// lock, so two clients being built at the same time wrote the field
// concurrently, and the later one replaced the earlier callback.
// The fix keeps a list of callbacks and appends to it under the
// authenticator's mutex.
//
// want: ok
package main

import "sync"

type Authenticator struct {
	mu           sync.Mutex
	onRotateList []func()
}

func (a *Authenticator) UpdateTransportConfig() {
	// CloseAll of the dialer made for this client.
	closeAll := func() {}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.onRotateList = append(a.onRotateList, closeAll)
}

func main() {
	a := &Authenticator{}

	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			a.UpdateTransportConfig()
		}()
	}
	wg.Wait()
}
