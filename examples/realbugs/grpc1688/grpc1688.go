// Package grpc1688 models a data race on the sub-connection set of
// grpc-go's balancer wrapper.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1688
//	Kind:     data race (a map iterated while another goroutine inserts)
//
// ccBalancerWrapper keeps the sub-connections a balancer has created in a
// map. NewSubConn and RemoveSubConn, which a balancer may call from any of
// its goroutines, changed the map without a lock. When the client
// connection is closed, the wrapper's watcher goroutine walks the same map
// to tear every sub-connection down, and that walk could overlap an insert
// or a delete. The fix guards the map with a read-write mutex.
package grpc1688

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model closes the wrapper while a balancer goroutine is still adding a
// sub-connection.
func Model(fixed bool) func() {
	return func() {
		subConns := race.New("ccb.subConns")
		mu := tla.NewRWMutex("ccb.mu")
		done := tla.NewChan[struct{}]("ccb.done", 0)

		tla.GoNamed("watcher", func() {
			done.Recv()
			// balancer.Close(), then remove every remaining sub-connection.
			if fixed {
				mu.RLock()
			}
			subConns.Read()
			if fixed {
				mu.RUnlock()
			}
		})

		tla.GoNamed("balancer", func() {
			// NewSubConn
			if fixed {
				mu.Lock()
			}
			subConns.Write()
			if fixed {
				mu.Unlock()
			}
		})

		// ClientConn.Close
		done.Close()
	}
}
