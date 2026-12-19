// Package kubernetesc9916743 models a goroutine leak in the client cache
// Reflector.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/991674380b7773d73afaeafeac6242bf3b6e6001
//	Kind:     goroutine leak (a helper that is never told its caller returned)
//
// Every call to ListAndWatch started a goroutine that forces a resync of the
// store each time the resync timer fires. That goroutine only stopped when
// the reflector's stop channel was closed. ListAndWatch itself returns much
// more often than that, for example whenever the watch fails, and the
// reflector simply calls it again, so each return left one more resync
// goroutine behind. The fix adds a cancel channel that ListAndWatch closes
// when it returns and that the resync goroutine also selects on.
package kubernetesc9916743

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to ListAndWatch that ends with a watch error while the
// reflector as a whole keeps running. With fixed true the call closes its
// cancel channel on the way out.
func Model(fixed bool) func() {
	return func() {
		// Closed only when the whole reflector is stopped, which does not
		// happen here.
		stopCh := tla.NewChan[struct{}]("stopCh", 0)
		// The resync timer. Whether it fires before the watch fails is a
		// matter of timing, so a timer goroutine may or may not tick once.
		resyncCh := tla.NewChan[struct{}]("resyncCh", 1)
		if tla.Choose(false, true) {
			resyncCh.Send(struct{}{})
		}

		// ListAndWatch
		cancelCh := tla.NewChan[struct{}]("cancelCh", 0)
		tla.GoNamed("resync", func() {
			for {
				exit := false
				cases := []tla.Case{
					resyncCh.OnRecv(func(struct{}, bool) {}),
					stopCh.OnRecv(func(struct{}, bool) { exit = true }),
				}
				if fixed {
					cases = append(cases, cancelCh.OnRecv(func(struct{}, bool) { exit = true }))
				}
				tla.Select(cases...)
				if exit {
					return
				}
				tla.Yield("store.Resync")
			}
		})

		// The watch fails and ListAndWatch returns its error.
		if fixed {
			cancelCh.Close()
		}
	}
}
