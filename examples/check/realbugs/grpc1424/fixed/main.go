// grpc1424 reproduces a goroutine leak that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1424
//
// A blocking dial starts lbWatcher and waits on a done channel that
// lbWatcher closes after the first successful connection. If the balancer's
// notify channel was closed before any connection had been made, lbWatcher
// left its loop and returned without closing the done channel, and the
// goroutine waiting on it stayed for ever. The fix closes the done channel
// when lbWatcher returns, if that has not happened yet.
//
// want: ok
package main

import "math/rand"

type ClientConn struct {
	notify chan []string // the balancer's Notify channel
}

func (cc *ClientConn) lbWatcher(doneChan chan struct{}) {
	defer func() {
		if doneChan != nil {
			close(doneChan)
		}
	}()
	for range cc.notify {
		// A connection to the address was set up.
		if doneChan != nil {
			close(doneChan)
			doneChan = nil
		}
	}
}

func DialContext(cc *ClientConn) {
	waitC := make(chan struct{})
	go cc.lbWatcher(waitC)
	<-waitC
}

func main() {
	cc := &ClientConn{notify: make(chan []string)}
	go DialContext(cc)

	// The balancer reports one address or none, and then shuts down.
	if rand.Intn(2) == 0 {
		cc.notify <- []string{"10.0.0.1"}
	}
	close(cc.notify)
}
