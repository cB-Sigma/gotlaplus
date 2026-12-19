// Package cockroach4407 models a WaitGroup misuse fixed in CockroachDB.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/4407
//	Kind:     order violation (WaitGroup.Add racing with Wait)
//
// The gossip server starts a sender worker on the node's stopper for every
// incoming connection. RunWorker is just Add(1) on the stopper's WaitGroup
// plus a goroutine, and Stop calls Wait on that group. A connection that
// arrived during shutdown could call Add while Stop was in Wait, or after
// Wait had returned, so a worker was started on a stopper that had already
// finished waiting for its workers. The fix starts the worker from inside
// RunTask: tasks are refused once the stopper is draining, and Stop does not
// reach Wait until running tasks are done.
package cockroach4407

import "github.com/cB-Sigma/gotlaplus/tla"

type stopper struct {
	mu       *tla.Mutex
	drained  *tla.Cond
	draining *tla.Var[bool]
	numTasks *tla.Var[int]
	stopC    *tla.Chan[struct{}]
	workers  *tla.WaitGroup
	// waited is set once Stop has finished waiting for the workers.
	waited *tla.Var[bool]
}

func newStopper() *stopper {
	s := &stopper{
		mu:       tla.NewMutex("stopper.mu"),
		draining: tla.NewVar("draining", false),
		numTasks: tla.NewVar("numTasks", 0),
		stopC:    tla.NewChan[struct{}]("stopper", 0),
		workers:  tla.NewWaitGroup("stop"),
		waited:   tla.NewVar("workers waited for", false),
	}
	s.drained = tla.NewCond("drained", s.mu)
	return s
}

func (s *stopper) runWorker(f func()) {
	tla.Assert(!s.waited.Load(), "worker added after Stop had waited for all workers")
	s.workers.Go(f)
}

// runTask runs f unless the stopper is draining, and reports whether it did.
func (s *stopper) runTask(f func()) bool {
	s.mu.Lock()
	if s.draining.Load() {
		s.mu.Unlock()
		return false
	}
	s.numTasks.Update(func(n int) int { return n + 1 })
	s.mu.Unlock()

	f()

	s.mu.Lock()
	s.numTasks.Update(func(n int) int { return n - 1 })
	s.drained.Broadcast()
	s.mu.Unlock()
	return true
}

func (s *stopper) stop() {
	// Quiesce: refuse new tasks and wait for the running ones.
	s.mu.Lock()
	s.draining.Store(true)
	for s.numTasks.Load() > 0 {
		s.drained.Wait()
	}
	s.mu.Unlock()

	s.stopC.Close()
	s.workers.Wait()
	s.waited.Store(true)
}

// Model has one gossip connection arrive while the node shuts down. With
// fixed true the gossip server starts its worker inside a task.
func Model(fixed bool) func() {
	return func() {
		s := newStopper()
		gossipSender := func() {
			s.stopC.Recv() // send gossip until the stopper says stop
		}

		tla.GoNamed("Gossip", func() {
			if fixed {
				s.runTask(func() { s.runWorker(gossipSender) })
			} else {
				s.runWorker(gossipSender)
			}
		})

		s.stop()
	}
}
