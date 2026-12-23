// cockroachc2e36078 reproduces an order violation that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/2e360787f013010f39ee0804c772d216d546772e
//
// GRPCDial started a heartbeat worker for every new connection with
// Stopper.RunWorker, which adds to the stopper's WaitGroup. Nothing kept a
// dial from doing that while Stop was already waiting on the WaitGroup, or
// after it had returned, so the Add raced with the Wait and a worker could
// start on a stopper that had finished stopping.
// The fix starts the worker from inside RunTask: tasks are refused once the
// stopper is draining, and Stop waits for running tasks before it waits for
// workers.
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
	drain    *sync.Cond
	draining bool
	numTasks int
	stopper  chan struct{}
	stop     sync.WaitGroup
}

func NewStopper() *Stopper {
	s := &Stopper{stopper: make(chan struct{})}
	s.drain = sync.NewCond(&s.mu)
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

// RunTask runs f unless the stopper is draining, and reports whether it ran.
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
	s.numTasks--
	s.drain.Broadcast()
	s.mu.Unlock()
	return true
}

func (s *Stopper) ShouldStop() <-chan struct{} {
	return s.stopper
}

func (s *Stopper) Stop() {
	s.mu.Lock()
	s.draining = true
	for s.numTasks > 0 {
		s.drain.Wait()
	}
	s.mu.Unlock()

	close(s.stopper)
	s.stop.Wait()
	stopped = true
}

type Context struct {
	Stopper *Stopper
}

func (ctx *Context) runHeartbeat() {
	<-ctx.Stopper.ShouldStop()
}

func (ctx *Context) GRPCDial() {
	ctx.Stopper.RunTask(func() {
		ctx.Stopper.RunWorker(ctx.runHeartbeat)
	})
}

func main() {
	ctx := &Context{Stopper: NewStopper()}
	go ctx.GRPCDial()
	ctx.Stopper.Stop()
}
