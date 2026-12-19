// Package grpcc47fc4a2 models a goroutine leak in grpc-go's NewClientStream.
//
//	Upstream: https://github.com/grpc/grpc-go/commit/47fc4a2936669af9ec8f851be845f2d4c7bcca18
//	Kind:     goroutine leak (waiting on a context nobody cancels)
//
// Every client stream started a goroutine that waited for the stream's
// context to be done and then closed the transport stream. When the
// connection failed instead, the RPC ended with an error and callers
// commonly never cancelled the context, so that goroutine stayed for ever.
// The fix makes the goroutine also wait on the transport's error channel
// and simply exit when it fires.
package grpcc47fc4a2

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one client stream that ends either because the caller cancels
// its context or because the connection breaks.
func Model(fixed bool) func() {
	return func() {
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)
		transportErr := tla.NewChan[struct{}]("t.Error", 0)
		streamClosed := tla.NewVar("transport stream closed", false)

		tla.GoNamed("ctxWatcher", func() {
			closeTransportStream := func() { streamClosed.Store(true) }
			if !fixed {
				ctxDone.Recv()
				closeTransportStream()
				return
			}
			tla.Select(
				transportErr.OnRecv(func(struct{}, bool) {}),
				ctxDone.OnRecv(func(struct{}, bool) { closeTransportStream() }),
			)
		})

		if connectionBroke := tla.Choose(false, true); connectionBroke {
			// The transport reports the error to everyone listening. The
			// caller sees its RPC fail and moves on without cancelling.
			transportErr.Close()
			return
		}
		// The caller is done with the stream and cancels the context.
		ctxDone.Close()
	}
}
