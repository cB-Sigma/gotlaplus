// Package moby28462 models a deadlock between Docker's health check monitor
// and a container state change.
//
//	Upstream: https://github.com/moby/moby/pull/28462
//	Kind:     deadlock (a channel send made while holding a lock the receiver needs)
//
// When a container stopped, the daemon held the container lock and told the
// health monitor to stop by sending on an unbuffered channel. The monitor
// only receives from that channel between probes, and to record a probe
// result it needs the container lock. If a probe finished at the wrong
// moment, the daemon waited for the monitor to receive and the monitor waited
// for the daemon's lock. The fix closes the stop channel instead of sending
// on it, and the monitor drops a probe result if the channel is closed by the
// time it gets the lock.
package moby28462

import "github.com/cB-Sigma/gotlaplus/tla"

const probes = 2

// Model is a health monitor running a couple of probes while the daemon
// handles the container's exit. With fixed true the stop channel is closed
// rather than sent on.
func Model(fixed bool) func() {
	return func() {
		container := tla.NewMutex("container")
		stop := tla.NewChan[struct{}]("health.stop", 0)
		recorded := tla.NewVar("resultsRecorded", 0)
		stopRequested := tla.NewVar("stopRequested", false)

		handleProbeResult := func() {
			container.Lock()
			defer container.Unlock()
			if fixed {
				// The probe may have been cancelled while we were
				// waiting for the lock.
				cancelled := false
				tla.Select(
					stop.OnRecv(func(struct{}, bool) { cancelled = true }),
					tla.Default(func() {}),
				)
				if cancelled {
					return
				}
				tla.Assert(!stopRequested.Load(), "health updated after the monitor was told to stop")
			}
			recorded.Update(func(n int) int { return n + 1 })
		}

		tla.GoNamed("monitor", func() {
			for i := 0; i < probes; i++ {
				stopped := false
				tla.Select(
					stop.OnRecv(func(struct{}, bool) { stopped = true }),
					tla.Default(func() {}),
				)
				if stopped {
					return
				}
				// Run the probe, then record how it went.
				handleProbeResult()
			}
			// No more probes are due; wait to be stopped.
			stop.Recv()
		})

		// The daemon learns that the container exited.
		container.Lock()
		stopRequested.Store(true)
		if fixed {
			stop.Close()
		} else {
			stop.Send(struct{}{})
		}
		container.Unlock()
	}
}
