// kubernetescaa808a6 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/aa808a650585daf17dcbcd13d4d68e7398d4dfd9
//
// The kubelet's SyncManifests syncs every manifest in its own goroutine. Each
// sends the ids of the containers that must stay alive down a channel, and a
// collector goroutine puts them in a map. The main goroutine waited for the
// sync goroutines, closed the channel and went straight on to kill every
// container not in the map, while the collector could still be storing the
// last id: a race on the map, and a container in use could be killed. The fix
// has the collector signal on a second channel when it has drained the first,
// and the main goroutine waits for that.
//
// want: ok
package main

import "sync"

func main() {
	keepChannel := make(chan string)
	dockerIdsToKeep := map[string]bool{}
	var waitGroup sync.WaitGroup

	// syncManifest for the one manifest.
	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		keepChannel <- "container-1"
	}()

	// The collector.
	ch := make(chan bool)
	go func() {
		for id := range keepChannel {
			dockerIdsToKeep[id] = true
		}
		ch <- true
	}()

	waitGroup.Wait()
	close(keepChannel)
	<-ch

	// Kill any container that is not in the map.
	if !dockerIdsToKeep["container-1"] {
		panic("container-1 is in use but would be killed")
	}
}
