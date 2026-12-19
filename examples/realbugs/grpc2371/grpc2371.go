// Package grpc2371 models a nil pointer dereference fixed in gRPC-Go.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/2371
//	Kind:     panic (nil pointer after an order violation)
//
// ClientConn.Close sets the connection's balancer wrapper to nil under the
// connection's mutex. The resolver's watcher goroutine can deliver a service
// config at the same moment; handleServiceConfig took the same mutex and then
// called into the balancer wrapper without asking whether the connection had
// been closed in the meantime. If Close got the mutex first the call went
// through a nil pointer. The fix checks for a closed connection (conns is
// nil) right after taking the mutex and returns.
package grpc2371

import "github.com/cB-Sigma/gotlaplus/tla"

type balancerWrapper struct {
	policy string
}

// handleResolvedAddrs replaces any pending resolver update with a new one.
func (b *balancerWrapper) handleResolvedAddrs(updates *tla.Chan[string]) {
	policy := b.policy
	tla.Select(
		updates.OnRecv(func(string, bool) {}),
		tla.Default(func() {}),
	)
	updates.Send(policy)
}

// Model dials, then closes the connection while the resolver reports a
// service config. With fixed true handleServiceConfig returns early on a
// closed connection.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("cc.mu")
		closed := tla.NewVar("cc.conns == nil", false)
		wrapper := tla.NewVar("cc.balancerWrapper", &balancerWrapper{policy: "round_robin"})
		updates := tla.NewChan[string]("resolverUpdateCh", 1)

		var wg tla.WaitGroup
		wg.Go(func() { // resolver watcher: handleServiceConfig
			mu.Lock()
			defer mu.Unlock()
			if fixed && closed.Load() {
				return
			}
			wrapper.Load().handleResolvedAddrs(updates)
		})
		wg.Go(func() { // Close
			mu.Lock()
			closed.Store(true)
			wrapper.Store(nil)
			mu.Unlock()
		})
		wg.Wait()
	}
}
