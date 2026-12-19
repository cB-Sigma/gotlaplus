// Package serving6171 models a data race fixed in Knative Serving's
// activator tests.
//
//	Upstream: https://github.com/knative/serving/pull/6171
//	Kind:     data race (logging through testing.T after the test finished)
//
// The revision backends manager starts a watcher goroutine per revision, and
// the watcher logs probe failures through a logger that writes to
// testing.T. Several tests returned without waiting for those goroutines, so
// a watcher could still be logging while the test runner marked the test as
// finished. The fix makes the tests wait, after cancelling the manager's
// context, for its update channel to be closed, which happens only after
// every watcher has exited.
package serving6171

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is a test that creates a manager with one watcher. With fixed true
// the test waits for the manager to shut down before returning.
func Model(fixed bool) func() {
	return func() {
		testState := race.New("testing.T")
		ctx := tla.NewChan[struct{}]("ctx.Done", 0)
		watcherDone := tla.NewChan[struct{}]("watcher done", 0)
		updates := tla.NewChan[string]("updateCh", 0)

		// The manager closes its update channel once the context is
		// cancelled and all watchers are gone.
		tla.GoNamed("manager", func() {
			ctx.Recv()
			watcherDone.Recv()
			updates.Close()
		})

		tla.GoNamed("watcher", func() {
			// Two probe rounds at most; the watcher leaves earlier if
			// it sees the cancellation.
			stopped := false
			for round := 0; round < 2 && !stopped; round++ {
				if probeFailed := tla.Choose(false, true); probeFailed {
					// logger.Errorw ends up in t.Logf.
					testState.Read()
				}
				tla.Select(
					ctx.OnRecv(func(struct{}, bool) { stopped = true }),
					tla.Default(func() {}),
				)
			}
			watcherDone.Close()
		})

		// The test's deferred cancel runs as it returns. The fixed tests
		// also wait for the manager to finish.
		ctx.Close()
		if fixed {
			updates.Recv()
		}
		// The test runner marks the test as done.
		testState.Write()
	}
}
