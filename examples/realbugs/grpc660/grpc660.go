// Package grpc660 models a goroutine leak in grpc-go's benchmark client.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/660
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// The closed-loop benchmark runs each RPC in its own goroutine, which
// reports the outcome on an unbuffered done channel. The loop that starts
// them waits for either that report or the stop signal. When the stop signal
// won, the loop returned and the RPC goroutine stayed blocked on its send.
// The fix makes the RPC goroutine give up on the send when stop is closed.
package grpc660

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs the closed loop for at most two RPCs and shuts it down at some
// point.
func Model(fixed bool) func() {
	return func() {
		stop := tla.NewChan[struct{}]("bc.stop", 0)
		done := tla.NewChan[bool]("done", 0)

		tla.GoNamed("closedLoop", func() {
			for range 2 {
				tla.GoNamed("rpc", func() {
					ok := tla.Choose(true, false) // did the call succeed?
					if !fixed {
						done.Send(ok)
						return
					}
					tla.Select(
						stop.OnRecv(func(struct{}, bool) {}),
						done.OnSend(ok, func() {}),
					)
				})
				stopped := false
				tla.Select(
					stop.OnRecv(func(struct{}, bool) { stopped = true }),
					done.OnRecv(func(bool, bool) {}),
				)
				if stopped {
					return
				}
			}
		})

		// shutdown
		stop.Close()
	}
}
