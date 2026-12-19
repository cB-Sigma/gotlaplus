// Package mobycab533f0 models a data race in the test logger used by Docker's
// log copier test.
//
//	Upstream: https://github.com/moby/moby/commit/ab533f06510a14a023c056604f9520741073acd3
//	Kind:     data race (two goroutines write through one encoder)
//
// The copier runs one goroutine per source stream, stdout and stderr, and
// each calls the logger's Log method. The test's logger wrote every message
// through a single JSON encoder with no locking, so the two goroutines wrote
// to it at the same time. The fix adds a mutex to the test logger.
package mobycab533f0

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model has the stdout and stderr copy goroutines log one message each.
func Model(fixed bool) func() {
	return func() {
		encoder := race.New("json.Encoder")
		mu := tla.NewMutex("TestLoggerJSON.mu")

		log := func() {
			if fixed {
				mu.Lock()
				defer mu.Unlock()
			}
			encoder.Write()
		}

		var wg tla.WaitGroup
		wg.Go(log) // stdout
		wg.Go(log) // stderr
		wg.Wait()
	}
}
