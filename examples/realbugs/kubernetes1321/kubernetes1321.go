// Package kubernetes1321 models a deadlock in the watch multiplexer.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/1321
//	Kind:     deadlock (a channel send made while holding a lock)
//
// The Mux delivered each event to every watcher's unbuffered result channel
// while holding the Mux lock. A watcher that had stopped reading and called
// Stop needed that same lock to remove itself and close its channel, so the
// distributor waited for a receive that would never come and Stop waited for
// the lock. The fix gives each watcher a "stopped" channel that Stop closes
// before taking the lock, and the distributor selects on it alongside the
// send.
package kubernetes1321

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one watcher that stops without reading while the Mux distributes
// one event. With fixed true the distributor can see that the watcher has
// stopped.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewMutex("mux.lock")
		registered := tla.NewVar("watcher registered", true)
		result := tla.NewChan[string]("watcher.result", 0)
		stopped := tla.NewChan[struct{}]("watcher.stopped", 0)

		tla.GoNamed("distribute", func() {
			lock.Lock()
			defer lock.Unlock()
			if !registered.Load() {
				return
			}
			if fixed {
				tla.Select(
					result.OnSend("added", func() {}),
					stopped.OnRecv(func(struct{}, bool) {}),
				)
			} else {
				result.Send("added")
			}
		})

		// The watcher's owner has lost interest: it calls Stop instead of
		// receiving from the result channel.
		if fixed {
			stopped.Close()
		}
		lock.Lock()
		registered.Store(false)
		result.Close()
		lock.Unlock()
	}
}
