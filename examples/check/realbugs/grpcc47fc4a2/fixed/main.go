// grpcc47fc4a2 reproduces a goroutine leak that was fixed in grpc-go.
//
// Upstream: https://github.com/grpc/grpc-go/commit/47fc4a2936669af9ec8f851be845f2d4c7bcca18
//
// Every client stream started a goroutine that waited for the stream's
// context to be done and then closed the transport stream. When the
// connection failed instead, the RPC ended with an error and callers
// commonly never cancelled the context, so that goroutine stayed for ever.
// The fix makes the goroutine also wait on the transport's error channel and
// simply exit when it fires.
//
// want: ok
package main

import (
	"context"
	"math/rand"
)

type Stream struct {
	closed bool
}

type ClientTransport struct {
	errorChan chan struct{}
}

// Error returns a channel that is closed when the connection breaks.
func (t *ClientTransport) Error() <-chan struct{} {
	return t.errorChan
}

func (t *ClientTransport) CloseStream(s *Stream) {
	s.closed = true
}

type clientStream struct {
	t *ClientTransport
	s *Stream
}

func NewClientStream(ctx context.Context, t *ClientTransport) *clientStream {
	cs := &clientStream{t: t, s: &Stream{}}
	go func() {
		select {
		case <-cs.t.Error():
		case <-ctx.Done():
			cs.t.CloseStream(cs.s)
		}
	}()
	return cs
}

type call struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func main() {
	t := &ClientTransport{errorChan: make(chan struct{})}
	c := &call{}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	NewClientStream(c.ctx, t)

	// The connection either breaks or the RPC runs to its end.
	if rand.Intn(2) == 0 {
		// The transport tells everyone listening. The caller sees its RPC
		// fail and moves on without cancelling the context.
		close(t.errorChan)
		return
	}
	// The caller is done with the stream and cancels the context.
	c.cancel()
}
