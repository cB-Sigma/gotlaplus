// moby21233 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/21233
//
// TestTransfer in the transfer manager had a goroutine that consumed progress
// updates and insisted on seeing every value in sequence. A watcher only
// forwards the latest update, so an intermediate value can be overwritten
// before it is sent. When that happened the consumer called t.Fatalf, which
// ends only the calling goroutine. Nobody was left to read the progress
// channel or to close the channel the test body waits on, so the test hung.
// The fix relaxes the check to "progress never goes backwards".
//
// want: ok
package main

import "sync"

const lastUpdate = 2

type transfer struct {
	mu           sync.Mutex
	lastProgress int
	signal       chan struct{}
	running      chan struct{}
}

type watcher struct {
	released chan struct{}
	running  chan struct{}
}

// Watch forwards the latest progress to progressOutput until the watcher is
// released or the transfer is done.
func (t *transfer) Watch(progressOutput chan<- int) *watcher {
	w := &watcher{
		released: make(chan struct{}),
		running:  make(chan struct{}),
	}
	go func() {
		defer close(w.running)
		written := 0
		done := false
		for {
			t.mu.Lock()
			p := t.lastProgress
			t.mu.Unlock()
			if p != written {
				progressOutput <- p
				written = p
			}
			if done {
				return
			}
			select {
			case <-t.signal:
			case <-w.released:
				done = true
			case <-t.running:
				done = true
			}
		}
	}()
	return w
}

// WriteProgress records an update and wakes a watcher that is waiting. A
// watcher that is busy picks up whatever is latest when it loops.
func (t *transfer) WriteProgress(p int) {
	t.mu.Lock()
	t.lastProgress = p
	select {
	case t.signal <- struct{}{}:
	default:
	}
	t.mu.Unlock()
}

func main() {
	progressChan := make(chan int)
	progressDone := make(chan struct{})

	go func() {
		receivedProgress := 0
		for p := range progressChan {
			if p <= receivedProgress {
				// t.Fatalf: this goroutine exits, the test carries on.
				return
			}
			receivedProgress = p
		}
		close(progressDone)
	}()

	xfer := &transfer{
		signal:  make(chan struct{}),
		running: make(chan struct{}),
	}
	w := xfer.Watch(progressChan)

	go func() {
		for p := 1; p <= lastUpdate; p++ {
			xfer.WriteProgress(p)
		}
		close(xfer.running)
	}()

	// The test body: wait for the transfer, detach the watcher, then wait
	// for the consumer to drain the progress channel.
	<-xfer.running
	close(w.released)
	<-w.running
	close(progressChan)
	<-progressDone
}
