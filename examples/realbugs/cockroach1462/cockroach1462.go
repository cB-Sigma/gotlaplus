// Package cockroach1462 models a shutdown deadlock fixed in CockroachDB's
// multiraft tests.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/1462
//	Kind:     deadlock (a worker stuck on a send while Stop waits for it)
//
// A test transport ran a worker that published an event for every message
// on an unbuffered channel, and that send did not watch the stopper. The
// reader of the events did watch it and returned as soon as the stopper
// was told to stop. If the worker was about to send at that moment it
// blocked for ever, and Stop never returned because it waits for every
// worker. The fix runs the handling of each message as a stopper task:
// Stop first waits for running tasks while the reader is still there, and
// tasks are refused once draining has begun.
package cockroach1462

import "github.com/cB-Sigma/gotlaplus/tla"

const messages = 2

// Model runs the transport worker, the event reader and Stop. With fixed
// true each message is handled between StartTask and FinishTask.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("stopper.mu")
		drained := tla.NewCond("stopper.drained", mu)
		draining := tla.NewVar("draining", false)
		numTasks := tla.NewVar("numTasks", 0)
		shouldStop := tla.NewChan[struct{}]("stopper.shouldStop", 0)
		workers := tla.NewWaitGroup("stopper.workers")
		events := tla.NewChan[int]("transport.Events", 0)

		startTask := func() bool {
			mu.Lock()
			defer mu.Unlock()
			if draining.Load() {
				return false
			}
			numTasks.Update(func(n int) int { return n + 1 })
			return true
		}
		finishTask := func() {
			mu.Lock()
			numTasks.Update(func(n int) int { return n - 1 })
			drained.Broadcast()
			mu.Unlock()
		}

		workers.Add(1)
		tla.GoNamed("transport", func() {
			defer workers.Done()
			for msg := 0; msg < messages; msg++ {
				stopped := false
				tla.Select(
					shouldStop.OnRecv(func(struct{}, bool) { stopped = true }),
					tla.Default(func() {}), // a message has arrived
				)
				if stopped {
					return
				}
				if !fixed {
					events.Send(msg)
					continue
				}
				if startTask() {
					events.Send(msg)
					finishTask()
				}
			}
		})

		workers.Add(1)
		tla.GoNamed("eventReader", func() {
			defer workers.Done()
			for {
				stopped := false
				tla.Select(
					events.OnRecv(func(int, bool) {}),
					shouldStop.OnRecv(func(struct{}, bool) { stopped = true }),
				)
				if stopped {
					return
				}
			}
		})

		// Stop: drain the tasks, tell the workers, wait for them.
		mu.Lock()
		draining.Store(true)
		for numTasks.Load() > 0 {
			drained.Wait()
		}
		mu.Unlock()
		shouldStop.Close()
		workers.Wait()
	}
}
