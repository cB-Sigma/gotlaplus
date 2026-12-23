// serving6472 reproduces an order violation that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/6472
//
// The ingress status prober's IsReady queued one probe per IP and only
// afterwards added the number of probes to the ingress's pendingCount with
// a plain +=. A worker could finish a probe first and decrement the counter
// atomically while it was still zero, or in the middle of the +=. The counter
// then never reached zero when a worker looked at it, and the ingress was
// never reported ready. The fix sets pendingCount before any work is queued.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

type ingressState struct {
	pendingCount int32
}

type Prober struct {
	workQueue chan *ingressState
	ready     int32
	wg        sync.WaitGroup
}

// processWorkItem is the worker: every probe here succeeds.
func (m *Prober) processWorkItem() {
	defer m.wg.Done()
	for ingressState := range m.workQueue {
		if atomic.AddInt32(&ingressState.pendingCount, -1) == 0 {
			// readyCallback
			atomic.AddInt32(&m.ready, 1)
		}
	}
}

func (m *Prober) IsReady(ips []string) {
	ingressState := &ingressState{}
	ingressState.pendingCount = int32(len(ips))
	for range ips {
		m.workQueue <- ingressState
	}
}

func main() {
	m := &Prober{workQueue: make(chan *ingressState, 2)}
	m.wg.Add(1)
	go m.processWorkItem()

	m.IsReady([]string{"10.0.0.1", "10.0.0.2"})

	close(m.workQueue)
	m.wg.Wait()
	if atomic.LoadInt32(&m.ready) != 1 {
		panic("all probes succeeded but the ingress was not reported ready once")
	}
}
