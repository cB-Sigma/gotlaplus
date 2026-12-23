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
// service loop.
//
// want: deadlock
package main

import "sync"

type notifier struct {
	lock    sync.Mutex
	cond    *sync.Cond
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
	n.cond.Signal()
	n.lock.Unlock()
	<-abort
}

// serviceLoop follows the desired master until the watcher has finished.
func (n *notifier) serviceLoop(finished <-chan struct{}) {
	n.lock.Lock()
	defer n.lock.Unlock()
	for {
		select {
		case <-finished:
			return
		default:
		}
		if n.desired != n.current {
			n.current = n.desired
		}
		ch := make(chan struct{})
		go func() {
			defer close(ch)
			n.cond.Wait()
		}()
		select {
		case <-finished:
			// Meant to make the helper's Wait return.
			n.cond.Signal()
			<-ch
			return
		case <-ch:
		}
	}
}

func main() {
	n := &notifier{}
	n.cond = sync.NewCond(&n.lock)
	abort := make(chan struct{})
	finished := make(chan struct{})

	go n.electionWatcher(abort, finished)
	// The caller gives up at some point.
	go close(abort)
	n.serviceLoop(finished)
}
