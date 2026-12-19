// Package serving4908 models a data race fixed in Knative Serving's
// activator.
//
//	Upstream: https://github.com/knative/serving/pull/4908
//	Kind:     data race (logging through testing.T after the test finished)
//
// The revision watcher probed each destination in its own goroutine. Every
// probe goroutine reported its result on a channel and only then logged a
// failure. The watcher went on as soon as it had the results, so the test
// could finish while a probe goroutine was still inside the test logger,
// which reads state of testing.T that the test runner writes when the test
// ends. The fix runs the probes in an errgroup, waits for them, and logs
// from the watcher itself.
package serving4908

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

const destinations = 2

// Model is a test that runs one round of checkDests and returns. With fixed
// true the logging has moved out of the probe goroutines, as in the upstream
// patch.
func Model(fixed bool) func() {
	return func() {
		testState := race.New("testing.T")
		health := tla.NewChan[bool]("healthStatesCh", destinations)
		probeFailed := tla.NewVar("probe error", false)
		watcherDone := tla.NewChan[struct{}]("watcher done", 0)

		logFailure := func() {
			// The test logger calls t.Logf, which reads whether the
			// test is still running.
			testState.Read()
		}

		tla.GoNamed("watcher", func() {
			var probes tla.WaitGroup
			for d := 0; d < destinations; d++ {
				probes.Go(func() {
					healthy := tla.Choose(true, false)
					health.Send(healthy)
					if healthy {
						return
					}
					if fixed {
						probeFailed.Store(true)
					} else {
						logFailure()
					}
				})
			}
			if fixed {
				probes.Wait()
				if probeFailed.Load() {
					logFailure()
				}
			}
			for d := 0; d < destinations; d++ {
				health.Recv()
			}
			watcherDone.Close()
		})

		// The test waits for the watcher and returns; the test runner
		// then marks the test as done.
		watcherDone.Recv()
		testState.Write()
	}
}
