// kubernetes10182 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/10182
//
// The kubelet status manager's SetPodStatus sent each new status to the sync
// loop over an unbuffered channel while still holding the status lock. When
// the sync loop failed to write a status to the API server it called
// DeletePodStatus, which takes the same lock. If a second pod worker had
// taken the lock in the meantime and was waiting to send, the two waited on
// each other. The fix runs the delete in its own goroutine so the sync loop
// goes straight back to receiving.
//
// want: ok
package main

import (
	"math/rand"
	"sync"
)

type podStatusSyncRequest struct {
	pod    string
	status int
}

type statusManager struct {
	podStatusesLock  sync.RWMutex
	podStatuses      map[string]int
	podStatusChannel chan podStatusSyncRequest
}

func (s *statusManager) SetPodStatus(pod string, status int) {
	s.podStatusesLock.Lock()
	defer s.podStatusesLock.Unlock()
	s.podStatuses[pod] = status
	s.podStatusChannel <- podStatusSyncRequest{pod, status}
}

func (s *statusManager) DeletePodStatus(pod string) {
	s.podStatusesLock.Lock()
	defer s.podStatusesLock.Unlock()
	delete(s.podStatuses, pod)
}

// syncBatch writes one status to the API server.
func (s *statusManager) syncBatch() {
	syncRequest := <-s.podStatusChannel
	// The update can fail; that is outside our control.
	if rand.Intn(2) == 0 {
		return
	}
	// Forget the cached status so that the next report is retried.
	go s.DeletePodStatus(syncRequest.pod)
}

func main() {
	s := &statusManager{
		podStatuses:      map[string]int{},
		podStatusChannel: make(chan podStatusSyncRequest),
	}
	go func() {
		for i := 0; i < 2; i++ {
			s.syncBatch()
		}
	}()

	// Two pod workers report a status.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.SetPodStatus("pod-1", 1)
	}()
	go func() {
		defer wg.Done()
		s.SetPodStatus("pod-2", 1)
	}()
	wg.Wait()
}
