// kubernetes62464 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/62464
//
// The CPU manager's GetCPUSetOrDefault took the read lock and then called
// GetCPUSet and GetDefaultCPUSet, each of which takes the read lock again.
// That works until a writer arrives between the two acquisitions: a waiting
// writer blocks new readers, so the inner RLock waits for the writer and the
// writer waits for the outer RLock. The fix removes the outer lock, since the two getters
// already protect themselves.
//
// want: ok
package main

import "sync"

type stateMemory struct {
	sync.RWMutex
	assignments   map[string]int
	defaultCPUSet int
}

func (s *stateMemory) GetCPUSet(containerID string) (int, bool) {
	s.RLock()
	defer s.RUnlock()
	res, ok := s.assignments[containerID]
	return res, ok
}

func (s *stateMemory) GetDefaultCPUSet() int {
	s.RLock()
	defer s.RUnlock()
	return s.defaultCPUSet
}

func (s *stateMemory) GetCPUSetOrDefault(containerID string) int {
	if res, ok := s.GetCPUSet(containerID); ok {
		return res
	}
	return s.GetDefaultCPUSet()
}

func (s *stateMemory) SetDefaultCPUSet(cset int) {
	s.Lock()
	defer s.Unlock()
	s.defaultCPUSet = cset
}

func main() {
	s := &stateMemory{assignments: map[string]int{}, defaultCPUSet: 2}

	var wg sync.WaitGroup
	wg.Add(2)

	// reconcileState looks up a container that has no assignment of its own.
	go func() {
		defer wg.Done()
		s.GetCPUSetOrDefault("container")
	}()

	// RemoveContainer returns the container's CPUs to the shared pool.
	go func() {
		defer wg.Done()
		s.SetDefaultCPUSet(s.GetDefaultCPUSet() + 1)
	}()

	wg.Wait()
}
