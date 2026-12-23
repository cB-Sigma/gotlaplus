// cockroach1055 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/1055
//
// Stopper.Stop held the stopper's mutex while it waited for all workers to
// report that they had stopped. StartTask checked the draining flag without
// the mutex and then took the mutex, so a worker that read the flag just
// before Stop set it blocked on the mutex and never got to report.
// The fix keeps the task count and the draining flag under the mutex, waits
// for tasks with a condition variable, and no longer holds the mutex while
// waiting for workers.
//
// want: ok
package main

import (
	"sync"
)

type Stopper struct {
	mu       sync.Mutex
	stopper  chan struct{}
	stop     sync.WaitGroup // workers
	draining bool
	numTasks int
	drained  *sync.Cond
}

func NewStopper() *Stopper {
	s := &Stopper{stopper: make(chan struct{})}
	s.drained = sync.NewCond(&s.mu)
	return s
}

func (s *Stopper) StartTask() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.draining {
		return false
	}
	s.numTasks++
	return true
}

func (s *Stopper) FinishTask() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.numTasks--
	s.drained.Broadcast()
}

func (s *Stopper) Stop() {
	s.mu.Lock()
	s.draining = true
	for s.numTasks > 0 {
		s.drained.Wait()
	}
	s.mu.Unlock()
	close(s.stopper)
	s.stop.Wait()
}

func main() {
	s := NewStopper()
	s.stop.Add(1)
	go func() {
		defer s.stop.Done()
		if s.StartTask() {
			s.FinishTask()
		}
		<-s.stopper
	}()
	s.Stop()
}
