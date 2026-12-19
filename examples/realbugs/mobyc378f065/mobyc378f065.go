// Package mobyc378f065 models a double close in Docker's log copier and log
// watcher.
//
//	Upstream: https://github.com/moby/moby/commit/378f0657f963fa6c854643571e4fe83628466c01
//	Kind:     double close (check-then-close from several goroutines)
//
// Copier.Close and LogWatcher.Close tried to be idempotent by first polling
// the channel with a select and closing it in the default branch. That is
// only safe from a single goroutine: two callers can both find the channel
// open and both close it. The fix wraps the close in a sync.Once.
package mobyc378f065

import "github.com/cB-Sigma/gotlaplus/tla"

// Model has two goroutines closing the same copier.
func Model(fixed bool) func() {
	return func() {
		closed := tla.NewChan[struct{}]("closed", 0)
		closeOnce := tla.NewOnce("closeOnce")

		closeCopier := func() {
			if fixed {
				closeOnce.Do(closed.Close)
				return
			}
			tla.Select(
				closed.OnRecv(func(struct{}, bool) {}),
				tla.Default(closed.Close),
			)
		}

		var wg tla.WaitGroup
		wg.Go(closeCopier)
		wg.Go(closeCopier)
		wg.Wait()
	}
}
