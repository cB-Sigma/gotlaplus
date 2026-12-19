// Package grpc1424 models a goroutine leak in grpc-go's DialContext.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1424
//	Kind:     goroutine leak (waiting on a channel that is never closed)
//
// A blocking dial starts lbWatcher and waits on a done channel that
// lbWatcher closes after the first successful connection. If the balancer's
// notify channel was closed before any connection had been made, lbWatcher
// left its loop and returned without closing the done channel, and the
// goroutine waiting on it stayed for ever. The fix closes the done channel
// when lbWatcher returns, if that has not happened yet.
package grpc1424

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a blocking dial whose balancer may or may not report an address
// before it shuts down.
func Model(fixed bool) func() {
	return func() {
		notify := tla.NewChan[string]("balancer.Notify", 0)
		connected := tla.NewChan[struct{}]("doneChan", 0)

		tla.GoNamed("dial", func() {
			tla.GoNamed("lbWatcher", func() {
				signalled := false // doneChan == nil upstream
				for range notify.All() {
					// A connection to the address was set up.
					if !signalled {
						connected.Close()
						signalled = true
					}
				}
				if fixed && !signalled {
					connected.Close()
				}
			})
			connected.Recv()
		})

		// The balancer: maybe one address, then it closes.
		if tla.Choose(false, true) {
			notify.Send("10.0.0.1")
		}
		notify.Close()
	}
}
