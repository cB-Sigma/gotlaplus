// Package kubernetes26980 models a deadlock in the shared informer's
// processorListener.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/26980
//	Kind:     deadlock (a channel send made while holding a lock)
//
// pop took the listener lock once and kept it for its whole loop, including
// the blocking send that hands a notification to the handler goroutine. While
// the handler was busy, pop sat on that send with the lock held and every
// call to add blocked behind it, which stalled the informer for all
// listeners. The fix holds the lock only while taking the next notification
// off the pending list.
package kubernetes26980

import "github.com/cB-Sigma/gotlaplus/tla"

// Model queues one notification, starts pop, and then adds a second
// notification while the handler is not reading. With fixed true pop releases
// the lock before it sends.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewRWMutex("lock")
		cond := tla.NewCond("cond", lock)
		pending := tla.NewVar("pendingNotifications", []int(nil))
		nextCh := tla.NewChan[int]("nextCh", 0)
		stopCh := tla.NewChan[struct{}]("stopCh", 0)

		add := func(n int) {
			lock.Lock()
			pending.Update(func(p []int) []int { return append(p, n) })
			cond.Broadcast()
			lock.Unlock()
		}

		// takeNext waits for a notification and removes it from the list.
		// The caller holds the lock. It reports false on shutdown.
		takeNext := func() (int, bool) {
			for len(pending.Load()) == 0 {
				if isClosed(stopCh) {
					return 0, false
				}
				cond.Wait()
			}
			p := pending.Load()
			pending.Store(p[1:])
			return p[0], true
		}

		// deliver hands the notification to the handler goroutine, or gives
		// up on shutdown. It reports false on shutdown.
		deliver := func(n int) bool {
			return tla.Select(
				stopCh.OnRecv(func(struct{}, bool) {}),
				nextCh.OnSend(n, func() {}),
			) == 1
		}

		pop := func() {
			if fixed {
				for {
					lock.Lock()
					n, ok := takeNext()
					lock.Unlock()
					if !ok || !deliver(n) {
						return
					}
				}
			}
			lock.Lock()
			defer lock.Unlock()
			for {
				n, ok := takeNext()
				if !ok || !deliver(n) {
					return
				}
			}
		}

		add(1)
		tla.GoNamed("pop", pop)
		// The handler is busy and does not read nextCh. The informer
		// distributes the next notification meanwhile.
		add(2)
		stopCh.Close()
	}
}

// isClosed is the non-blocking check "select { case <-ch: ...; default: }".
func isClosed(ch *tla.Chan[struct{}]) bool {
	return tla.Select(
		ch.OnRecv(func(struct{}, bool) {}),
		tla.Default(func() {}),
	) == 0
}
