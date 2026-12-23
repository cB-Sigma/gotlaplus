// grpc1546 reproduces a double close that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1546
//
// WriteStatus in the http.Handler based server transport checked a
// streamDone flag under a mutex, handed the status to the handler goroutine
// through the writes channel, closed that channel and only then set
// streamDone. Two calls at the same time, which happens when two SendMsg
// calls on one stream both fail, could both see the flag unset, and the
// second then sent on or closed a channel the first had already closed.
// The fix sets streamDone in the same critical section as the check.
//
// want: ok
package main

import "sync"

type serverHandlerTransport struct {
	mu         sync.Mutex
	streamDone bool
	writes     chan func()
}

func (ht *serverHandlerTransport) do(fn func()) {
	ht.writes <- fn
}

func (ht *serverHandlerTransport) WriteStatus() {
	ht.mu.Lock()
	if ht.streamDone {
		ht.mu.Unlock()
		return
	}
	ht.streamDone = true
	ht.mu.Unlock()

	ht.do(func() {
		// Write the status and the trailers.
	})
	close(ht.writes)
}

// runStream is the handler goroutine: it runs what it is given until the
// channel is closed.
func (ht *serverHandlerTransport) runStream() {
	for fn := range ht.writes {
		fn()
	}
}

func main() {
	ht := &serverHandlerTransport{writes: make(chan func())}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		ht.runStream()
	}()
	// Two SendMsg calls fail and each writes the status.
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			ht.WriteStatus()
		}()
	}
	wg.Wait()
}
