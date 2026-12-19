// Package kubernetes70277 models a goroutine leak in wait.WaitFor.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/70277
//	Kind:     goroutine leak (a poller that is never told to stop)
//
// WaitFor started the poller with the caller's done channel and returned as
// soon as the condition held. The poller goroutine only exits when that
// channel is closed or its own timeout expires, so with a long-lived done
// channel such as wait.NeverStop every successful call left a goroutine and
// its timers behind. The fix gives the poller a private stop channel that
// WaitFor closes when it returns, and has WaitFor itself watch the caller's
// channel.
package kubernetes70277

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one WaitFor call whose condition holds on the first tick, made
// with a done channel that outlives the call. With fixed true the poller gets
// its own stop channel.
func Model(fixed bool) func() {
	return func() {
		// poller is the WaitFunc. The real one sends on each tick if the
		// receiver happens to be ready; offering the send in a select
		// describes the same behaviour without a clock. Its timeout is far
		// away and is left out.
		poller := func(done *tla.Chan[struct{}]) *tla.Chan[struct{}] {
			ticks := tla.NewChan[struct{}]("ticks", 0)
			tla.GoNamed("poller", func() {
				defer ticks.Close()
				for stopped := false; !stopped; {
					tla.Select(
						ticks.OnSend(struct{}{}, func() {}),
						done.OnRecv(func(struct{}, bool) { stopped = true }),
					)
				}
			})
			return ticks
		}

		condition := func() bool { return true }

		waitFor := func(done *tla.Chan[struct{}]) {
			if !fixed {
				ticks := poller(done)
				for {
					_, open := ticks.Recv()
					if condition() || !open {
						return
					}
				}
			}

			stopCh := tla.NewChan[struct{}]("stopCh", 0)
			once := tla.NewOnce("closeStopCh")
			closeCh := func() { once.Do(stopCh.Close) }
			defer closeCh()
			ticks := poller(stopCh)
			for {
				finished := false
				tla.Select(
					ticks.OnRecv(func(_ struct{}, open bool) {
						finished = condition() || !open
					}),
					done.OnRecv(func(struct{}, bool) { closeCh() }),
				)
				if finished {
					return
				}
			}
		}

		// The caller's channel stays open: think of wait.NeverStop.
		neverStop := tla.NewChan[struct{}]("done", 0)
		waitFor(neverStop)
	}
}
