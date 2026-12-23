// cockroach35073 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/35073
//
// A DistSQL outbox reads rows from a buffered RowChannel and forwards them
// to another node. Producers may start pushing as soon as the outbox is
// started. If the outbox failed to connect during startup it returned
// before it had arranged to mark the channel as closed by its consumer, so
// a producer that had filled the buffer stayed blocked on its next push.
// The fix defers ConsumerClosed at the very top of the outbox's main loop,
// so every exit path releases the producers.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
	"sync"
	"sync/atomic"
)

const rows = 3

type RowChannel struct {
	dataChan       chan int
	consumerStatus int32
}

func (rc *RowChannel) Push(row int) bool {
	if atomic.LoadInt32(&rc.consumerStatus) != 0 {
		return false
	}
	rc.dataChan <- row
	return true
}

func (rc *RowChannel) ProducerDone() {
	close(rc.dataChan)
}

func (rc *RowChannel) ConsumerClosed() {
	atomic.StoreInt32(&rc.consumerStatus, 1)
	// Take one message out, to release a producer blocked on a full buffer.
	select {
	case <-rc.dataChan:
	default:
	}
}

func dial() error {
	if rand.Intn(2) == 0 {
		return errors.New("connection refused")
	}
	return nil
}

func mainLoop(rc *RowChannel) error {
	defer rc.ConsumerClosed()
	if err := dial(); err != nil {
		return err
	}
	for range rc.dataChan {
		// Forward the row to the remote node.
	}
	return nil
}

func main() {
	rc := &RowChannel{dataChan: make(chan int, 1)}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer rc.ProducerDone()
		for row := 0; row < rows; row++ {
			if !rc.Push(row) {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		_ = mainLoop(rc)
	}()
	wg.Wait()
}
