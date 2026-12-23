// grpc1688 reproduces a data race that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1688
//
// ccBalancerWrapper keeps the sub-connections a balancer has created in a
// map. NewSubConn, which a balancer may call from any of its goroutines,
// changed the map without a lock. When the client connection is closed, the
// wrapper's watcher goroutine walks the same map to tear every
// sub-connection down, and that walk could overlap an insert. The fix guards
// the map with a read-write mutex.
//
// want: ok
package main

import "sync"

type acBalancerWrapper struct {
	down bool
}

type ccBalancerWrapper struct {
	done     chan struct{}
	mu       sync.RWMutex
	subConns map[*acBalancerWrapper]struct{}
}

func (ccb *ccBalancerWrapper) watcher() {
	<-ccb.done
	// The balancer is closed; remove every remaining sub-connection.
	ccb.mu.RLock()
	for acbw := range ccb.subConns {
		acbw.down = true
	}
	ccb.mu.RUnlock()
}

func (ccb *ccBalancerWrapper) NewSubConn() *acBalancerWrapper {
	acbw := &acBalancerWrapper{}
	ccb.mu.Lock()
	ccb.subConns[acbw] = struct{}{}
	ccb.mu.Unlock()
	return acbw
}

func (ccb *ccBalancerWrapper) close() {
	close(ccb.done)
}

func main() {
	ccb := &ccBalancerWrapper{
		done:     make(chan struct{}),
		subConns: make(map[*acBalancerWrapper]struct{}),
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		ccb.watcher()
	}()
	go func() {
		defer wg.Done()
		// A balancer goroutine is still adding a sub-connection.
		ccb.NewSubConn()
	}()
	// ClientConn.Close
	ccb.close()
	wg.Wait()
}
