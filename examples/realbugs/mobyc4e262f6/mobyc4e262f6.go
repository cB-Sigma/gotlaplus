// Package mobyc4e262f6 models a lost stdin close event in Docker's
// containerd client.
//
//	Upstream: https://github.com/moby/moby/commit/4e262f63876018ca78d54a98eee3f533352b0ac9
//	Kind:     order violation (a select with two ready cases picks the wrong one)
//
// Closing a container's stdin has to be reported to containerd, but only
// after the container has started, so the close handler waited in a select
// for either "ready" or the cancellation of the start call's context. When
// stdin was closed late, both were already true: start had closed ready and
// then returned, cancelling its context. The select then picked a case at
// random, and half the time the close event was never sent and the container
// kept waiting for input. The fix waits for either, then checks ready again
// on its own.
package mobyc4e262f6

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a successful container start with a stdin that is closed at some
// point.
func Model(fixed bool) func() {
	return func() {
		ready := tla.NewChan[struct{}]("ready", 0)
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)
		handlerDone := tla.NewChan[struct{}]("handler done", 0)
		closeSent := tla.NewVar("stdin close sent", false)

		nothing := func(struct{}, bool) {}
		sendCloseStdin := func(struct{}, bool) { closeSent.Store(true) }

		tla.GoNamed("stdin close handler", func() {
			if fixed {
				tla.Select(ready.OnRecv(nothing), ctxDone.OnRecv(nothing))
				tla.Select(ready.OnRecv(sendCloseStdin), tla.Default(func() {}))
			} else {
				tla.Select(ready.OnRecv(sendCloseStdin), ctxDone.OnRecv(nothing))
			}
			handlerDone.Close()
		})

		// start: containerd has created the container.
		ready.Close()
		// start returns and its deferred cancel runs.
		ctxDone.Close()

		handlerDone.Recv()
		tla.Assert(closeSent.Load(), "the container started but the stdin close was never sent")
	}
}
