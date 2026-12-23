// kubernetes88331 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/88331
//
// A running scheduling queue has a background goroutine that pops pods out of
// podBackoffQ once their backoff is over, holding the queue lock. Several
// scheduler tests started such a queue and then inspected its heaps directly
// (Len, Get) without the lock, so a read could overlap a pop.
// The fix takes the queue's read lock around every such inspection in the
// tests.
//
// want: ok
package main

import "sync"

type PriorityQueue struct {
	lock        sync.RWMutex
	podBackoffQ []string
	activeQ     []string
}

// flushBackoffQCompleted pops a pod whose backoff is over.
func (p *PriorityQueue) flushBackoffQCompleted() {
	p.lock.Lock()
	defer p.lock.Unlock()
	if len(p.podBackoffQ) == 0 {
		return
	}
	pod := p.podBackoffQ[0]
	p.podBackoffQ = p.podBackoffQ[1:]
	p.activeQ = append(p.activeQ, pod)
}

func main() {
	q := &PriorityQueue{podBackoffQ: []string{"pod"}}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		q.flushBackoffQCompleted()
	}()

	// The test looks at the backoff heap.
	q.lock.RLock()
	if len(q.podBackoffQ) > 1 {
		panic("unexpected pods in podBackoffQ")
	}
	q.lock.RUnlock()
	wg.Wait()
}
