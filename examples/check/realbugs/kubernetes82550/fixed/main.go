// kubernetes82550 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/82550
//
// The AWS credential provider's lazyEcrProvider creates its real provider the
// first time LazyProvide is called: it checks the actualProvider field for
// nil, assigns it, and then uses it. Kubelet can call LazyProvide from two
// places at once during startup, and nothing guarded the field, so one call
// could assign it while another was reading it.
// The fix adds a mutex held for the whole call.
//
// want: ok
package main

import "sync"

type ecrProvider struct {
	region string
}

func (p *ecrProvider) Provide() string {
	return p.region
}

type lazyEcrProvider struct {
	region         string
	actualProvider *ecrProvider
	mu             sync.Mutex
}

func (p *lazyEcrProvider) LazyProvide() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.actualProvider == nil {
		p.actualProvider = &ecrProvider{region: p.region}
	}
	return p.actualProvider.Provide()
}

func main() {
	p := &lazyEcrProvider{region: "us-east-1"}

	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			p.LazyProvide()
		}()
	}
	wg.Wait()
}
