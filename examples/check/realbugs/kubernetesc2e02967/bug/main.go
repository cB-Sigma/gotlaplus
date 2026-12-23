// kubernetesc2e02967 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/2e02967acae23126402560a246bafc16d364a52d
//
// The userspace proxy's OnUpdate was declared with a value receiver, so every
// call worked on a copy of the Proxier. The copy shares the service map with
// the original, because a map is a reference, but it has its own mutex.
// OnUpdate therefore locked a private mutex before changing the map, which
// excluded nobody, while the proxy goroutines read the map under the original.
//
// want: data race
package main

import "sync"

type Proxier struct {
	mu         sync.Mutex
	serviceMap map[string]int
}

// OnUpdate stands for the method with the value receiver: what it sees as
// "proxier" is a copy with the same map and a mutex of its own.
func OnUpdate(orig *Proxier, services []string) {
	proxier := Proxier{serviceMap: orig.serviceMap}
	proxier.mu.Lock()
	defer proxier.mu.Unlock()
	for i, name := range services {
		proxier.serviceMap[name] = 8000 + i
	}
}

func (proxier *Proxier) getServiceInfo(service string) (int, bool) {
	proxier.mu.Lock()
	defer proxier.mu.Unlock()
	port, ok := proxier.serviceMap[service]
	return port, ok
}

func main() {
	proxier := &Proxier{serviceMap: map[string]int{}}
	go OnUpdate(proxier, []string{"echo"})
	// A proxy goroutine looks up the service it is serving.
	proxier.getServiceInfo("echo")
}
