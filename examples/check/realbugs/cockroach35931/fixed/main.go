// cockroach35931 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/35931
//
// A DistSQL processor with two inputs was waiting for a row on one of them
// while the other input's channel was full. Cancelling the flow pushed a
// cancellation message into each inbound stream in turn. When the full
// stream came first the push blocked, the stream the processor was reading
// never got its message, and neither side could move.
// The fix pushes each cancellation message from its own goroutine.
//
// want: ok
package main

import (
	"math/rand"
	"sync"
)

const (
	row = iota
	cancelled
)

type RowChannel struct {
	dataChan chan int
}

func (rc *RowChannel) Push(msg int) {
	rc.dataChan <- msg
}

type Flow struct {
	flowRegistry   sync.Mutex
	inboundStreams []*RowChannel
}

func (f *Flow) cancel() {
	f.flowRegistry.Lock()
	receivers := f.inboundStreams
	f.flowRegistry.Unlock()

	for _, receiver := range receivers {
		go func(receiver *RowChannel) {
			receiver.Push(cancelled)
		}(receiver)
	}
}

func main() {
	left := &RowChannel{dataChan: make(chan int, 1)}
	right := &RowChannel{dataChan: make(chan int, 1)}

	// The left input already holds a row the processor has not asked for.
	left.Push(row)

	// Upstream the streams live in a map, so their order is up to the
	// runtime.
	f := &Flow{inboundStreams: []*RowChannel{left, right}}
	if rand.Intn(2) == 0 {
		f.inboundStreams = []*RowChannel{right, left}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		// The processor wants its next row from the right input.
		for msg := range right.dataChan {
			if msg == cancelled {
				break
			}
		}
		// Told to stop, it drains its other input.
		for msg := range left.dataChan {
			if msg == cancelled {
				break
			}
		}
	}()

	f.cancel()
	<-done
}
