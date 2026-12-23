// moby28462 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/28462
//
// When a container stopped, the daemon held the container lock and told the
// health monitor to stop by sending on an unbuffered channel. The monitor
// only receives from that channel between probes, and to record a probe
// result it needs the container lock. If a probe finished at the wrong
// moment, the daemon waited for the monitor to receive and the monitor
// waited for the daemon's lock.
// The fix closes the stop channel instead of sending on it, and the monitor
// drops a probe result if the channel is closed by the time it has the lock.
//
// want: ok
package main

import "sync"

const probes = 2

type Container struct {
	sync.Mutex
	stop          chan struct{}
	FailingStreak int
}

// CloseMonitorChannel is called with the container lock held.
func (c *Container) CloseMonitorChannel() {
	if c.stop != nil {
		close(c.stop)
		c.stop = nil
	}
}

func handleProbeResult(c *Container, done chan struct{}) {
	c.Lock()
	defer c.Unlock()

	// The probe may have been cancelled while we were waiting for the lock.
	select {
	case <-done:
		return
	default:
	}
	c.FailingStreak++
}

func monitor(c *Container, stop chan struct{}) {
	for i := 0; i < probes; i++ {
		select {
		case <-stop:
			return
		default:
		}
		// Run the probe, then record how it went.
		handleProbeResult(c, stop)
	}
	// No more probes are due; wait to be stopped.
	<-stop
}

func main() {
	c := &Container{stop: make(chan struct{})}
	go monitor(c, c.stop)

	// The daemon learns that the container exited.
	c.Lock()
	c.CloseMonitorChannel()
	c.Unlock()
}
