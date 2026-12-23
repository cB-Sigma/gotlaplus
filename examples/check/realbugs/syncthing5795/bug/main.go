// syncthing5795 reproduces a deadlock that was fixed in Syncthing.
//
// Upstream: https://github.com/syncthing/syncthing/pull/5795
//
// Closing a protocol connection closes the "closed" channel and then waits
// for the dispatcher loop to report that it has stopped. The dispatcher loop
// is also what calls the model's handlers, and a handler may decide to close
// the connection, for example on a bad ClusterConfig. In that case the
// dispatcher was waiting for itself.
//
// want: deadlock
package main

import "sync"

type rawConnection struct {
	inbox                 chan string
	closed                chan struct{}
	closeOnce             sync.Once
	dispatcherLoopStopped chan struct{}
}

func (c *rawConnection) internalClose() {
	c.closeOnce.Do(func() {
		close(c.closed)
		<-c.dispatcherLoopStopped
	})
}

// ClusterConfig is the receiving model's handler: it rejects the config and
// closes the connection.
func (c *rawConnection) ClusterConfig() {
	c.Close()
}

func (c *rawConnection) dispatcherLoop() {
	defer close(c.dispatcherLoopStopped)
	for {
		select {
		case <-c.inbox:
		case <-c.closed:
			return
		}
		c.ClusterConfig()
	}
}

func main() {
	c := &rawConnection{
		inbox:                 make(chan string),
		closed:                make(chan struct{}),
		dispatcherLoopStopped: make(chan struct{}),
	}
	go c.dispatcherLoop()
	c.inbox <- "ClusterConfig"
	<-c.dispatcherLoopStopped
}

func (c *rawConnection) Close() {
	c.internalClose()
}
