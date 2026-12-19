// Package cockroach24808 models a startup deadlock fixed in CockroachDB's
// compactor.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/24808
//	Kind:     deadlock (a send on a full channel before its reader exists)
//
// The compactor wakes its worker through a channel with room for one
// signal. Start sent a signal and only then started the worker. If a
// compaction had already been suggested before Start, the channel was full
// and Start blocked for ever, because the only reader had not been started
// yet. The fix makes the send in Start non-blocking.
package cockroach24808

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a node starting its compactor and later shutting down. With fixed
// true Start does not block when a signal is already waiting.
func Model(fixed bool) func() {
	return func() {
		wake := tla.NewChan[struct{}]("compactor.ch", 1)
		shouldStop := tla.NewChan[struct{}]("stopper.shouldStop", 0)

		// A suggestion may or may not have arrived before Start. Suggest
		// never blocks: it drops the signal if one is already there.
		if suggestedEarly := tla.Choose(false, true); suggestedEarly {
			tla.Select(wake.OnSend(struct{}{}, func() {}), tla.Default(func() {}))
		}

		// Start: wake up immediately to look at the queue.
		if fixed {
			tla.Select(wake.OnSend(struct{}{}, func() {}), tla.Default(func() {}))
		} else {
			wake.Send(struct{}{})
		}
		tla.GoNamed("compactorLoop", func() {
			for {
				stopped := false
				tla.Select(
					shouldStop.OnRecv(func(struct{}, bool) { stopped = true }),
					wake.OnRecv(func(struct{}, bool) {}),
				)
				if stopped {
					return
				}
			}
		})

		shouldStop.Close()
	}
}
