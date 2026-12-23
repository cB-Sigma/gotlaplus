// moby30408 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/30408
//
// After an earlier fix, a v1 plugin counted as activated once it had a
// manifest. A failed activation records an error and leaves the manifest
// unset, so waitActive kept waiting after the broadcast that announced the
// failure, and no further broadcast was coming.
// The fix makes the wait loop also stop when an activation error has been
// recorded.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
	"sync"
)

type Manifest struct {
	Implements []string
}

type Plugin struct {
	Manifest     *Manifest
	activateErr  error
	mu           sync.Mutex
	activateWait *sync.Cond
}

func (p *Plugin) activated() bool {
	return p.Manifest != nil
}

func (p *Plugin) activate() {
	p.mu.Lock()
	// Calling the plugin's activation endpoint works or not.
	if rand.Intn(2) == 0 {
		p.Manifest = &Manifest{}
	} else {
		p.activateErr = errors.New("plugin did not answer")
	}
	p.mu.Unlock()
	p.activateWait.Broadcast()
}

func (p *Plugin) waitActive() error {
	p.mu.Lock()
	for !p.activated() && p.activateErr == nil {
		p.activateWait.Wait()
	}
	p.mu.Unlock()
	return p.activateErr
}

func newPlugin() *Plugin {
	p := &Plugin{}
	p.activateWait = sync.NewCond(&p.mu)
	return p
}

func main() {
	p := newPlugin()
	go p.activate()
	_ = p.waitActive()
}
