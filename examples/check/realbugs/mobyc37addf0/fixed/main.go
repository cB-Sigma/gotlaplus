// mobyc37addf0 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/37addf0a50ccba51630368c6ed09eb08166d6f48
//
// ConnectToNetwork and DisconnectFromNetwork lock the container for their
// whole duration. A change made them finish by calling checkpointAndSave, a
// helper that locks the container before writing its state to the replica
// store. The lock was already held by the same goroutine, so every network
// connect or disconnect hung.
// The fix calls container.CheckpointTo directly from these two functions.
//
// want: ok
package main

import "sync"

type Container struct {
	sync.Mutex
	Networks int
}

// replica is the daemon's containersReplica store.
type replica struct {
	networks int
}

// CheckpointTo expects the container lock to be held.
func (container *Container) CheckpointTo(store *replica) {
	store.networks = container.Networks
}

type Daemon struct {
	containersReplica *replica
}

func (daemon *Daemon) checkpointAndSave(container *Container) {
	container.Lock()
	defer container.Unlock()
	container.CheckpointTo(daemon.containersReplica)
}

func (daemon *Daemon) ConnectToNetwork(container *Container) {
	container.Lock()
	defer container.Unlock()
	container.Networks++
	container.CheckpointTo(daemon.containersReplica)
}

func (daemon *Daemon) DisconnectFromNetwork(container *Container) {
	container.Lock()
	defer container.Unlock()
	container.Networks--
	container.CheckpointTo(daemon.containersReplica)
}

func main() {
	daemon := &Daemon{containersReplica: &replica{}}
	container := &Container{}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		daemon.ConnectToNetwork(container)
	}()
	go func() {
		defer wg.Done()
		daemon.DisconnectFromNetwork(container)
	}()
	wg.Wait()
}
