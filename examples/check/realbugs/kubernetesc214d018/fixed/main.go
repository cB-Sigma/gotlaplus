// kubernetesc214d018 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/214d0189113347a5475c227feff23330196613f5
//
// The network tester's serveStatus held the state lock for the whole
// request. When it decided the test had failed it called Logf to record why,
// and Logf takes the same lock to append to the log. Go mutexes are not
// reentrant, so the handler blocked on itself. The fix runs Logf in its own
// goroutine, which gets the lock once the handler has returned.
//
// want: ok
package main

import (
	"math/rand"
	"sync"
)

type State struct {
	Errors []string
	lock   sync.Mutex
}

func (s *State) Logf(msg string) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.Errors = append(s.Errors, msg)
}

func (s *State) serveStatus() string {
	s.lock.Lock()
	defer s.lock.Unlock()
	// What the handler answers depends on how many peers have reported and
	// on whether the deadline has passed.
	switch rand.Intn(3) {
	case 0:
		return "pass"
	case 1:
		return "running"
	}
	go s.Logf("Declaring failure with peers missing")
	return "fail"
}

func main() {
	s := &State{}
	s.serveStatus()
}
