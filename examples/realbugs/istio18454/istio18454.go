// Package istio18454 models a timer reset that blocks for ever in Galley's
// publishing strategy.
//
//	Upstream: https://github.com/istio/istio/pull/18454
//	Kind:     deadlock (a receive from a timer channel that was already drained)
//
// The strategy's event loop selects on a timer, a reset channel and its
// context. On a reset it followed the usual recipe: if Stop reports that the
// timer already fired, receive from timer.C to drain it. But the same loop
// may already have received that value in its timer case, and then the drain
// blocks for ever. The loop stops serving resets and never notices its
// context being cancelled, and callers of OnChange pile up behind the full
// reset channel. The fix drains with a select that has a default case.
package istio18454

import "github.com/cB-Sigma/gotlaplus/tla"

const changes = 2

// Model is a processor feeding a couple of changes to the strategy and then
// shutting down. With fixed true the drain does not block.
func Model(fixed bool) func() {
	return func() {
		// A time.Timer: C has room for one tick; armed is true until
		// the timer fires or is stopped.
		timerC := tla.NewChan[struct{}]("timer.C", 1)
		armed := tla.NewVar("timer.armed", false)
		startTimer := func() {
			armed.Store(true)
			tla.GoNamed("runtimeTimer", func() {
				// Fires at some point unless stopped first. The
				// runtime never blocks on the send.
				if armed.CompareAndSwap(true, false) {
					tla.Select(
						timerC.OnSend(struct{}{}, func() {}),
						tla.Default(func() {}),
					)
				}
			})
		}
		stopTimer := func() bool { return armed.CompareAndSwap(true, false) }

		resets := tla.NewChan[struct{}]("resetChan", 1)
		strategyClosed := tla.NewChan[struct{}]("strategy.ctx.Done", 0)

		eventLoop := func() {
			for {
				closed := false
				tla.Select(
					timerC.OnRecv(func(struct{}, bool) {
						// Quiet for long enough: publish.
					}),
					resets.OnRecv(func(struct{}, bool) {
						if !stopTimer() {
							if fixed {
								tla.Select(
									timerC.OnRecv(func(struct{}, bool) {}),
									tla.Default(func() {}),
								)
							} else {
								timerC.Recv()
							}
						}
						startTimer()
					}),
					strategyClosed.OnRecv(func(struct{}, bool) {
						stopTimer()
						closed = true
					}),
				)
				if closed {
					return
				}
			}
		}

		// OnChange is only called from the processor goroutine, so
		// whether the timer exists can stay a plain variable.
		timerStarted := false
		onChange := func() {
			if timerStarted {
				resets.Send(struct{}{})
				return
			}
			timerStarted = true
			startTimer()
			tla.GoNamed("strategy", eventLoop)
		}

		processorStopped := tla.NewChan[struct{}]("processor.ctx.Done", 0)
		tla.GoNamed("processor", func() {
			defer strategyClosed.Close()
			for i := 0; i < changes; i++ {
				// A change event arrives from the source.
				onChange()
			}
			processorStopped.Recv()
		})

		// The test is over: stop the processor.
		processorStopped.Close()
	}
}
