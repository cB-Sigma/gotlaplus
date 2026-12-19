// Package kubernetes13058 models a WaitGroup misuse fixed in Kubernetes.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/13058
//	Kind:     order violation (WaitGroup.Done before WaitGroup.Add)
//
// A controller test counted handled events with a WaitGroup: the delete
// handler called Done, and the test called Add for the number of events it
// expected. The test started the controller and its event producers first
// and called Add afterwards, so the controller could handle an event and
// call Done while the counter was still zero, which panics. The fix calls
// Add before the controller is started.
package kubernetes13058

import "github.com/cB-Sigma/gotlaplus/tla"

const producers = 2

// Model is the test body. With fixed true the Add happens before the
// controller runs, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		handled := tla.NewWaitGroup("handled")
		events := tla.NewChan[int]("events", producers)

		if fixed {
			handled.Add(producers)
		}

		// The controller calls the delete handler for every event it sees.
		tla.GoNamed("controller", func() {
			for range events.All() {
				handled.Done()
			}
		})

		// Each producer creates and deletes one object.
		produced := tla.NewWaitGroup("produced")
		for i := range producers {
			produced.Go(func() { events.Send(i) })
		}

		if !fixed {
			handled.Add(producers)
		}
		produced.Wait()
		handled.Wait()
		events.Close()
	}
}
