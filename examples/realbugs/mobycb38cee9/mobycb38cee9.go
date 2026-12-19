// Package mobycb38cee9 models a timer that fires before it is stopped in
// Docker's events endpoint.
//
//	Upstream: https://github.com/moby/moby/commit/b38cee9f9c79d1f12001348303b78462d99664ed
//	Kind:     order violation (a zero timer fires before the Stop that follows it)
//
// To have a timer variable even when the client gave no "until" time, the
// handler created a timer with duration zero and stopped it on the next
// line. A zero timer can fire before Stop runs, which leaves a value in its
// channel, and the handler's select then took that as the deadline and ended
// the stream at once. The fix uses a nil channel when there is no deadline.
package mobycb38cee9

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one events request without an "until" time.
func Model(fixed bool) func() {
	return func() {
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)
		tla.GoNamed("client", ctxDone.Close)

		if fixed {
			// The timeout channel is nil, so only the context can end
			// the stream.
			ctxDone.Recv()
			return
		}

		timer := tla.NewVar("timer", "armed")
		timerC := tla.NewChan[struct{}]("timer.C", 1)
		tla.GoNamed("runtime timer", func() {
			if timer.CompareAndSwap("armed", "fired") {
				timerC.Send(struct{}{})
			}
		})
		timer.CompareAndSwap("armed", "stopped") // timer.Stop()

		endedByTimer := false
		tla.Select(
			timerC.OnRecv(func(struct{}, bool) { endedByTimer = true }),
			ctxDone.OnRecv(func(struct{}, bool) {}),
		)
		tla.Assert(!endedByTimer, "the stream ended on a deadline nobody asked for")
	}
}
