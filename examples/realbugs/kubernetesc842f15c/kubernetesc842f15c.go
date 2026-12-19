// Package kubernetesc842f15c models a race in wait.JitterUntil.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/842f15c3c62a510f3b1718bf1f086b8951533999
//	Kind:     order violation (select picks the timer although stop is closed)
//
// JitterUntil calls a function periodically until a stop channel is closed.
// It checked the stop channel once before the loop and after that only in
// the select that also waits for the timer. In sliding mode the timer is
// started after the function returns, and when both the timer and the stop
// channel are ready Go's select picks either one. So with a short period the
// function could run again after stop had been closed. The fix checks the
// stop channel at the top of every iteration.
package kubernetesc842f15c

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs JitterUntil in sliding mode with a period of zero and a
// function that closes the stop channel on its first call. With fixed true
// the stop channel is checked before every call.
func Model(fixed bool) func() {
	return func() {
		stopCh := tla.NewChan[struct{}]("stopCh", 0)
		timer := tla.NewChan[struct{}]("timer.C", 1)

		calls := 0
		f := func() {
			calls++
			tla.Assert(calls == 1, "f ran again after the stop channel was closed")
			stopCh.Close()
		}

		stopClosed := func() (closed bool) {
			tla.Select(
				stopCh.OnRecv(func(struct{}, bool) { closed = true }),
				tla.Default(func() {}),
			)
			return closed
		}

		if !fixed && stopClosed() {
			return
		}
		for {
			if fixed && stopClosed() {
				return
			}

			f()

			// A new timer with period zero has fired by the time we look.
			timer.Send(struct{}{})

			stop := false
			tla.Select(
				stopCh.OnRecv(func(struct{}, bool) { stop = true }),
				timer.OnRecv(func(struct{}, bool) {}),
			)
			if stop {
				return
			}
		}
	}
}
