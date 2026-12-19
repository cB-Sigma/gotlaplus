// Package etcdcb7cf238 models a deadlock in etcd's raftexample.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/b7cf2385e6874d07f32f183007e50f4448b7e3a2
//	Kind:     deadlock (one loop both feeds and drains the same state machine)
//
// raftexample served client proposals and raft's Ready updates from a single
// select loop. Propose blocks until the raft node accepts the proposal, and
// a node without a leader accepts none: it only offers Ready, and it needs
// those Readys handled to get a leader elected. If the loop picked up a
// proposal first it blocked in Propose and stopped reading Ready, while the
// node was blocked writing Ready and never looked at proposals. The fix
// moves proposing into its own goroutine so the loop keeps draining Ready.
package etcdcb7cf238

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a client with one proposal, a raft node that has no leader until
// its first Ready has been processed, and the serveChannels loop.
func Model(fixed bool) func() {
	return func() {
		proposeC := tla.NewChan[string]("proposeC", 0)
		propc := tla.NewChan[string]("raft propc", 0)
		readyc := tla.NewChan[string]("raft readyc", 0)

		tla.GoNamed("client", func() {
			proposeC.Send("put k v")
		})

		tla.GoNamed("raft node", func() {
			// No leader: proposals are not accepted, only Ready is
			// offered. Once the election messages in that Ready have
			// been handled there is a leader.
			readyc.Send("election")
			propc.Recv()
		})

		// propose is node.Propose: it returns once raft took the entry.
		propose := func(p string) { propc.Send(p) }

		if fixed {
			tla.GoNamed("proposals", func() {
				p, _ := proposeC.Recv()
				propose(p)
			})
			readyc.Recv()
			return
		}
		// One proposal and one Ready to handle, in whichever order the
		// select happens to take them.
		for i := 0; i < 2; i++ {
			tla.Select(
				proposeC.OnRecv(func(p string, _ bool) { propose(p) }),
				readyc.OnRecv(func(string, bool) {}),
			)
		}
	}
}
