// moby29733 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/29733
//
// Each v1 plugin had an "activated" flag guarded by a condition variable,
// and callers such as GetAll wait on it before using the plugin. Registering
// a new handler with Handle cleared the flag on every known plugin so that
// the handlers would run again on the next activation. For a plugin that was
// already loaded no further activation was coming, so the next waiter slept
// for ever.
// The fix derives "activated" from the plugin's manifest, which is never
// unset, and has Handle clear a separate handlersRun flag instead.
//
// want: ok
package main

import "sync"

type Manifest struct {
	Implements []string
}

type Plugin struct {
	Manifest     *Manifest
	mu           sync.Mutex
	activateWait *sync.Cond
	handlersRun  bool
}

func (p *Plugin) activated() bool {
	return p.Manifest != nil
}

func (p *Plugin) waitActive() {
	p.mu.Lock()
	for !p.activated() {
		p.activateWait.Wait()
	}
	p.mu.Unlock()
}

type plugins struct {
	sync.Mutex
	plugins map[string]*Plugin
}

var (
	storage     = plugins{plugins: make(map[string]*Plugin)}
	handlers    = make(map[string]int)
	handlersMux sync.RWMutex
)

// Handle adds a handler for an interface and makes sure it gets run for the
// plugins that are already there.
func Handle(iface string) {
	handlersMux.Lock()
	handlers[iface]++
	storage.Lock()
	for _, p := range storage.plugins {
		p.mu.Lock()
		if p.activated() {
			p.handlersRun = false
		}
		p.mu.Unlock()
	}
	storage.Unlock()
	handlersMux.Unlock()
}

func newPlugin(m *Manifest) *Plugin {
	p := &Plugin{Manifest: m, handlersRun: true}
	p.activateWait = sync.NewCond(&p.mu)
	return p
}

func main() {
	// The plugin was loaded and activated some time ago.
	p := newPlugin(&Manifest{Implements: []string{"VolumeDriver"}})
	storage.plugins["vol"] = p

	go Handle("NetworkDriver")

	// GetAll waits for every plugin to be active.
	p.waitActive()
}
