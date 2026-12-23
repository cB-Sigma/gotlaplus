// grpc2371 reproduces a nil pointer dereference that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/2371
//
// ClientConn.Close sets the connection's balancer wrapper to nil under the
// connection's mutex. The resolver's watcher goroutine can deliver a service
// config at the same moment; handleServiceConfig took the same mutex and
// then called into the balancer wrapper without asking whether the
// connection had been closed in the meantime. The fix checks for a closed
// connection (conns is nil) right after taking the mutex and returns.
//
// want: ok
package main

import "sync"

type ccBalancerWrapper struct {
	resolverUpdateCh chan string
}

// handleResolvedAddrs replaces any pending resolver update with a new one.
func (ccb *ccBalancerWrapper) handleResolvedAddrs(addrs string) {
	select {
	case <-ccb.resolverUpdateCh:
	default:
	}
	ccb.resolverUpdateCh <- addrs
}

type ClientConn struct {
	mu              sync.Mutex
	conns           map[string]bool
	balancerWrapper *ccBalancerWrapper
}

func (cc *ClientConn) handleServiceConfig(js string) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	if cc.conns == nil {
		return
	}
	cc.balancerWrapper.handleResolvedAddrs(js)
}

func (cc *ClientConn) Close() {
	cc.mu.Lock()
	cc.conns = nil
	cc.balancerWrapper = nil
	cc.mu.Unlock()
}

func main() {
	cc := &ClientConn{
		conns:           map[string]bool{},
		balancerWrapper: &ccBalancerWrapper{resolverUpdateCh: make(chan string, 1)},
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// The resolver's watcher reports a service config.
		cc.handleServiceConfig("round_robin")
	}()
	go func() {
		defer wg.Done()
		cc.Close()
	}()
	wg.Wait()
}
