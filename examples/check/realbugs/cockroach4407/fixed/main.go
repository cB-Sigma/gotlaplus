// cockroach4407 reproduces an order violation that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/4407
//
// The gossip server starts a sender worker on the node's stopper for every
// incoming connection. RunWorker is just Add(1) on the stopper's WaitGroup
// plus a goroutine, and Stop calls Wait on that group. A connection that
// arrived during shutdown could call Add while Stop was in Wait, or after
// Wait had returned, so a worker was started on a stopper that had already
// finished waiting for its workers.
// The fix starts the worker from inside RunTask: tasks are refused once the
// stopper is draining, and Stop does not reach Wait until running tasks are
// done.
//
// want: ok
package main

import "sync"

// stopped is set when Stop has returned, and workers counts the workers
// that have been started and have not finished. They exist for the rule
// below.
var (
	stopped bool
	workers int
)

// StopWaitsForWorkers says no worker runs once Stop has returned.
func StopWaitsForWorkers() bool {
	return !(stopped && workers > 0)
}

type Stopper struct {
	mu       sync.Mutex
	drained  *sync.Cond
	draining bool
	numTasks int
	stopper  chan struct{}
	stop     sync.WaitGroup // workers
}

func NewStopper() *Stopper {
	s := &Stopper{stopper: make(chan struct{})}
	s.drained = sync.NewCond(&s.mu)
	return s
}

func (s *Stopper) RunWorker(f func()) {
	s.stop.Add(1)
	workers++
	go func() {
		defer s.stop.Done()
		f()
		workers--
	}()
}

// RunTask runs f unless the stopper is draining, and reports whether it did.
func (s *Stopper) RunTask(f func()) bool {
	s.mu.Lock()
	if s.draining {
		s.mu.Unlock()
		return false
	}
	s.numTasks++
	s.mu.Unlock()

	f()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.numTasks--
	s.drained.Broadcast()
	return true
}

func (s *Stopper) Stop() {
	// Quiesce: refuse new tasks and wait for the running ones.
	s.mu.Lock()
	s.draining = true
	for s.numTasks > 0 {
		s.drained.Wait()
	}
	s.mu.Unlock()

	close(s.stopper)
	s.stop.Wait()
	stopped = true
}

func main() {
	s := NewStopper()
	gossipSender := func() {
		<-s.stopper // send gossip until the stopper says stop
	}

	// A gossip connection arrives while the node shuts down.
	go func() {
		s.RunTask(func() {
			s.RunWorker(gossipSender)
		})
	}()

	s.Stop()
}
