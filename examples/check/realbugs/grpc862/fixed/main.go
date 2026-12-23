// grpc862 reproduces a goroutine leak that was fixed in grpc-go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/862
//
// DialContext builds the ClientConn, starts a goroutine that keeps trying to
// connect until the ClientConn's context is cancelled, and waits for the
// first connection. When the caller's context ended first it returned nil
// and an error without closing the ClientConn, so the connecting goroutine
// could never stop and the caller had nothing to close. The fix closes the
// ClientConn whenever DialContext returns an error.
//
// want: ok
package main

import (
	"context"
	"math/rand"
	"time"
)

type ClientConn struct {
	ctx    context.Context
	cancel context.CancelFunc
	ready  chan struct{}
}

// resetTransport connects, and reconnects, until the ClientConn is closed.
func (cc *ClientConn) resetTransport() {
	// The first attempt either succeeds or keeps backing off.
	if rand.Intn(2) == 0 {
		cc.ready <- struct{}{}
	}
	<-cc.ctx.Done()
}

func (cc *ClientConn) Close() {
	cc.cancel()
}

func DialContext(ctx context.Context) (*ClientConn, error) {
	cc := &ClientConn{ready: make(chan struct{}, 1)}
	cc.ctx, cc.cancel = context.WithCancel(context.Background())
	go cc.resetTransport()
	select {
	case <-ctx.Done():
		cc.Close()
		return nil, ctx.Err()
	case <-cc.ready:
		return cc, nil
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cc, err := DialContext(ctx)
	if err != nil {
		return
	}
	cc.Close()
}
