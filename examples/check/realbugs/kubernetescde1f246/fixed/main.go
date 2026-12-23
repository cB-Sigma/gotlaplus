// kubernetescde1f246 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/de1f246e891fd6794185373f3d3722f80e1048d5
//
// The kubelet's capabilities package keeps the process-wide settings behind a
// global pointer. Get read it and SetForTests replaced it, neither with any
// synchronisation, and in the kubelet tests the pod workers called Get from
// their own goroutines while the test goroutine called SetForTests. The fix
// adds a mutex that both functions take.
//
// want: ok
package main

import "sync"

type Capabilities struct {
	AllowPrivileged bool
}

var capabilities *Capabilities
var lock sync.Mutex

func SetForTests(c Capabilities) {
	lock.Lock()
	defer lock.Unlock()
	capabilities = &c
}

func Get() Capabilities {
	lock.Lock()
	defer lock.Unlock()
	if capabilities == nil {
		return Capabilities{}
	}
	return *capabilities
}

func main() {
	// A pod worker.
	go func() {
		Get()
	}()

	SetForTests(Capabilities{AllowPrivileged: true})
}
