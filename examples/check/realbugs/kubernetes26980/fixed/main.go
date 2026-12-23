// kubernetes26980 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/26980
//
// The shared informer's processorListener.pop took the listener lock once
// and kept it for its whole loop, including the blocking send that hands a
// notification to the handler goroutine. While the handler was busy, pop sat
// on that send with the lock held and every call to add blocked behind it,
// which stalled the informer for all listeners. The fix holds the lock only
// while taking the next notification off the pending list.
//
// want: ok
package main

import "sync"

type processorListener struct {
	lock                 sync.RWMutex
	cond                 sync.Cond
	pendingNotifications []int
	nextCh               chan int
}

func newProcessListener() *processorListener {
	ret := &processorListener{nextCh: make(chan int)}
	ret.cond.L = &ret.lock
	return ret
}

func (p *processorListener) add(notification int) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.pendingNotifications = append(p.pendingNotifications, notification)
	p.cond.Broadcast()
}

func (p *processorListener) pop(stopCh <-chan struct{}) {
	for {
		blockingGet := func() (int, bool) {
			p.lock.Lock()
			defer p.lock.Unlock()

			for len(p.pendingNotifications) == 0 {
				// check if we're shutdown
				select {
				case <-stopCh:
					return 0, true
				default:
				}
				p.cond.Wait()
			}
			nt := p.pendingNotifications[0]
			p.pendingNotifications = p.pendingNotifications[1:]
			return nt, false
		}

		notification, stopped := blockingGet()
		if stopped {
			return
		}

		select {
		case <-stopCh:
			return
		case p.nextCh <- notification:
		}
	}
}

func main() {
	p := newProcessListener()
	stopCh := make(chan struct{})

	p.add(1)
	go p.pop(stopCh)
	// The handler is busy and does not read nextCh. The informer
	// distributes the next notification meanwhile.
	p.add(2)
	close(stopCh)
}
