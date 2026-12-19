// Package grpc795 models a self-deadlock in grpc-go's Server.GracefulStop.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/795
//	Kind:     deadlock (Lock written where Unlock was meant)
//
// GracefulStop takes the server mutex and returns early if the server is
// already draining. On that early return the code called Lock a second time
// instead of Unlock, so a second GracefulStop blocked on a mutex its own
// goroutine held. The fix is the one-word change to Unlock.
package grpc795

import "github.com/cB-Sigma/gotlaplus/tla"

// Model calls GracefulStop twice on a server that is also serving.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("server.mu")
		drain := tla.NewVar("server.drain", false)

		tla.GoNamed("Serve", func() {
			mu.Lock()
			mu.Unlock()
		})

		gracefulStop := func() {
			mu.Lock()
			if drain.Load() {
				if fixed {
					mu.Unlock()
				} else {
					mu.Lock()
				}
				return
			}
			drain.Store(true)
			mu.Unlock()
		}

		gracefulStop()
		gracefulStop()
	}
}
