// etcdcd21d2e6 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/d21d2e6624bc5400e52baa45804668f5f9b6a161
//
// Client.Close took the client mutex and kept it while it closed the
// watcher, which means waiting for the watcher's goroutine to finish. With a
// broken connection that goroutine is in retryConnection, which starts by
// taking the client mutex, so each waited for the other. The fix releases
// the mutex after marking the client closed and before closing the watcher.
//
// want: ok
package main

import (
	"math/rand"
	"sync"
)

type Client struct {
	mu     sync.Mutex
	closed bool // upstream: c.cancel == nil
	stopc  chan struct{}
	donec  chan struct{}
}

// retryConnection reports whether the client is still open.
func (c *Client) retryConnection() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed
}

// run is the watcher's goroutine.
func (c *Client) run() {
	defer close(c.donec)
	// The stream may break at any moment.
	if rand.Intn(2) == 0 {
		if !c.retryConnection() {
			return
		}
	}
	<-c.stopc
}

// closeWatcher asks the watcher's goroutine to stop and waits until it has.
func (c *Client) closeWatcher() {
	select {
	case c.stopc <- struct{}{}:
	case <-c.donec:
	}
	<-c.donec
}

func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.closeWatcher()
}

func main() {
	c := &Client{stopc: make(chan struct{}), donec: make(chan struct{})}
	go c.run()
	c.Close()
}
