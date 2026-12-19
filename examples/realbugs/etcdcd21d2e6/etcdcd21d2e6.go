// Package etcdcd21d2e6 models a deadlock when closing an etcd v3 client
// whose connection is broken.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/d21d2e6624bc5400e52baa45804668f5f9b6a161
//	Kind:     deadlock (waiting for a goroutine while holding the lock it needs)
//
// Client.Close took the client mutex and kept it while it closed the
// watcher, which means waiting for the watcher's goroutine to finish. With
// a broken connection that goroutine is in retryConnection, and
// retryConnection starts by taking the client mutex, so each waited for the
// other. The fix releases the mutex after marking the client closed and
// before closing the watcher; retryConnection then sees the client is
// closed and gives up.
package etcdcd21d2e6

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a client with one watcher goroutine whose stream may break, and
// one call to Close.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("Client.mu")
		closed := tla.NewVar("client closed", false) // c.cancel == nil
		stopc := tla.NewChan[struct{}]("watcher.stopc", 0)
		donec := tla.NewChan[struct{}]("watcher.donec", 0)

		tla.GoNamed("watcher", func() {
			defer donec.Close()
			if streamBroke := tla.Choose(false, true); streamBroke {
				// retryConnection
				mu.Lock()
				gone := closed.Load()
				mu.Unlock()
				if gone {
					return
				}
			}
			stopc.Recv()
		})

		// Client.Close
		mu.Lock()
		closed.Store(true)
		if fixed {
			mu.Unlock()
		}
		// Watcher.Close: ask the goroutine to stop, wait until it has.
		tla.Select(
			stopc.OnSend(struct{}{}, func() {}),
			donec.OnRecv(func(struct{}, bool) {}),
		)
		donec.Recv()
		if !fixed {
			mu.Unlock()
		}
	}
}
