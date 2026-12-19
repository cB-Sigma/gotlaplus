// Package mobyc37addf0 models a self-deadlock in Docker's network connect and
// disconnect operations.
//
//	Upstream: https://github.com/moby/moby/commit/37addf0a50ccba51630368c6ed09eb08166d6f48
//	Kind:     deadlock (a mutex locked twice by the same goroutine)
//
// ConnectToNetwork and DisconnectFromNetwork lock the container for their
// whole duration. A change made them finish by calling checkpointAndSave, a
// helper that locks the container before writing its state to the replica
// store. The lock was already held by the same goroutine, so every network
// connect or disconnect hung. The fix calls container.CheckpointTo directly
// from these two functions.
package mobyc37addf0

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a network connect and a network disconnect on the same container.
// With fixed true they checkpoint without locking again.
func Model(fixed bool) func() {
	return func() {
		container := tla.NewMutex("container")
		networks := tla.NewVar("container.networks", 0)
		replica := tla.NewVar("containersReplica", 0)

		checkpointTo := func() { replica.Store(networks.Load()) }
		checkpointAndSave := func() {
			container.Lock()
			checkpointTo()
			container.Unlock()
		}
		save := func() {
			if fixed {
				checkpointTo()
			} else {
				checkpointAndSave()
			}
		}

		done := tla.NewWaitGroup("requests")
		done.Add(2)
		tla.GoNamed("ConnectToNetwork", func() {
			container.Lock()
			networks.Update(func(n int) int { return n + 1 })
			save()
			container.Unlock()
			done.Done()
		})
		tla.GoNamed("DisconnectFromNetwork", func() {
			container.Lock()
			networks.Update(func(n int) int { return n - 1 })
			save()
			container.Unlock()
			done.Done()
		})
		done.Wait()
		tla.Assert(replica.Load() == networks.Load(), "replica is out of date")
	}
}
