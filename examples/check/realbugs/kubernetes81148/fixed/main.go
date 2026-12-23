// kubernetes81148 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/81148
//
// A scheduler test added a pod to the queue's unschedulable map under the
// queue lock and then reached into the map and back-dated the entry's
// Timestamp without the lock. The queue's periodic
// flushUnschedulableQLeftover goroutine walks that map under the lock and
// reads every Timestamp, so it could read the field while the test was
// writing it.
// The fix builds the PodInfo and sets its Timestamp first, and only then adds
// it to the queue.
//
// want: ok
package main

import "sync"

const unschedulableQTimeInterval = 60

type PodInfo struct {
	Pod       string
	Timestamp int
}

type PriorityQueue struct {
	lock           sync.RWMutex
	now            int
	unschedulableQ map[string]*PodInfo
	activeQ        []string
}

func (p *PriorityQueue) AddUnschedulableIfNotPresent(pInfo *PodInfo) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.unschedulableQ[pInfo.Pod] = pInfo
}

// flushUnschedulableQLeftover moves pods that have waited too long to activeQ.
func (p *PriorityQueue) flushUnschedulableQLeftover() {
	p.lock.Lock()
	defer p.lock.Unlock()
	for _, pInfo := range p.unschedulableQ {
		if p.now-pInfo.Timestamp > unschedulableQTimeInterval {
			p.activeQ = append(p.activeQ, pInfo.Pod)
		}
	}
}

func main() {
	q := &PriorityQueue{now: 100, unschedulableQ: map[string]*PodInfo{}}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		q.flushUnschedulableQLeftover()
	}()

	// Back-date the entry before the queue can see it.
	pInfo := &PodInfo{Pod: "pod", Timestamp: 0}
	q.AddUnschedulableIfNotPresent(pInfo)
	wg.Wait()
}
