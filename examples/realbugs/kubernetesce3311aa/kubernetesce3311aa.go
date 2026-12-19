// Package kubernetesce3311aa models a data race in the etcd watcher of the
// API server's storage layer.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/e3311aa93ac6c3ad89d648129fc351aa5eae1e5a
//	Kind:     data race (a field written outside the lock its reader holds)
//
// The goroutine that runs etcdWatch creates a cancellable context and stores
// the context and its cancel function in the watcher. Stop, called by the
// user of the watch from another goroutine, reads the cancel function under
// stopLock so that it can abort the watch. The assignment in etcdWatch was
// made without that lock, so a Stop that arrived just as the watch started
// raced with it. The fix takes stopLock around the assignment.
package kubernetesce3311aa

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model starts a watch and stops it straight away. With fixed true etcdWatch
// stores the cancel function under stopLock.
func Model(fixed bool) func() {
	return func() {
		cancel := race.New("etcdWatcher.cancel")
		stopLock := tla.NewMutex("stopLock")

		tla.GoNamed("etcdWatch", func() {
			if fixed {
				stopLock.Lock()
			}
			cancel.Write() // w.ctx, w.cancel = context.WithCancel(ctx)
			if fixed {
				stopLock.Unlock()
			}
		})

		// Stop
		stopLock.Lock()
		cancel.Read() // if w.cancel != nil { w.cancel() }
		stopLock.Unlock()
	}
}
