// moby25384 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/25384
//
// On start-up the plugin manager added one to a WaitGroup for every installed
// plugin and restored each plugin in its own goroutine. The call to Wait sat
// inside the loop, so with two or more plugins the first iteration waited for
// goroutines that had not been started yet. The fix moves Wait after the
// loop.
//
// want: ok
package main

import "sync"

type plugin struct {
	restored bool
}

type Manager struct {
	plugins []*plugin
}

func (pm *Manager) init() {
	var group sync.WaitGroup
	group.Add(len(pm.plugins))
	for _, p := range pm.plugins {
		go func(p *plugin) {
			defer group.Done()
			p.restored = true
		}(p)
	}
	group.Wait()
}

func main() {
	pm := &Manager{plugins: []*plugin{{}, {}}}
	pm.init()
}
