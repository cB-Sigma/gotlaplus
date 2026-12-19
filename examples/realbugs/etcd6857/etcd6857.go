// Package etcd6857 models a hang in raft's Node.Status after Stop.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/6857
//	Kind:     goroutine leak (a send to an event loop that has exited)
//
// Status hands a reply channel to the node's event loop and waits for the
// answer. Once the node has been stopped the loop is gone, so a Status call
// that arrives afterwards blocks on its send for ever. The fix makes Status
// also watch the node's done channel and return an empty status when it is
// closed.
package etcd6857

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs the node's event loop next to one Status call and one Stop.
func Model(fixed bool) func() {
	return func() {
		statusReq := tla.NewChan[struct{}]("node.status", 0)
		statusReply := tla.NewChan[string]("statusReply", 0)
		stop := tla.NewChan[struct{}]("node.stop", 0)
		done := tla.NewChan[struct{}]("node.done", 0)

		tla.GoNamed("run", func() {
			for running := true; running; {
				tla.Select(
					statusReq.OnRecv(func(struct{}, bool) {
						statusReply.Send("status")
					}),
					stop.OnRecv(func(struct{}, bool) {
						done.Close()
						running = false
					}),
				)
			}
		})

		tla.GoNamed("Status", func() {
			if !fixed {
				statusReq.Send(struct{}{})
				statusReply.Recv()
				return
			}
			tla.Select(
				statusReq.OnSend(struct{}{}, func() { statusReply.Recv() }),
				done.OnRecv(func(struct{}, bool) {}), // stopped: empty status
			)
		})

		tla.GoNamed("Stop", func() {
			tla.Select(
				stop.OnSend(struct{}{}, func() { done.Recv() }),
				done.OnRecv(func(struct{}, bool) {}),
			)
		})
	}
}
