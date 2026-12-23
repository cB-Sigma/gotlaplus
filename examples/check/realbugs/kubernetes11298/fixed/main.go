// kubernetes11298 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/11298
//
// The Mesos master election notifier's service loop held the notifier lock
// and, each time round, started a helper goroutine to call cond.Wait so that
// it could select between being woken and being aborted. On abort it
// signalled the condition to release the helper and then waited for the
// helper to finish. Nothing guaranteed the helper had reached Wait by then:
// a signal sent too early is lost, the helper waits for ever and so does the
// service loop. The fix drops the condition variable and notifies the
// service loop over a channel, keeping the lock only around the shared field.
//
// want: ok
package main

import "sync"

type notifier struct {
	lock    sync.Mutex
	changed chan struct{}
	desired string // the master we should be following
	current string
}

// electionWatcher records each newly elected master until it is aborted.
func (n *notifier) electionWatcher(abort <-chan struct{}, finished chan<- struct{}) {
	defer close(finished)
	select {
	case <-abort:
		return
	default:
	}
	n.lock.Lock()
	n.desired = "master-1"
	n.lock.Unlock()
	select {
	case n.changed <- struct{}{}:
	case <-abort:
		return
	}
	<-abort
}

// serviceLoop follows the desired master until the watcher has finished.
func (n *notifier) serviceLoop(finished <-chan struct{}) {
	for {
		select {
		case <-finished:
			return
		case <-n.changed:
			n.lock.Lock()
			desired := n.desired
			n.lock.Unlock()
			if desired != n.current {
				n.current = desired
			}
		}
	}
}

func main() {
	n := &notifier{changed: make(chan struct{})}
	abort := make(chan struct{})
	finished := make(chan struct{})

	go n.electionWatcher(abort, finished)
	// The caller gives up at some point.
	go close(abort)
	n.serviceLoop(finished)
}
