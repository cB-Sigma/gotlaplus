// kubernetesc9a2089a reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/9a2089adc8b60e9a33ca59cdc931e21d956f1ff8
//
// The kubelet status manager's SetPodStatus sent each new status to the sync
// loop on a buffered channel while holding the status lock. The sync loop,
// after writing the status of a terminated pod, called DeletePodStatus, which
// takes the same lock. Once the channel was full, a pod worker sat on its
// send with the lock held and the sync loop, the only receiver, waited for
// that lock. The fix makes the send non-blocking and leaves a dropped update
// to the periodic sync.
//
// want: ok
package main

import "sync"

type manager struct {
	podStatusesLock  sync.Mutex
	podStatuses      map[string]int
	podStatusChannel chan int
}

func (m *manager) SetPodStatus(pod string, status int) {
	m.podStatusesLock.Lock()
	defer m.podStatusesLock.Unlock()
	m.podStatuses[pod] = status
	select {
	case m.podStatusChannel <- status:
	default:
		// The channel is full; the periodic sync will pick this up.
	}
}

func (m *manager) DeletePodStatus(pod string) {
	m.podStatusesLock.Lock()
	defer m.podStatusesLock.Unlock()
	delete(m.podStatuses, pod)
}

func main() {
	m := &manager{
		podStatuses: map[string]int{},
		// Upstream buffers 1000 requests; one is enough to show the problem.
		podStatusChannel: make(chan int, 1),
	}
	shutdown := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	// A pod worker.
	go func() {
		defer wg.Done()
		for status := 1; status <= 3; status++ {
			m.SetPodStatus("pod", status)
		}
		close(shutdown)
	}()

	// The status sync loop.
	go func() {
		defer wg.Done()
		for {
			select {
			case <-m.podStatusChannel:
			case <-shutdown:
				return
			}
			// The pod has terminated: its status is written, the pod is
			// deleted on the API server, and then it is dropped from the
			// cache.
			m.DeletePodStatus("pod")
		}
	}()

	wg.Wait()
}
