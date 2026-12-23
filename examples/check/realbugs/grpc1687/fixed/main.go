// grpc1687 reproduces a send on a closed channel that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1687
//
// The handler-based server transport queues every write as a function on its
// writes channel, and WriteStatus closes that channel once the status is
// queued. The transport's closed channel, which tells later writers to give
// up, was only closed afterwards by the HTTP handler. A Write that followed
// WriteStatus still saw the transport as open and sent on the closed writes
// channel. The fix makes WriteStatus close the transport itself, before it
// closes writes, and serialises WriteStatus calls with a mutex.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

var ErrConnClosing = errors.New("transport is closing")

type serverHandlerTransport struct {
	closeOnce     sync.Once
	closedCh      chan struct{}
	writes        chan func()
	writeStatusMu sync.Mutex
}

func (ht *serverHandlerTransport) Close() {
	ht.closeOnce.Do(func() { close(ht.closedCh) })
}

// do hands a write to the goroutine serving the HTTP request.
func (ht *serverHandlerTransport) do(fn func()) error {
	select {
	case <-ht.closedCh:
		return ErrConnClosing
	default:
	}
	select {
	case ht.writes <- fn:
		return nil
	case <-ht.closedCh:
		return ErrConnClosing
	}
}

func (ht *serverHandlerTransport) WriteStatus() {
	ht.writeStatusMu.Lock()
	defer ht.writeStatusMu.Unlock()
	err := ht.do(func() {
		// Write the status and the trailers.
	})
	if err == nil {
		ht.Close()
		close(ht.writes)
	}
}

func (ht *serverHandlerTransport) Write() error {
	return ht.do(func() {
		// Write the message.
	})
}

// HandleStreams runs queued writes until the stream is finished.
func (ht *serverHandlerTransport) HandleStreams() {
	defer ht.Close()
	for {
		select {
		case fn, ok := <-ht.writes:
			if !ok {
				return
			}
			fn()
		case <-ht.closedCh:
			return
		}
	}
}

func main() {
	ht := &serverHandlerTransport{
		closedCh: make(chan struct{}),
		writes:   make(chan func()),
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// The stream's handler writes a message after the status.
		ht.WriteStatus()
		ht.Write()
	}()
	ht.HandleStreams()
	wg.Wait()
}
