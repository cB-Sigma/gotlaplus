// serving6171 reproduces a data race that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/6171
//
// The activator's revision backends manager starts a watcher goroutine per
// revision, and the watcher logs probe failures through a logger that writes
// to testing.T. Several tests returned without waiting for those goroutines,
// so a watcher could still be logging while the test runner marked the test
// as finished. The fix makes the tests wait, after cancelling the manager's
// context, for its update channel to be closed.
//
// want: ok
package main

import (
	"context"
	"math/rand"
)

// T stands for testing.T.
type T struct {
	done bool
}

// Logf is the test logger: it checks that the test is still running.
func (t *T) Logf(msg string) {
	if t.done {
		panic("Log in goroutine after the test has completed")
	}
}

// runWatcher probes the revision, twice at most, until it is told to stop.
func runWatcher(ctx context.Context, t *T, watcherDone chan struct{}) {
	defer close(watcherDone)
	for round := 0; round < 2; round++ {
		// The probe either succeeds or fails.
		if rand.Intn(2) == 0 {
			t.Logf("Failed to probe")
		}
		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}

// newRevisionBackendsManager starts one watcher. The update channel is closed
// once the context is cancelled and every watcher has exited.
func newRevisionBackendsManager(ctx context.Context, t *T) chan string {
	updateCh := make(chan string)
	watcherDone := make(chan struct{})
	go runWatcher(ctx, t, watcherDone)
	go func() {
		<-ctx.Done()
		<-watcherDone
		close(updateCh)
	}()
	return updateCh
}

func main() {
	t := &T{}
	ctx, cancel := context.WithCancel(context.Background())
	updateCh := newRevisionBackendsManager(ctx, t)

	// The test cancels the manager and waits for it to shut down.
	cancel()
	<-updateCh
	// The test runner marks the test as done.
	t.done = true
}
