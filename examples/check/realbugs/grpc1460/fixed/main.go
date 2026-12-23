// grpc1460 reproduces a deadlock that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1460
//
// The awakenKeepalive channel has one slot and is meant to be full except
// while the keepalive goroutine is dormant. To go dormant, keepalive empties
// the slot while holding the transport mutex and waits for NewStream to put
// a token in. keepalive consumed that token and the slot stayed empty, so
// the next time it found no active streams it blocked emptying the slot
// again, still holding the mutex, and every later call hung on the mutex.
// The fix has NewStream send a second token after the wake-up so the slot is
// full again.
//
// want: ok
package main

import "sync"

type http2Client struct {
	mu              sync.Mutex
	activeStreams   int
	awakenKeepalive chan struct{}
	shutdownChan    chan struct{}
}

func (t *http2Client) keepalive() {
	// Each iteration is one firing of the keepalive timer.
	for i := 0; i < 2; i++ {
		t.mu.Lock()
		if t.activeStreams > 0 {
			t.mu.Unlock()
			continue
		}
		// Go dormant: make awakenKeepalive writable.
		<-t.awakenKeepalive
		t.mu.Unlock()
		select {
		case <-t.awakenKeepalive:
		case <-t.shutdownChan:
			return
		}
	}
}

func (t *http2Client) NewStream() {
	t.mu.Lock()
	t.activeStreams++
	if t.activeStreams == 1 {
		select {
		case t.awakenKeepalive <- struct{}{}:
			// Fill the slot again once keepalive took the wake-up.
			t.awakenKeepalive <- struct{}{}
		default:
		}
	}
	t.mu.Unlock()
}

func (t *http2Client) CloseStream() {
	t.mu.Lock()
	t.activeStreams--
	t.mu.Unlock()
}

func (t *http2Client) Close() {
	t.mu.Lock()
	close(t.shutdownChan)
	t.mu.Unlock()
}

func main() {
	t := &http2Client{
		awakenKeepalive: make(chan struct{}, 1),
		shutdownChan:    make(chan struct{}),
	}
	t.awakenKeepalive <- struct{}{} // starts full
	go t.keepalive()
	for i := 0; i < 2; i++ {
		t.NewStream()
		t.CloseStream()
	}
	t.Close()
}
