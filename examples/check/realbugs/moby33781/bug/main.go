// moby33781 reproduces a goroutine leak that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/33781
//
// The health check monitor runs each probe in a goroutine that sends its
// result on an unbuffered channel. If the monitor was told to stop while a
// probe was running, it cancelled the probe and returned without reading the
// result, and the probe goroutine stayed blocked on its send.
//
// want: goroutine leak
package main

import "time"

const (
	probeInterval = time.Second
	probeTimeout  = time.Second

	// probes bounds how many probes the monitor runs here; the real one
	// goes on until it is stopped.
	probes = 1
)

type Result struct {
	ExitCode int
}

func monitor(stop chan struct{}) {
	for i := 0; i < probes; i++ {
		select {
		case <-stop:
			return
		case <-time.After(probeInterval):
			results := make(chan *Result)
			go func() {
				// Run the probe.
				results <- &Result{ExitCode: 0}
				close(results)
			}()
			select {
			case <-stop:
				// Stop the probe.
				return
			case <-results:
				// Record the result.
			case <-time.After(probeTimeout):
				// Record a timeout, cancel the probe and wait for it
				// to exit.
				<-results
			}
		}
	}
	<-stop
}

func main() {
	stop := make(chan struct{})
	go monitor(stop)

	// The container stops; the daemon closes the monitor's channel.
	close(stop)
}
