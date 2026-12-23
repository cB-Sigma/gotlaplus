// kubernetes70277 reproduces a goroutine leak that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/70277
//
// wait.WaitFor started the poller with the caller's done channel and returned
// as soon as the condition held. The poller goroutine only exits when that
// channel is closed, so with a long-lived done channel such as wait.NeverStop
// every successful call left a goroutine behind. The fix gives the poller a
// private stop channel that WaitFor closes when it returns, and has WaitFor
// itself watch the caller's channel.
//
// want: ok
package main

import "sync"

// poller is the WaitFunc: it offers a tick until done is closed, then closes
// the tick channel.
func poller(done <-chan struct{}) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		defer close(ch)
		for {
			select {
			case ch <- struct{}{}:
			case <-done:
				return
			}
		}
	}()
	return ch
}

func condition() bool { return true }

func WaitFor(done <-chan struct{}) bool {
	stopCh := make(chan struct{})
	var once sync.Once
	closeCh := func() {
		once.Do(func() {
			close(stopCh)
		})
	}
	defer closeCh()
	c := poller(stopCh)
	for {
		select {
		case _, open := <-c:
			if condition() {
				return true
			}
			if !open {
				return false
			}
		case <-done:
			closeCh()
		}
	}
}

func main() {
	// The caller's channel stays open, like wait.NeverStop.
	neverStop := make(chan struct{})
	WaitFor(neverStop)
}
