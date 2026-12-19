// Package cockroachc38dfe43 models a data race fixed in CockroachDB's
// storage tests.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/38dfe4326de2a1c4d2881f227b94923017d95ce7
//	Kind:     data race (a global reset before the goroutines reading it were stopped)
//
// The test installed a global command filter and deferred two things: first
// stopping the test store, then resetting the filter to nil. Deferred calls
// run last in, first out, so the filter was cleared while the store was still
// running, and a command that was still executing read the global at the
// same time. The fix swaps the two defers, so the store is stopped before
// the filter is cleared.
package cockroachc38dfe43

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the end of the test with one command still in flight. With fixed
// true the store is stopped before the filter is reset.
func Model(fixed bool) func() {
	return func() {
		filter := race.New("TestingCommandFilter")
		commands := tla.NewWaitGroup("store commands")

		commands.Go(func() {
			// executeCmd checks whether a filter is installed.
			filter.Read()
		})

		stopStore := func() { commands.Wait() }
		resetFilter := func() { filter.Write() }

		// The test body has returned; the deferred calls run.
		if fixed {
			stopStore()
			resetFilter()
		} else {
			resetFilter()
			stopStore()
		}
	}
}
