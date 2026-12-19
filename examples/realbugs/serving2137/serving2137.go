// Package serving2137 models a deadlock in the tests of Knative Serving's
// request breaker.
//
//	Upstream: https://github.com/knative/serving/pull/2137
//	Kind:     deadlock (a test that assumed goroutines start in order)
//
// The breaker tests issue requests one after another, each in its own
// goroutine and each parked on a mutex the test holds, and then release them
// in the order they were issued. The helper only waited for each goroutine to
// start, not for it to reach the breaker. If the second request got in first
// it took the only active slot and parked on its mutex, the first request
// queued behind it, and the test, having released the first mutex, waited for
// a request that could not run. The fix makes the helper wait until the
// request has actually been admitted, queued or rejected before returning.
package serving2137

import "github.com/cB-Sigma/gotlaplus/tla"

type token struct{}

// slots is one of the breaker's two channels. The upstream fix polls
// len(channel) until it reaches an expected size; grew lets the model wait
// for that without a busy loop.
type slots struct {
	ch   *tla.Chan[token]
	grew *tla.Chan[struct{}]
}

func newSlots(name string, capacity int) *slots {
	return &slots{
		ch:   tla.NewChan[token](name, capacity),
		grew: tla.NewChan[struct{}](name+" grew", 2),
	}
}

func (s *slots) acquire() {
	s.ch.Send(token{})
	s.grew.Send(struct{}{})
}

func (s *slots) waitForLen(size int) {
	for s.ch.Len() != size {
		s.grew.Recv()
	}
}

type request struct {
	lock     *tla.Mutex
	accepted *tla.Chan[bool]
}

// Model is the two-request core of the breaker tests, on a breaker with one
// active slot and a queue of one. With fixed true concurrentRequest waits for
// each request to reach its place.
func Model(fixed bool) func() {
	return func() {
		const queueDepth, maxConcurrency = 1, 1
		pending := newSlots("pendingRequests", queueDepth+maxConcurrency)
		active := newSlots("activeRequests", maxConcurrency)

		// maybe is Breaker.Maybe: run thunk if there is room, else refuse.
		maybe := func(thunk func()) bool {
			queued := false
			tla.Select(
				pending.ch.OnSend(token{}, func() { queued = true }),
				tla.Default(func() {}),
			)
			if !queued {
				return false
			}
			pending.grew.Send(struct{}{})
			active.acquire()
			thunk()
			active.ch.Recv()
			pending.ch.Recv()
			return true
		}

		concurrentRequest := func(name string) request {
			r := request{
				lock:     tla.NewMutex(name + ".lock"),
				accepted: tla.NewChan[bool](name+".accepted", 1),
			}
			r.lock.Lock()

			// What should happen to this request, given the ones before it.
			waitUntilPlaced := func() {}
			if fixed {
				if n := active.ch.Len(); n < active.ch.Cap() {
					waitUntilPlaced = func() { active.waitForLen(n + 1) }
				} else if n := pending.ch.Len(); n < pending.ch.Cap() {
					waitUntilPlaced = func() { pending.waitForLen(n + 1) }
				} else {
					waitUntilPlaced = func() { r.accepted.Send(r.recvAccepted()) }
				}
			}

			start := tla.NewWaitGroup(name + ".start")
			start.Add(1)
			tla.GoNamed(name, func() {
				start.Done()
				ok := maybe(func() {
					r.lock.Lock() // parked until the test unlocks
					r.lock.Unlock()
				})
				r.accepted.Send(ok)
			})
			start.Wait()
			waitUntilPlaced()
			return r
		}

		requests := []request{
			concurrentRequest("request1"),
			concurrentRequest("request2"),
		}

		// unlockAll: let each request finish, in the order they were made.
		for _, r := range requests {
			r.lock.Unlock()
			// Read the outcome and put it back for later inspection.
			r.accepted.Send(r.recvAccepted())
		}
	}
}

func (r request) recvAccepted() bool {
	ok, _ := r.accepted.Recv()
	return ok
}
