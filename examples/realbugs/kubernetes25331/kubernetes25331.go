// Package kubernetes25331 models a goroutine leak in the etcd3 watcher.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/25331
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// When the watch failed, watchChan.run cancelled its context and then sent
// the error to the result channel so the user would see it. A user who had
// already stopped reading, which is what the reflector does when it calls
// Stop, never received it, and cancelling the context could not help because
// the send did not look at the context. The fix sends inside a select that
// also watches the context, and cancels afterwards.
package kubernetes25331

import "github.com/cB-Sigma/gotlaplus/tla"

// Model follows the upstream regression test: an error arrives, then the user
// cancels without reading any result. With fixed true the send can be
// abandoned once the context is done.
func Model(fixed bool) func() {
	return func() {
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)
		cancelOnce := tla.NewOnce("cancel")
		cancel := func() { cancelOnce.Do(ctxDone.Close) }

		errChan := tla.NewChan[string]("errChan", 0)
		resultChan := tla.NewChan[string]("resultChan", 0)

		run := tla.NewWaitGroup("run")
		run.Go(func() {
			gotErr := false
			tla.Select(
				errChan.OnRecv(func(string, bool) { gotErr = true }),
				ctxDone.OnRecv(func(struct{}, bool) {}),
			)
			if !gotErr {
				return
			}
			if fixed {
				tla.Select(
					resultChan.OnSend("error event", func() {}),
					ctxDone.OnRecv(func(struct{}, bool) {}), // the user has given up
				)
				cancel()
			} else {
				cancel()
				resultChan.Send("error event")
			}
		})

		errChan.Send("watch failed")
		cancel() // Stop, without draining the result channel
		run.Wait()
	}
}
