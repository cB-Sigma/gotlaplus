// grpc3017 reproduces a deadlock that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/3017
//
// Removing a sub-connection in grpclb parks it in a cache and starts a timer
// that deletes it for good. Asking for the same address again cancels the
// timer, and if the timer has already fired it sets an abort flag instead.
// The timer callback took the cache mutex, saw the abort flag and returned
// without unlocking, so the next call on the cache blocked for ever. The fix
// defers the unlock in the callback.
//
// want: ok
package main

import (
	"sync"
	"time"
)

type subConnCacheEntry struct {
	cancel        func()
	abortDeleting bool
}

type lbCacheClientConn struct {
	mu           sync.Mutex
	timeout      time.Duration
	subConnCache map[string]*subConnCacheEntry
}

func (ccc *lbCacheClientConn) NewSubConn(addr string) {
	ccc.mu.Lock()
	defer ccc.mu.Unlock()
	if entry, ok := ccc.subConnCache[addr]; ok {
		entry.cancel()
		delete(ccc.subConnCache, addr)
	}
}

func (ccc *lbCacheClientConn) RemoveSubConn(addr string) {
	ccc.mu.Lock()
	defer ccc.mu.Unlock()
	entry := &subConnCacheEntry{}
	ccc.subConnCache[addr] = entry

	timer := time.AfterFunc(ccc.timeout, func() {
		ccc.mu.Lock()
		defer ccc.mu.Unlock()
		if entry.abortDeleting {
			return
		}
		delete(ccc.subConnCache, addr)
	})
	entry.cancel = func() {
		if !timer.Stop() {
			// The timer has fired: tell its callback to do nothing.
			entry.abortDeleting = true
		}
	}
}

func main() {
	ccc := &lbCacheClientConn{
		timeout:      time.Second,
		subConnCache: make(map[string]*subConnCacheEntry),
	}
	for i := 0; i < 2; i++ {
		ccc.RemoveSubConn("10.0.0.1")
		ccc.NewSubConn("10.0.0.1")
	}
}
