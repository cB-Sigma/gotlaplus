// kubernetesc9b00b7e reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/9b00b7ef354725ffa57b3087c8add1990183f205
//
// MockPodsListWatch.Add in the Mesos scheduler tests changed the pod list
// under the mock's lock and, still holding it, pushed a watch event into the
// fake watcher, whose channel is unbuffered. The only reader of that channel
// is the reflector, and before it starts watching it lists the pods, which
// takes the same lock. So the send waited for the reflector and the reflector
// waited for the lock. The fix releases the lock before notifying the watcher.
//
// want: ok
package main

import "sync"

type MockPodsListWatch struct {
	lock        sync.Mutex
	list        []string
	fakeWatcher chan string
}

func (lw *MockPodsListWatch) List() []string {
	lw.lock.Lock()
	defer lw.lock.Unlock()
	var pods []string
	for _, pod := range lw.list {
		pods = append(pods, pod)
	}
	return pods
}

func (lw *MockPodsListWatch) Add(pod string, notify bool) {
	func() {
		lw.lock.Lock()
		defer lw.lock.Unlock()
		lw.list = append(lw.list, pod)
	}()
	if notify {
		lw.fakeWatcher <- "ADDED " + pod
	}
}

func main() {
	lw := &MockPodsListWatch{fakeWatcher: make(chan string)}

	// The reflector lists, then watches.
	go func() {
		lw.List()
		<-lw.fakeWatcher
	}()

	lw.Add("pod1", true)
}
