// Package cockroachc2e36078 models a shutdown race fixed in CockroachDB's
// RPC context.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/2e360787f013010f39ee0804c772d216d546772e
//	Kind:     order violation (a worker registered while Stop is waiting for workers)
//
// GRPCDial started a heartbeat worker for every new connection with
// Stopper.RunWorker, which adds to the stopper's WaitGroup. Nothing kept a
// dial from doing that while Stop was already waiting on the WaitGroup, or
// after it had returned, so the Add raced with the Wait and a worker could
// start on a stopper that had finished stopping. The fix starts the worker
// from inside RunTask: tasks are refused once the stopper is draining, and
// Stop waits for running tasks before it waits for workers.
package cockroachc2e36078

import "github.com/cB-Sigma/gotlaplus/tla"

type stopper struct {
	mu       *tla.Mutex
	drained  *tla.Cond
	draining *tla.Var[bool]
	tasks    *tla.Var[int]
	stopC    *tla.Chan[struct{}]
	workers  *tla.WaitGroup
	// workersDone is set once Stop has finished waiting for workers.
	workersDone *tla.Var[bool]
}

func newStopper() *stopper {
	mu := tla.NewMutex("stopper")
	return &stopper{
		mu:          mu,
		drained:     tla.NewCond("no tasks", mu),
		draining:    tla.NewVar("draining", false),
		tasks:       tla.NewVar("tasks", 0),
		stopC:       tla.NewChan[struct{}]("ShouldStop", 0),
		workers:     tla.NewWaitGroup("workers"),
		workersDone: tla.NewVar("Stop finished waiting for workers", false),
	}
}

func (s *stopper) runWorker(f func()) {
	tla.Assert(!s.workersDone.Load(), "RunWorker after Stop has waited for the workers")
	s.workers.Add(1)
	tla.GoNamed("heartbeat worker", func() {
		defer s.workers.Done()
		f()
	})
}

// runTask runs f unless the stopper is draining, and reports whether it ran.
func (s *stopper) runTask(f func()) bool {
	s.mu.Lock()
	if s.draining.Load() {
		s.mu.Unlock()
		return false
	}
	s.tasks.Update(func(n int) int { return n + 1 })
	s.mu.Unlock()

	f()

	s.mu.Lock()
	s.tasks.Update(func(n int) int { return n - 1 })
	s.drained.Broadcast()
	s.mu.Unlock()
	return true
}

func (s *stopper) stop() {
	s.mu.Lock()
	s.draining.Store(true)
	for s.tasks.Load() > 0 {
		s.drained.Wait()
	}
	s.mu.Unlock()

	s.stopC.Close()
	s.workers.Wait()
	s.workersDone.Store(true)
}

// Model is one GRPCDial racing with the server's shutdown. With fixed true
// the heartbeat worker is started from inside a task.
func Model(fixed bool) func() {
	return func() {
		s := newStopper()

		tla.GoNamed("GRPCDial", func() {
			startHeartbeat := func() {
				s.runWorker(func() {
					// runHeartbeat returns when the stopper stops.
					s.stopC.Recv()
				})
			}
			if fixed {
				s.runTask(startHeartbeat)
			} else {
				startHeartbeat()
			}
		})

		s.stop()
	}
}
