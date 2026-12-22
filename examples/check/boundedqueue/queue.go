// A blocking queue with one condition variable for both "not full" and
// "not empty". Signal wakes one waiter, which can be
// the wrong kind, and then everyone sleeps.
package main

import "sync"

type Queue struct {
	mu       sync.Mutex
	changed  *sync.Cond
	items    []int
	capacity int
}

func NewQueue(capacity int) *Queue {
	q := &Queue{capacity: capacity}
	q.changed = sync.NewCond(&q.mu)
	return q
}

func (q *Queue) Put(v int) {
	q.mu.Lock()
	for len(q.items) == q.capacity {
		q.changed.Wait()
	}
	q.items = append(q.items, v)
	q.changed.Signal()
	q.mu.Unlock()
}

func (q *Queue) Get() int {
	q.mu.Lock()
	for len(q.items) == 0 {
		q.changed.Wait()
	}
	v := q.items[0]
	q.items = q.items[1:]
	q.changed.Signal()
	q.mu.Unlock()
	return v
}

var q = NewQueue(1)

// WithinCapacity must hold at every moment.
func WithinCapacity() bool { return len(q.items) <= q.capacity }

func main() {
	var wg sync.WaitGroup
	// One producer puts two items; two consumers take one each.
	wg.Add(3)
	go func() {
		defer wg.Done()
		q.Put(1)
		q.Put(2)
	}()
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			q.Get()
		}()
	}
	wg.Wait()
}
