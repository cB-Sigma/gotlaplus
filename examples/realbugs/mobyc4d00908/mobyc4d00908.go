// Package mobyc4d00908 models a self-deadlock in Docker's plugin manager at
// shutdown.
//
//	Upstream: https://github.com/moby/moby/commit/4d009084de8cad94a180130eb57efa2a98df6d98
//	Kind:     deadlock (a write lock requested while holding the read lock)
//
// Manager.Shutdown holds the manager's read lock while it stops the plugins
// one by one. After a plugin had exited, it took the write lock of the same
// RWMutex to mark the plugin inactive and save. A write lock waits for all
// readers to leave, and one of the readers was Shutdown itself, so the daemon
// hung on shutdown whenever a plugin was active. The fix removes that block:
// Shutdown no longer changes the saved state.
package mobyc4d00908

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is Shutdown with one active plugin that exits promptly when it is
// signalled, and the containerd event handler that reports the exit. With
// fixed true Shutdown does not take the write lock.
func Model(fixed bool) func() {
	return func() {
		pm := tla.NewRWMutex("pm")
		sigterm := tla.NewChan[struct{}]("SIGTERM", 1)
		exitChan := tla.NewChan[bool]("plugin.exitChan", 0)
		active := tla.NewVar("plugin.Active", true)

		tla.GoNamed("StateChanged", func() {
			// The plugin process exits and containerd reports it.
			sigterm.Recv()
			pm.RLock()
			// (look the plugin up)
			pm.RUnlock()
			exitChan.Send(true)
		})

		// Shutdown
		pm.RLock()
		sigterm.Send(struct{}{})
		exitChan.Recv() // clean shutdown of the plugin
		exitChan.Close()
		if !fixed {
			pm.Lock()
			active.Store(false)
			// pm.save()
			pm.Unlock()
		}
		pm.RUnlock()
	}
}
