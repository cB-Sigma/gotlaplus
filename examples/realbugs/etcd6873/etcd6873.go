// Package etcd6873 models a deadlock when stopping the gRPC proxy's watch
// broadcasts.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/6873
//	Kind:     deadlock (waiting for a goroutine while holding the lock it needs)
//
// watchBroadcasts runs a goroutine that coalesces broadcasts whenever an
// update is signalled, taking the watchBroadcasts mutex to do so. stop took
// that mutex, closed the update channel and then waited for the goroutine to
// finish, still holding the mutex. If the goroutine had already picked up an
// update it was waiting for the mutex, and neither side could move. The fix
// releases the mutex before waiting.
package etcd6873

import "github.com/cB-Sigma/gotlaplus/tla"

// Model signals one update and then stops the broadcasts.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("wbs.mu")
		updatec := tla.NewChan[struct{}]("wbs.updatec", 1)
		donec := tla.NewChan[struct{}]("wbs.donec", 0)

		tla.GoNamed("coalesceLoop", func() {
			for range updatec.All() {
				mu.Lock() // coalesce
				mu.Unlock()
			}
			donec.Close()
		})

		// update: signal the loop unless a signal is already pending.
		tla.Select(
			updatec.OnSend(struct{}{}, func() {}),
			tla.Default(func() {}),
		)

		// stop
		mu.Lock()
		updatec.Close()
		if fixed {
			mu.Unlock()
			donec.Recv()
			return
		}
		donec.Recv()
		mu.Unlock()
	}
}
