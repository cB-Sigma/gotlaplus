// Package grpc862 models a goroutine leak in grpc-go's DialContext.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/862
//	Kind:     goroutine leak (a retry loop whose context is never cancelled)
//
// DialContext creates the ClientConn, starts a goroutine that keeps trying
// to connect until the ClientConn's context is cancelled, and waits for the
// first connection. When the caller's context ended first, DialContext
// returned nil and an error but never closed the ClientConn it had built, so
// the connecting goroutine could not stop and the caller had nothing to
// close. The fix closes the ClientConn whenever DialContext returns an
// error.
package grpc862

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one DialContext whose caller may cancel before the connection is
// up.
func Model(fixed bool) func() {
	return func() {
		ccDone := tla.NewChan[struct{}]("cc.ctx.Done", 0)
		ready := tla.NewChan[struct{}]("connected", 1)

		tla.GoNamed("resetTransport", func() {
			if tla.Choose(true, false) {
				ready.Send(struct{}{}) // connected on the first try
			}
			// Otherwise it keeps backing off and retrying; either
			// way the goroutine lives until the ClientConn closes.
			ccDone.Recv()
		})

		closeClientConn := func() { ccDone.Close() }

		// DialContext waits for the connection or for the caller's
		// context, which can be cancelled at any moment.
		dialled := false
		if cancelled := tla.Choose(false, true); !cancelled {
			tla.Select(
				ready.OnRecv(func(struct{}, bool) { dialled = true }),
				tla.Default(func() {}), // cancelled while waiting
			)
		}
		if !dialled {
			// DialContext returns (nil, ctx.Err()).
			if fixed {
				closeClientConn()
			}
			return
		}
		// DialContext returned the ClientConn; the caller uses it and
		// closes it.
		closeClientConn()
	}
}
