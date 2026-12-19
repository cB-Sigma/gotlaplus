// Package moby21233 models a test in Docker's transfer manager that hung
// instead of failing.
//
//	Upstream: https://github.com/moby/moby/pull/21233
//	Kind:     deadlock (the only receiver of a channel exits early)
//
// TestTransfer had a goroutine that consumed progress updates and insisted on
// seeing every value in sequence. A watcher only forwards the latest update,
// so an intermediate value can be overwritten before it is sent. When that
// happened the consumer called t.Fatalf, which ends only the calling
// goroutine. Nobody was left to read the progress channel or to close the
// channel the test body waits on, so the test hung until its timeout. The fix
// relaxes the check to "progress never goes backwards".
package moby21233

import "github.com/cB-Sigma/gotlaplus/tla"

const lastUpdate = 2

// Model is one transfer with one watcher, starting just after update 0 has
// been delivered. With fixed true the consumer accepts skipped updates.
func Model(fixed bool) func() {
	return func() {
		progress := tla.NewChan[int]("progress", 0)
		progressDone := tla.NewChan[struct{}]("progressDone", 0)

		mu := tla.NewMutex("transfer.mu")
		latest := tla.NewVar("transfer.lastProgress", 0)
		signal := tla.NewChan[struct{}]("watcher.signal", 0)
		release := tla.NewChan[struct{}]("watcher.release", 0)
		transferDone := tla.NewChan[struct{}]("transfer.running", 0)
		watcherDone := tla.NewChan[struct{}]("watcher.running", 0)

		tla.GoNamed("consumer", func() {
			received := 0
			for p := range progress.All() {
				if fixed {
					tla.Assert(p > received, "progress went from %d to %d", received, p)
				} else if p != received+1 {
					// t.Fatalf: the goroutine exits, the test carries on.
					return
				}
				received = p
			}
			progressDone.Close()
		})

		tla.GoNamed("watcher", func() {
			written := 0
			done := false
			for {
				mu.Lock()
				p := latest.Load()
				mu.Unlock()
				if p != written {
					progress.Send(p)
					written = p
				}
				if done {
					watcherDone.Close()
					return
				}
				tla.Select(
					signal.OnRecv(func(struct{}, bool) {}),
					release.OnRecv(func(struct{}, bool) { done = true }),
					transferDone.OnRecv(func(struct{}, bool) { done = true }),
				)
			}
		})

		tla.GoNamed("transfer", func() {
			for p := 1; p <= lastUpdate; p++ {
				mu.Lock()
				latest.Store(p)
				// Wake the watcher if it is waiting. If it is busy
				// it will pick up whatever is latest when it loops.
				tla.Select(
					signal.OnSend(struct{}{}, func() {}),
					tla.Default(func() {}),
				)
				mu.Unlock()
			}
			transferDone.Close()
		})

		// The test body: wait for the transfer, detach the watcher, then
		// wait for the consumer to drain the progress channel.
		transferDone.Recv()
		release.Close()
		watcherDone.Recv()
		progress.Close()
		progressDone.Recv()
	}
}
