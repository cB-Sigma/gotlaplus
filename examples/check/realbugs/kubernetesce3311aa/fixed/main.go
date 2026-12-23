// kubernetesce3311aa reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/e3311aa93ac6c3ad89d648129fc351aa5eae1e5a
//
// The goroutine that runs etcdWatch creates a cancellable context and stores
// the context and its cancel function in the watcher. Stop, called by the
// user of the watch from another goroutine, reads the cancel function under
// stopLock. The assignment in etcdWatch was made without that lock, so a
// Stop that arrived just as the watch started raced with it. The fix takes
// stopLock around the assignment.
//
// want: ok
package main

import (
	"context"
	"sync"
)

type etcdWatcher struct {
	stopLock sync.Mutex
	ctx      context.Context
	cancel   context.CancelFunc
}

func (w *etcdWatcher) etcdWatch(ctx context.Context) {
	w.stopLock.Lock()
	w.ctx, w.cancel = context.WithCancel(ctx)
	w.stopLock.Unlock()
}

func (w *etcdWatcher) Stop() {
	w.stopLock.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	w.stopLock.Unlock()
}

func main() {
	w := &etcdWatcher{}
	go w.etcdWatch(context.Background())
	w.Stop()
}
