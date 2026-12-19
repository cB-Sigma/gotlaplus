// Package cockroach1055 models a shutdown deadlock fixed in CockroachDB's
// Stopper.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/1055
//	Kind:     deadlock (a mutex held while waiting on a WaitGroup)
//
// Stop held the stopper's mutex while it waited for all workers to report
// that they had stopped. StartTask checked the draining flag without the
// mutex and then took the mutex, so a worker that read the flag just before
// Stop set it blocked on the mutex and never got to report. The fix keeps the
// task count and the draining flag under the mutex, waits for tasks with a
// condition variable, and no longer holds the mutex while waiting for
// workers.
package cockroach1055

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one worker that starts a task and then waits to be stopped,
// against one call to Stop. With fixed true the stopper is the patched one.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("stopper.mu")
		shouldStop := tla.NewChan[struct{}]("stopper.shouldStop", 0)
		workers := tla.NewWaitGroup("stopper.workers")

		// Buggy design: an atomic flag and a WaitGroup of running tasks.
		draining := tla.NewVar("draining", false)
		tasks := tla.NewWaitGroup("stopper.tasks")

		// Fixed design: a task counter and a condition variable under mu.
		numTasks := tla.NewVar("numTasks", 0)
		drained := tla.NewCond("stopper.drained", mu)

		startTask := func() bool {
			if !fixed {
				if draining.Load() {
					return false
				}
				mu.Lock()
				tasks.Add(1)
				mu.Unlock()
				return true
			}
			mu.Lock()
			defer mu.Unlock()
			if draining.Load() {
				return false
			}
			numTasks.Update(func(n int) int { return n + 1 })
			return true
		}
		finishTask := func() {
			if !fixed {
				tasks.Done()
				return
			}
			mu.Lock()
			numTasks.Update(func(n int) int { return n - 1 })
			drained.Broadcast()
			mu.Unlock()
		}
		stop := func() {
			if !fixed {
				mu.Lock()
				draining.Store(true)
				tasks.Wait()
				shouldStop.Close()
				workers.Wait()
				mu.Unlock()
				return
			}
			mu.Lock()
			draining.Store(true)
			for numTasks.Load() > 0 {
				drained.Wait()
			}
			mu.Unlock()
			shouldStop.Close()
			workers.Wait()
		}

		workers.Add(1)
		tla.GoNamed("worker", func() {
			if startTask() {
				finishTask()
			}
			shouldStop.Recv()
			workers.Done()
		})

		stop()
	}
}
