// Package istio16224 models a deadlock in an Istio config monitor test.
//
//	Upstream: https://github.com/istio/istio/pull/16224
//	Kind:     deadlock (a channel send made while holding a lock the receiver needs)
//
// TestEventConsistency registered an event handler that took a mutex, kept it
// until the handler returned, and at the end sent on an unbuffered "done"
// channel. The test body takes the same mutex to update the expected config
// before it receives from "done". If the handler got the mutex first, it sat
// on the send while the test body sat on the lock. The fix makes the handler
// copy what it needs and release the mutex before sending.
package istio16224

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is the test creating one config. With fixed true the handler unlocks
// before it reports on the done channel.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewMutex("lock")
		testConfig := tla.NewVar("testConfig", "")
		done := tla.NewChan[bool]("done", 0)
		events := tla.NewChan[string]("monitor.eventCh", 0)
		stop := tla.NewChan[struct{}]("stop", 0)

		handler := func(config string) {
			lock.Lock()
			expected := testConfig.Load()
			if fixed {
				lock.Unlock()
			} else {
				defer lock.Unlock()
			}
			_ = expected == config // the comparison only logs a test error
			done.Send(true)
		}

		tla.GoNamed("monitor", func() {
			for stopped := false; !stopped; {
				tla.Select(
					stop.OnRecv(func(struct{}, bool) { stopped = true }),
					events.OnRecv(func(config string, _ bool) { handler(config) }),
				)
			}
		})

		// controller.Create queues the event for the monitor.
		events.Send("mock-config")

		lock.Lock()
		testConfig.Store("mock-config")
		lock.Unlock()

		done.Recv()
		stop.Close()
	}
}
