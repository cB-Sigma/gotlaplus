// Package grpc1460 models a deadlock in grpc-go's client keepalive.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1460
//	Kind:     deadlock (a channel receive while holding a mutex)
//
// The awakenKeepalive channel has one slot and is meant to be full except
// while the keepalive goroutine is dormant. To go dormant, keepalive empties
// the slot while holding the transport mutex and then waits for NewStream to
// put a token in. NewStream did that, keepalive consumed the token, and the
// slot stayed empty. The next time keepalive found no active streams it
// tried to empty the slot again, still holding the mutex, and blocked for
// ever, and every later NewStream or Close then hung on the mutex. The fix
// has NewStream send a second token after the wake-up so the slot is full
// again.
package grpc1460

import "github.com/cB-Sigma/gotlaplus/tla"

// Model opens and closes a stream twice while keepalive checks for idleness
// twice.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("transport.mu")
		activeStreams := tla.NewVar("activeStreams", 0)
		shutdown := tla.NewChan[struct{}]("shutdownChan", 0)
		awaken := tla.NewChan[struct{}]("awakenKeepalive", 1)
		awaken.Send(struct{}{}) // starts full

		tla.GoNamed("keepalive", func() {
			// Each iteration is one firing of the keepalive timer.
			for range 2 {
				mu.Lock()
				if activeStreams.Load() > 0 {
					mu.Unlock()
					continue
				}
				// Go dormant: make the channel writable.
				awaken.Recv()
				mu.Unlock()
				quit := false
				tla.Select(
					awaken.OnRecv(func(struct{}, bool) {}),
					shutdown.OnRecv(func(struct{}, bool) { quit = true }),
				)
				if quit {
					return
				}
			}
		})

		newStream := func() {
			mu.Lock()
			if activeStreams.Update(func(n int) int { return n + 1 }) == 1 {
				tla.Select(
					awaken.OnSend(struct{}{}, func() {
						if fixed {
							awaken.Send(struct{}{}) // refill
						}
					}),
					tla.Default(func() {}),
				)
			}
			mu.Unlock()
		}
		closeStream := func() {
			mu.Lock()
			activeStreams.Update(func(n int) int { return n - 1 })
			mu.Unlock()
		}

		for range 2 {
			newStream()
			closeStream()
		}
		shutdown.Close()
	}
}
