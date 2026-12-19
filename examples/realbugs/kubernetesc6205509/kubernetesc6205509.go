// Package kubernetesc6205509 models an order violation in the replication
// controller's watch test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/62055090b491e971bf24b69ef54a83ca0f93b8fd
//	Kind:     order violation (fields used before another goroutine has set them)
//
// The test started watchControllers in a goroutine. That goroutine calls
// the fake etcd client's Watch, which stores the response, stop and error
// injection channels in the fake's public fields. The test then slept ten
// milliseconds and used those fields, on the assumption that Watch had run
// by then. A sleep orders nothing, so the test could race with the
// assignments and send on a channel field that was still nil. The fix has
// Watch close a "ready" channel once the fields are set, and the test waits
// for it with WaitToWatch instead of sleeping.
package kubernetesc6205509

import "github.com/cB-Sigma/gotlaplus/tla"

// Model starts the watching goroutine and then has the test push one
// response. With fixed true the test waits for the ready channel first.
func Model(fixed bool) func() {
	return func() {
		installed := tla.NewVar("fakeEtcd.WatchResponse set", false)
		watchChanReady := tla.NewChan[struct{}]("watchChanReady", 0)
		watchResponse := tla.NewChan[string]("WatchResponse", 0)

		tla.GoNamed("watchControllers", func() {
			// FakeEtcdClient.Watch
			installed.Store(true)
			if fixed {
				watchChanReady.Close()
			}
			// The manager handles the response.
			watchResponse.Recv()
		})

		if fixed {
			watchChanReady.Recv() // WaitToWatch
		}
		// Otherwise the test slept, which guarantees nothing.
		tla.Assert(installed.Load(), "test sends on fakeEtcd.WatchResponse while it is still nil")
		watchResponse.Send("controller foo set")
	}
}
