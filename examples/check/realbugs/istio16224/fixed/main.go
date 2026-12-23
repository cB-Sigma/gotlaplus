// istio16224 reproduces a deadlock that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/16224
//
// TestEventConsistency registered an event handler that took a mutex, kept
// it until the handler returned, and at the end sent on an unbuffered done
// channel. The test body takes the same mutex to update the expected config
// before it receives from done. If the handler got the mutex first, it sat
// on the send while the test body sat on the lock. The fix makes the handler
// copy what it needs and release the mutex before sending.
//
// want: ok
package main

import "sync"

type Monitor struct {
	eventCh chan string
	handler func(config string)
}

// Run hands every queued event to the handler until it is stopped.
func (m *Monitor) Run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case config := <-m.eventCh:
			m.handler(config)
		}
	}
}

func main() {
	var lock sync.Mutex
	testConfig := ""
	mismatches := 0
	done := make(chan bool)

	monitor := &Monitor{eventCh: make(chan string)}
	monitor.handler = func(config string) {
		lock.Lock()
		expected := testConfig
		lock.Unlock()
		if config != expected {
			mismatches++
		}
		done <- true
	}

	stop := make(chan struct{})
	go monitor.Run(stop)

	// controller.Create queues the event for the monitor.
	monitor.eventCh <- "mock-config"

	lock.Lock()
	testConfig = "mock-config"
	lock.Unlock()

	<-done
	close(stop)
}
