// Package kubernetes82550 models a data race fixed in the Kubernetes AWS
// credential provider.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/82550
//	Kind:     data race (unsynchronised lazy initialisation)
//
// lazyEcrProvider creates its real provider the first time LazyProvide is
// called: it checks the actualProvider field for nil, assigns it, and then
// uses it. Kubelet can call LazyProvide from two places at once during
// startup, and nothing guarded the field, so one call could assign it while
// another was reading it. The fix adds a mutex held for the whole call.
package kubernetes82550

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is two concurrent calls to LazyProvide. With fixed true the call
// holds the provider's mutex.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("provider mu")
		actualProvider := race.New("actualProvider")
		// Whether the field has been assigned: what the nil check sees.
		created := tla.NewVar("actualProvider created", false)

		lazyProvide := func() {
			if fixed {
				mu.Lock()
				defer mu.Unlock()
			}
			actualProvider.Read()
			if !created.Load() {
				actualProvider.Write()
				created.Store(true)
			}
			actualProvider.Read() // p.actualProvider.Provide(...)
		}

		wg := tla.NewWaitGroup("callers")
		wg.Go(lazyProvide)
		wg.Go(lazyProvide)
		wg.Wait()
	}
}
