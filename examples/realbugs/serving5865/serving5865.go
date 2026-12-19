// Package serving5865 models a send on a closed channel fixed in Knative
// Serving's activator.
//
//	Upstream: https://github.com/knative/serving/pull/5865
//	Kind:     send on closed channel
//
// Each revision watcher received endpoint updates on destsCh and, when it
// was told to stop, closed that same channel so the backends manager could
// tell it had finished. The manager's endpoints handler could still be
// sending an update at that moment, and a send on a closed channel panics.
// The fix gives the watcher a separate done channel to close, and the
// handler now gives up its send when the manager's context is cancelled.
package serving5865

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one watcher, one endpoints update and a shutdown that can come
// at any time. With fixed true the watcher signals on its own done channel.
func Model(fixed bool) func() {
	return func() {
		ctx := tla.NewChan[struct{}]("ctx.Done", 0)
		dests := tla.NewChan[string]("destsCh", 0)
		done := tla.NewChan[struct{}]("done", 0)

		tla.GoNamed("watcher", func() {
			running := true
			for running {
				tla.Select(
					ctx.OnRecv(func(struct{}, bool) { running = false }),
					dests.OnRecv(func(string, bool) {}),
				)
			}
			if fixed {
				done.Close()
			} else {
				dests.Close()
			}
		})

		// On shutdown the manager waits for its watchers to finish.
		tla.GoNamed("manager", func() {
			ctx.Recv()
			if fixed {
				done.Recv()
			} else {
				dests.Recv()
			}
		})

		// The informer delivers an endpoints update.
		tla.GoNamed("endpointsUpdated", func() {
			if fixed {
				tla.Select(
					ctx.OnRecv(func(struct{}, bool) {}),
					dests.OnSend("10.0.0.1", func() {}),
				)
			} else {
				dests.Send("10.0.0.1")
			}
		})

		// The test cancels the context.
		ctx.Close()
	}
}
