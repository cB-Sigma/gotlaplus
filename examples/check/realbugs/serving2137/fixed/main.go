// serving2137 reproduces a deadlock that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/2137
//
// The breaker tests issue requests one after another, each in its own
// goroutine and each parked on a mutex the test holds, and then release them
// in the order they were issued. The helper only waited for each goroutine to
// start, not for it to reach the breaker. If the second request got in first
// it took the only active slot, the first request queued behind it, and the
// test, having released the first mutex, waited for a request that could not
// run. The fix makes the helper wait until the request has actually been
// admitted, queued or rejected before it returns.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
	"time"
)

type token struct{}

// queue is one of the breaker's two channels. The upstream fix polls
// len(channel); size keeps that number where the test helper can read it.
type queue struct {
	ch       chan token
	capacity int32
	size     int32
}

func newQueue(capacity int) *queue {
	return &queue{ch: make(chan token, capacity), capacity: int32(capacity)}
}

func (q *queue) acquire() {
	q.ch <- token{}
	atomic.AddInt32(&q.size, 1)
}

func (q *queue) release() {
	atomic.AddInt32(&q.size, -1)
	<-q.ch
}

func (q *queue) len() int32 { return atomic.LoadInt32(&q.size) }

type Breaker struct {
	pendingRequests *queue
	activeRequests  *queue
}

func NewBreaker(queueDepth, maxConcurrency int) *Breaker {
	return &Breaker{
		pendingRequests: newQueue(queueDepth + maxConcurrency),
		activeRequests:  newQueue(maxConcurrency),
	}
}

// Maybe runs thunk if there is room for it and reports whether it did.
func (b *Breaker) Maybe(thunk func()) bool {
	var t token
	select {
	default:
		// Pending request queue is full.
		return false
	case b.pendingRequests.ch <- t:
		atomic.AddInt32(&b.pendingRequests.size, 1)
		// Wait for an active slot.
		b.activeRequests.acquire()
		thunk()
		b.activeRequests.release()
		b.pendingRequests.release()
		return true
	}
}

type request struct {
	lock     *sync.Mutex
	accepted chan bool
}

// waitForQueue polls until the queue holds size tokens.
func waitForQueue(q *queue, size int32) {
	for q.len() != size {
		time.Sleep(time.Millisecond)
	}
}

func (b *Breaker) concurrentRequest() request {
	r := request{lock: new(sync.Mutex), accepted: make(chan bool, 1)}
	r.lock.Lock()

	// What should happen to this request, given the ones before it.
	var wait func()
	if n := b.activeRequests.len(); n < b.activeRequests.capacity {
		// Expect the request to be performed.
		wait = func() { waitForQueue(b.activeRequests, n+1) }
	} else if n := b.pendingRequests.len(); n < b.pendingRequests.capacity {
		// Expect the request to be queued.
		wait = func() { waitForQueue(b.pendingRequests, n+1) }
	} else {
		// Expect the request to be rejected.
		wait = func() {
			ok := <-r.accepted
			r.accepted <- ok
		}
	}

	var start sync.WaitGroup
	start.Add(1)
	go func() {
		start.Done()
		ok := b.Maybe(func() {
			r.lock.Lock() // Will block on locked mutex.
			r.lock.Unlock()
		})
		r.accepted <- ok
	}()
	start.Wait() // Ensure that the go func has had a chance to execute.
	wait()
	return r
}

func unlockAll(requests []request) {
	for _, r := range requests {
		r.lock.Unlock()
		// Read the outcome and put it back for later inspection.
		ok := <-r.accepted
		r.accepted <- ok
	}
}

func main() {
	b := NewBreaker(1, 1)
	r1 := b.concurrentRequest()
	r2 := b.concurrentRequest()
	unlockAll([]request{r1, r2})
}
