// cockroach1055 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/1055
//
// Stopper.Stop held the stopper's mutex while it waited for all workers to
// report that they had stopped. StartTask checked the draining flag without
// the mutex and then took the mutex, so a worker that read the flag just
// before Stop set it blocked on the mutex and never got to report.
//
// want: deadlock
package main

import (
	"sync"
	"sync/atomic"
)

type Stopper struct {
	mu       sync.Mutex
	stopper  chan struct{}
	stop     sync.WaitGroup // workers
	draining int32
	drain    sync.WaitGroup // running tasks
}

func NewStopper() *Stopper {
	s := &Stopper{stopper: make(chan struct{})}
	return s
}

func (s *Stopper) StartTask() bool {
	if atomic.LoadInt32(&s.draining) != 0 {
		return false
	}
	s.mu.Lock()
	s.drain.Add(1)
	s.mu.Unlock()
	return true
}

func (s *Stopper) FinishTask() {
	s.drain.Done()
}

func (s *Stopper) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	atomic.StoreInt32(&s.draining, 1)
	s.drain.Wait()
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
