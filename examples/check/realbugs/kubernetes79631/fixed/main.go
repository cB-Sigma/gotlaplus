// kubernetes79631 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/79631
//
// A scheduling queue starts a goroutine that periodically moves pods whose
// backoff has expired out of podBackoffQ, holding the queue lock. A test put
// pods into the backoff queue and then looked them up in podBackoffQ
// directly, without the lock. With the real clock a backoff could expire
// during the test, and the flush then popped from the heap while the test was
// reading it.
// The fix builds the queue with a fake clock that never advances, so the
// flush only ever peeks at the heap.
//
// want: ok
package main

import (
	"sync"
)

// fakeClock stands still, so no backoff is ever over.
type fakeClock struct{}

func (fakeClock) backoffOver() bool { return false }

type PriorityQueue struct {
	lock        sync.RWMutex
	clock       fakeClock
	podBackoffQ []string
	activeQ     []string
}

func (p *PriorityQueue) AddUnschedulableIfNotPresent(pod string) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.podBackoffQ = append(p.podBackoffQ, pod)
}

// flushBackoffQCompleted moves the pod with the earliest backoff to activeQ
// if its backoff is over.
func (p *PriorityQueue) flushBackoffQCompleted() {
	p.lock.Lock()
	defer p.lock.Unlock()
	if len(p.podBackoffQ) == 0 {
		return
	}
	pod := p.podBackoffQ[0] // peek
	if !p.clock.backoffOver() {
		return
	}
	p.podBackoffQ = p.podBackoffQ[1:] // pop
	p.activeQ = append(p.activeQ, pod)
}

func main() {
	q := &PriorityQueue{}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		q.flushBackoffQCompleted()
	}()

	q.AddUnschedulableIfNotPresent("pod")

	// The test then checks the heap directly.
	if len(q.podBackoffQ) > 1 {
		panic("pod added twice")
	}
	wg.Wait()
}
