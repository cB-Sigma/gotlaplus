// Package kubernetescaa808a6 models a race in the kubelet's SyncManifests.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/aa808a650585daf17dcbcd13d4d68e7398d4dfd9
//	Kind:     order violation (a result read before its collector has finished)
//
// SyncManifests syncs every manifest in its own goroutine. Each of them sends
// the ids of the containers that must stay alive down a channel, and a
// collector goroutine puts them in a map. The main goroutine waited for the
// sync goroutines, closed the channel and went straight on to kill every
// container not in the map. Receiving an id and storing it are two steps, so
// the collector could still be writing the last one: a data race on the map,
// and a container that should have been kept could be killed. The fix has the
// collector signal on a second channel when it has drained the first, and
// the main goroutine waits for that.
package kubernetescaa808a6

import "github.com/cB-Sigma/gotlaplus/tla"

// Model syncs one manifest with one container. With fixed true the main
// goroutine waits for the collector before it reads the map.
func Model(fixed bool) func() {
	return func() {
		keepChannel := tla.NewChan[string]("keepChannel", 0)
		collected := tla.NewChan[bool]("collected", 0)
		dockerIdsToKeep := tla.NewVar("dockerIdsToKeep", map[string]bool{})
		waitGroup := tla.NewWaitGroup("waitGroup")

		waitGroup.Add(1)
		tla.GoNamed("syncManifest", func() {
			keepChannel.Send("container-1")
			waitGroup.Done()
		})

		tla.GoNamed("collector", func() {
			for id := range keepChannel.All() {
				dockerIdsToKeep.Update(func(old map[string]bool) map[string]bool {
					set := map[string]bool{id: true}
					for k := range old {
						set[k] = true
					}
					return set
				})
			}
			if fixed {
				collected.Send(true)
			}
		})

		waitGroup.Wait()
		keepChannel.Close()
		if fixed {
			collected.Recv()
		}

		// Kill any container that is not in the map.
		tla.Assert(dockerIdsToKeep.Load()["container-1"], "container-1 is in use but would be killed")
	}
}
