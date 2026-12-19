// Package grpc1353 models a deadlock between grpc-go's round-robin balancer
// and the client connection's address watcher.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1353
//	Kind:     deadlock (a channel send under a mutex the receiver needs)
//
// The balancer pushed every address update to gRPC over an unbuffered
// channel while holding its mutex. The receiver, lbWatcher, reacts to an
// update by tearing down connections, and tearing one down calls the
// balancer's down callback, which takes the same mutex. If a second update
// was being sent while the first was still being processed, the sender
// waited for the watcher and the watcher waited for the sender's mutex. The
// fix gives the channel a buffer of one and has the sender discard a stale
// pending update before sending, so the send never blocks.
package grpc1353

import "github.com/cB-Sigma/gotlaplus/tla"

// Model delivers two address updates; each makes the watcher tear down one
// connection.
func Model(fixed bool) func() {
	return func() {
		capacity := 0
		if fixed {
			capacity = 1
		}
		balancerMu := tla.NewMutex("roundRobin.mu")
		connMu := tla.NewMutex("addrConn.mu")
		addrCh := tla.NewChan[int]("addrCh", capacity)

		tla.GoNamed("watchAddrUpdates", func() {
			for update := range 2 {
				balancerMu.Lock()
				if fixed {
					tla.Select(
						addrCh.OnRecv(func(int, bool) {}),
						tla.Default(func() {}),
					)
				}
				addrCh.Send(update)
				balancerMu.Unlock()
			}
			// Balancer.Close
			balancerMu.Lock()
			addrCh.Close()
			balancerMu.Unlock()
		})

		tla.GoNamed("lbWatcher", func() {
			for range addrCh.All() {
				// addrConn.tearDown, which calls the balancer's
				// down callback.
				connMu.Lock()
				balancerMu.Lock()
				balancerMu.Unlock()
				connMu.Unlock()
			}
		})
	}
}
