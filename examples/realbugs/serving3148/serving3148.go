// Package serving3148 models a data race fixed in Knative Serving's revision
// controller tests.
//
//	Upstream: https://github.com/knative/serving/pull/3148
//	Kind:     data race
//
// A test shared one controller between its cases. The controller was already
// running and reconciling a new revision, which sends requests through the
// fake client and so walks its reaction chain, when the test case installed
// its update hook by prepending a reactor to that same chain. Nothing
// ordered the two. The fix builds a controller per test case and installs
// the hooks before the controller is started.
package serving3148

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one test case. With fixed true the hook is installed before the
// controller starts, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		chain := race.New("Fake.ReactionChain")
		revisions := tla.NewChan[string]("workqueue", 1)
		var controller tla.WaitGroup

		runController := func() {
			controller.Go(func() {
				// One worker: take the revision off the queue and
				// reconcile it, which creates objects through the
				// fake client.
				for range revisions.All() {
					chain.Read()
				}
			})
		}
		installHook := func() {
			// PrependReactor replaces the slice.
			chain.Write()
		}

		if fixed {
			installHook()
			runController()
			revisions.Send("rev")
		} else {
			runController()
			revisions.Send("rev")
			installHook()
		}

		// End of the test case: stop the controller and wait for it.
		revisions.Close()
		controller.Wait()
	}
}
