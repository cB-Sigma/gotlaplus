// Package moby33781 models a goroutine leak in Docker's health check monitor.
//
//	Upstream: https://github.com/moby/moby/pull/33781
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// The monitor runs each probe in a goroutine that sends its result on an
// unbuffered channel. If the monitor was told to stop while a probe was
// running, it cancelled the probe and returned without reading the result,
// and the probe goroutine stayed blocked on its send. The fix gives the
// result channel a buffer of one and also has the monitor wait for the
// result before it returns.
package moby33781

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a monitor that runs at most one probe before it is stopped. With
// fixed true the result channel is buffered and drained on stop.
func Model(fixed bool) func() {
	return func() {
		stop := tla.NewChan[struct{}]("stop", 0)
		probeTimeout := tla.NewChan[struct{}]("probeTimeout", 0)

		tla.GoNamed("monitor", func() {
			// Either the stop arrives first or the probe interval
			// passes and a probe is started.
			stopped := false
			tla.Select(
				stop.OnRecv(func(struct{}, bool) { stopped = true }),
				tla.Default(func() {}),
			)
			if stopped {
				return
			}

			capacity := 0
			if fixed {
				capacity = 1
			}
			results := tla.NewChan[string]("results", capacity)
			tla.GoNamed("probe", func() {
				results.Send("healthy")
				results.Close()
			})
			tla.GoNamed("timer", func() {
				probeTimeout.Close()
			})

			tla.Select(
				stop.OnRecv(func(struct{}, bool) {
					stopped = true
					// Cancel the probe.
					if fixed {
						results.Recv()
					}
				}),
				results.OnRecv(func(string, bool) {
					// Record the result.
				}),
				probeTimeout.OnRecv(func(struct{}, bool) {
					// Record a timeout, cancel the probe and
					// wait for it to exit.
					results.Recv()
				}),
			)
			if stopped {
				return
			}
			// Next iteration: nothing more to probe in this model.
			stop.Recv()
		})

		// The container stops; the daemon closes the monitor's channel.
		stop.Close()
	}
}
