// Package etcd3077 models a data race on start-up fixed in etcd.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/3077
//	Kind:     data race (channel fields created by the goroutine that is being started)
//
// The raft node made its own stopped and done channels as the first thing in
// its run loop. The server loop that started the node uses those two fields
// when it shuts down, and nothing ordered the node's assignments before the
// server's reads. A server stopped right after starting could read the fields
// while they were being written, or see them still nil. The fix creates both
// channels in the server loop before the node's goroutine is started.
package etcd3077

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model starts a server and stops it straight away. With fixed true the
// server loop initialises the raft node's channels itself, as in the
// upstream patch.
func Model(fixed bool) func() {
	return func() {
		// The fields raftNode.stopped and raftNode.done, as plain memory.
		fields := race.New("raftNode.stopped/done")

		stop := tla.NewChan[struct{}]("server.stop", 0)
		done := tla.NewChan[struct{}]("server.done", 0)
		raftStopped := tla.NewChan[struct{}]("raft.stopped", 0)
		raftDone := tla.NewChan[struct{}]("raft.done", 0)

		raftLoop := func() {
			if !fixed {
				fields.Write() // r.stopped = make(...); r.done = make(...)
			}
			fields.Read()
			raftStopped.Recv()
			raftDone.Close()
		}

		tla.GoNamed("server", func() {
			if fixed {
				fields.Write()
			}
			tla.GoNamed("raft", raftLoop)

			stop.Recv()

			// Shutdown: tell the raft node to stop and wait for it.
			fields.Read()
			raftStopped.Send(struct{}{})
			raftDone.Recv()
			done.Close()
		})

		// Stop.
		stop.Send(struct{}{})
		done.Recv()
	}
}
