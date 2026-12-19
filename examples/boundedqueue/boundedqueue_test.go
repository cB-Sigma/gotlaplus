// Package boundedqueue models a blocking queue built on a mutex and a single
// condition variable shared by producers and consumers.
//
// The well-known bug: Put and Get wake a waiter with Signal. A consumer's
// Signal, meant for a producer, can wake another consumer instead; that
// consumer finds the queue still empty and waits again, and the wakeup is
// lost. With enough producers and consumers everyone ends up asleep. Using
// Broadcast fixes it.
package boundedqueue

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

type queue struct {
	mu        *tla.Mutex
	cond      *tla.Cond
	items     *tla.Var[[]int]
	capacity  int
	broadcast bool
}

func newQueue(capacity int, broadcast bool) *queue {
	q := &queue{mu: tla.NewMutex("mu"), items: tla.NewVar("items", []int{}), capacity: capacity, broadcast: broadcast}
	q.cond = tla.NewCond("changed", q.mu)
	return q
}

func (q *queue) wake() {
	if q.broadcast {
		q.cond.Broadcast()
	} else {
		q.cond.Signal()
	}
}

func (q *queue) Put(v int) {
	q.mu.Lock()
	for len(q.items.Load()) == q.capacity {
		q.cond.Wait()
	}
	q.items.Store(append(q.items.Load(), v))
	q.wake()
	q.mu.Unlock()
}

func (q *queue) Get() int {
	q.mu.Lock()
	for len(q.items.Load()) == 0 {
		q.cond.Wait()
	}
	items := q.items.Load()
	q.items.Store(items[1:])
	q.wake()
	q.mu.Unlock()
	return items[0]
}

// Model runs producers and consumers against a queue of the given capacity.
// Each producer puts perProducer items; the consumers take them all.
func Model(producers, consumers, capacity, perProducer int, broadcast bool) func() {
	return func() {
		q := newQueue(capacity, broadcast)
		tla.Invariant("queue never exceeds its capacity", func() bool { return len(q.items.Load()) <= capacity })

		total := producers * perProducer
		var wg tla.WaitGroup
		for p := 0; p < producers; p++ {
			wg.Go(func() {
				for i := 0; i < perProducer; i++ {
					q.Put(p*100 + i)
				}
			})
		}
		// Split the items between the consumers.
		for c := 0; c < consumers; c++ {
			share := total / consumers
			if c < total%consumers {
				share++
			}
			wg.Go(func() {
				for i := 0; i < share; i++ {
					q.Get()
				}
			})
		}
		wg.Wait()
	}
}

// One producer and two consumers are enough: a consumer's Signal can wake
// the other consumer instead of the producer.
func TestSignalDeadlocks(t *testing.T) {
	res := tla.Run(Model(1, 2, 1, 2, false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected a deadlock, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestBroadcastIsCorrect(t *testing.T) {
	res := tla.Check(t, Model(1, 2, 1, 2, true))
	t.Logf("%d states, %d executions, %v", res.States, res.Transitions, res.Elapsed)
}

// With one producer and one consumer Signal cannot wake the wrong side.
func TestSignalIsEnoughForOneProducerOneConsumer(t *testing.T) {
	tla.Check(t, Model(1, 1, 1, 2, false))
}
