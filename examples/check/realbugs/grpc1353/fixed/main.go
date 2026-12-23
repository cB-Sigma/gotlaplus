// grpc1353 reproduces a deadlock that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1353
//
// The round-robin balancer pushed every address update to gRPC over an
// unbuffered channel while holding its mutex. The receiver, lbWatcher,
// reacts to an update by tearing down connections, which calls the
// balancer's down callback, which takes the same mutex. If a second update
// was being sent while the first was still being processed, the sender
// waited for the watcher and the watcher waited for the sender's mutex.
// The fix gives the channel a buffer of one and has the sender discard a
// stale pending update before sending, so the send never blocks.
//
// want: ok
package main

import "sync"

type roundRobin struct {
	mu     sync.Mutex
	addrCh chan []string
}

func (rr *roundRobin) watchAddrUpdates(addrs []string) {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	select {
	case <-rr.addrCh:
	default:
	}
	rr.addrCh <- addrs
}

// down is the callback gRPC calls when a connection goes away.
func (rr *roundRobin) down() {
	rr.mu.Lock()
	defer rr.mu.Unlock()
}

func (rr *roundRobin) Close() {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	close(rr.addrCh)
}

type addrConn struct {
	mu   sync.Mutex
	down func()
}

func (ac *addrConn) tearDown() {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	ac.down()
}

func lbWatcher(rr *roundRobin) {
	for range rr.addrCh {
		// The update drops an address; its connection is torn down.
		ac := &addrConn{down: rr.down}
		ac.tearDown()
	}
}

func main() {
	rr := &roundRobin{addrCh: make(chan []string, 1)}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		lbWatcher(rr)
	}()
	rr.watchAddrUpdates([]string{"a", "b"})
	rr.watchAddrUpdates([]string{"a"})
	rr.Close()
	wg.Wait()
}
