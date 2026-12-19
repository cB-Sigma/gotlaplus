// Package kubernetes11298 models a deadlock in the Mesos master election
// notifier that shipped in the Kubernetes contrib tree.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/11298
//	Kind:     deadlock (a condition variable signal that nobody was waiting for yet)
//
// The service loop held the notifier lock and, each time round, started a
// helper goroutine to call cond.Wait so that it could select between being
// woken and being aborted. On abort it signalled the condition to release the
// helper and then waited for the helper to finish. Nothing guaranteed the
// helper had reached Wait by then: a signal sent too early is lost, the
// helper waits for ever and so does the service loop. The fix drops the
// condition variable and notifies the service loop over a channel, keeping
// the lock only around the shared field.
package kubernetes11298

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs the election watcher, the service loop and a caller that aborts
// at an arbitrary moment. With fixed true the loop is notified over a
// channel, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		// How many times mastership changes before the caller gives up.
		const masterChanges = 1

		abort := tla.NewChan[struct{}]("abort", 0)
		// Closed when the election watcher has returned; this is what
		// stops the service loop.
		finished := tla.NewChan[struct{}]("finished", 0)
		lock := tla.NewMutex("lock")

		tla.GoNamed("caller", func() { abort.Close() })

		if fixed {
			changed := tla.NewChan[struct{}]("changed", 0)

			tla.GoNamed("electionWatcher", func() {
				defer finished.Close()
				for i := 0; i < masterChanges; i++ {
					if isClosed(abort) {
						return
					}
					lock.Lock() // record the newly desired master
					lock.Unlock()
					changed.Send(struct{}{})
				}
				abort.Recv()
			})

			// The service loop.
			for stopped := false; !stopped; {
				tla.Select(
					finished.OnRecv(func(struct{}, bool) { stopped = true }),
					changed.OnRecv(func(struct{}, bool) {}),
				)
				if !stopped {
					lock.Lock() // read the desired master
					lock.Unlock()
				}
			}
			return
		}

		cond := tla.NewCond("cond", lock)

		tla.GoNamed("electionWatcher", func() {
			defer finished.Close()
			for i := 0; i < masterChanges; i++ {
				if isClosed(abort) {
					return
				}
				lock.Lock()
				cond.Signal()
				lock.Unlock()
			}
			abort.Recv()
		})

		// The service loop. It owns the lock for its whole life and lends
		// it to a helper goroutine for each Wait.
		lock.Lock()
		defer lock.Unlock()
		for {
			if isClosed(finished) {
				return
			}
			woken := tla.NewChan[struct{}]("woken", 0)
			tla.GoNamed("waitHelper", func() {
				cond.Wait()
				woken.Close()
			})
			stopped := false
			tla.Select(
				finished.OnRecv(func(struct{}, bool) { stopped = true }),
				woken.OnRecv(func(struct{}, bool) {}),
			)
			if stopped {
				cond.Signal() // meant to make the helper's Wait return
				woken.Recv()
				return
			}
		}
	}
}

// isClosed is the non-blocking check "select { case <-ch: ...; default: }".
func isClosed(ch *tla.Chan[struct{}]) bool {
	return tla.Select(
		ch.OnRecv(func(struct{}, bool) {}),
		tla.Default(func() {}),
	) == 0
}
