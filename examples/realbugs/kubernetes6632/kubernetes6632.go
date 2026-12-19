// Package kubernetes6632 models a deadlock in the SPDY idle-timeout framer
// that Kubernetes vendored from docker/spdystream.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/6632
//	Kind:     deadlock (a channel send made while holding a lock)
//
// Every WriteFrame took the write lock and sent on resetChan to push back the
// idle timer. The monitor goroutine was the only receiver. When the
// connection closed, the monitor stopped receiving and took the write lock so
// that it could close resetChan, but a writer that was already inside
// WriteFrame held that lock and was waiting for the monitor to receive. The
// fix starts a goroutine that drains resetChan before the monitor asks for
// the lock.
package kubernetes6632

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one frame being written while the connection closes. With fixed
// true the monitor drains resetChan during shutdown.
func Model(fixed bool) func() {
	return func() {
		writeLock := tla.NewMutex("writeLock")
		resetChan := tla.NewChan[struct{}]("resetChan", 0)
		// Stands for the framer's resetChan field being set to nil.
		resetCleared := tla.NewVar("resetChan cleared", false)
		closeChan := tla.NewChan[struct{}]("conn.closeChan", 0)

		tla.GoNamed("monitor", func() {
			for closed := false; !closed; {
				tla.Select(
					resetChan.OnRecv(func(struct{}, bool) {}), // restart the idle timer
					closeChan.OnRecv(func(struct{}, bool) { closed = true }),
				)
			}
			if fixed {
				tla.GoNamed("drain", func() {
					for range resetChan.All() {
					}
				})
			}
			writeLock.Lock()
			resetChan.Close()
			resetCleared.Store(true)
			writeLock.Unlock()
		})

		tla.GoNamed("writeFrame", func() {
			writeLock.Lock()
			defer writeLock.Unlock()
			if resetCleared.Load() {
				return
			}
			resetChan.Send(struct{}{})
		})

		closeChan.Close() // the connection goes away
	}
}
