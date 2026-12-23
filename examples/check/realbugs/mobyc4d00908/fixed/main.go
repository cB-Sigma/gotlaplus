// mobyc4d00908 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/4d009084de8cad94a180130eb57efa2a98df6d98
//
// The plugin manager's Shutdown holds the manager's read lock while it stops
// the plugins one by one. After a plugin had exited, it took the write lock
// of the same RWMutex to mark the plugin inactive and save. A write lock
// waits for all readers to leave, and one of the readers was Shutdown
// itself, so the daemon hung on shutdown whenever a plugin was active.
// The fix removes that block: Shutdown no longer changes the saved state.
//
// want: ok
package main

import "sync"

type plugin struct {
	Active   bool
	exitChan chan bool
	sigterm  chan struct{}
}

type Manager struct {
	sync.RWMutex
	plugins map[string]*plugin
}

// StateChanged is the containerd event handler: the plugin process has
// exited.
func (pm *Manager) StateChanged(id string) {
	pm.RLock()
	p := pm.plugins[id]
	pm.RUnlock()
	p.exitChan <- true
}

func (pm *Manager) Shutdown() {
	pm.RLock()
	defer pm.RUnlock()

	for _, p := range pm.plugins {
		if p.Active {
			p.exitChan = make(chan bool)
			p.sigterm <- struct{}{}
			// Wait for a clean shutdown of the plugin.
			<-p.exitChan
			close(p.exitChan)
		}
	}
}

func main() {
	p := &plugin{Active: true, sigterm: make(chan struct{}, 1)}
	pm := &Manager{plugins: map[string]*plugin{"vol": p}}

	// The plugin process exits when it is signalled, and containerd
	// reports it.
	go func() {
		<-p.sigterm
		pm.StateChanged("vol")
	}()

	pm.Shutdown()
}
