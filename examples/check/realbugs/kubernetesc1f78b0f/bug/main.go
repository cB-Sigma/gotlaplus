// kubernetesc1f78b0f reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/1f78b0fc6fe497dc2bcee755cc28369756ac41d0
//
// The kubelet's fake Docker client records every call it receives by
// appending the method name to a slice. The kubelet syncs each container
// manifest in its own goroutine and all of them talk to the same client, so
// the appends ran concurrently with nothing to order them.
//
// want: data race
package main

import "sync"

type FakeDockerClient struct {
	containerList []string
	called        []string
}

func (f *FakeDockerClient) ListContainers() []string {
	f.called = append(f.called, "list")
	return f.containerList
}

func main() {
	client := &FakeDockerClient{}

	// The kubelet syncs each manifest in its own goroutine.
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			client.ListContainers()
		}()
	}
	wg.Wait()
}
