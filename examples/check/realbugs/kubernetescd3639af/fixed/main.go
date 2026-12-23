// kubernetescd3639af reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/d3639aff7397dd0f0d3553b82043401ff834a356
//
// The watch cache's WaitUntilFreshAndList took the read lock and waited on
// a condition variable until the cache caught up with the requested
// resource version, with a timer that broadcasts so the caller can give
// up. The read unlock was deferred only after the wait loop, so the
// "time limit exceeded" return left the read lock held, and the goroutine
// that applies watch events blocked on the write lock for ever.
// The fix moves the deferred unlock to just after the RLock.
//
// want: ok
package main

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

type watchCache struct {
	sync.RWMutex
	cond            *sync.Cond
	resourceVersion int
	expired         atomic.Bool // stands for the clock passing the time limit
}

var errTimeout = errors.New("time limit exceeded")

func (w *watchCache) WaitUntilFreshAndList(resourceVersion int) error {
	stop := make(chan struct{})
	go func() {
		select {
		case <-time.After(time.Second):
			w.expired.Store(true)
			w.RLock()
			w.RUnlock()
			w.cond.Broadcast()
		case <-stop:
		}
	}()
	defer close(stop)

	w.RLock()
	defer w.RUnlock()
	for w.resourceVersion < resourceVersion {
		if w.expired.Load() {
			return errTimeout
		}
		w.cond.Wait()
	}
	return nil
}

func (w *watchCache) processEvent(resourceVersion int) {
	w.Lock()
	w.resourceVersion = resourceVersion
	w.Unlock()
	w.cond.Broadcast()
}

func main() {
	w := &watchCache{}
	w.cond = sync.NewCond(w.RLocker())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		w.processEvent(1)
	}()
	w.WaitUntilFreshAndList(1)
	wg.Wait()
}
