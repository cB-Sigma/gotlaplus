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
// run.
//
// want: deadlock
package main

import "sync"

type token struct{}

type Breaker struct {
	pendingRequests chan token
	activeRequests  chan token
}

func NewBreaker(queueDepth, maxConcurrency int) *Breaker {
	return &Breaker{
		pendingRequests: make(chan token, queueDepth+maxConcurrency),
		activeRequests:  make(chan token, maxConcurrency),
	}
}

// Maybe runs thunk if there is room for it and reports whether it did.
func (b *Breaker) Maybe(thunk func()) bool {
	var t token
	select {
	default:
		// Pending request queue is full.
		return false
	case b.pendingRequests <- t:
		// Wait for an active slot.
		b.activeRequests <- t
		thunk()
		<-b.activeRequests
		<-b.pendingRequests
		return true
	}
}

type request struct {
	lock     *sync.Mutex
	accepted chan bool
}

func (b *Breaker) concurrentRequest() request {
	r := request{lock: new(sync.Mutex), accepted: make(chan bool, 1)}
	r.lock.Lock()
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
