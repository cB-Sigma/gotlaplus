// mobyc0d9e543 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/0d9e54367f7bf7da9670de723d533eaa920868c8
//
// Container.Stop takes the container's state lock, sends SIGTERM and gives
// the process ten seconds to exit. If it does not, Stop falls back to
// killing it. The fallback called the exported Kill, which takes the state
// lock itself, so a container that ignored SIGTERM made Stop hang for ever
// with the lock held.
// The fix calls the unexported kill, which expects the lock to be held.
//
// want: ok
package main

import (
	"math/rand"
	"sync"
	"time"
)

type State struct {
	sync.Mutex
	Running bool
}

type Container struct {
	State   State
	sigkill chan struct{}
	exited  chan struct{}
}

// process is the container's process, which reacts to SIGTERM or not.
func (container *Container) process() {
	if rand.Intn(2) == 0 {
		<-container.sigkill
	}
	close(container.exited)
}

// kill expects the state lock to be held.
func (container *Container) kill() {
	container.sigkill <- struct{}{}
	// Wait for the process to be gone.
	<-container.exited
	container.State.Running = false
}

func (container *Container) Kill() {
	container.State.Lock()
	defer container.State.Unlock()
	if !container.State.Running {
		return
	}
	container.kill()
}

func (container *Container) Stop() {
	container.State.Lock()
	defer container.State.Unlock()
	if !container.State.Running {
		return
	}

	// SIGTERM has been sent; wait for the exit or the timeout.
	select {
	case <-container.exited:
		container.State.Running = false
	case <-time.After(10 * time.Second):
		// The container did not stop in time: kill it.
		container.kill()
	}
}

func main() {
	container := &Container{
		State:   State{Running: true},
		sigkill: make(chan struct{}, 1),
		exited:  make(chan struct{}),
	}
	go container.process()
	container.Stop()
}
