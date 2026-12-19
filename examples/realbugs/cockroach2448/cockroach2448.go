// Package cockroach2448 models a deadlock between two event loops fixed in
// CockroachDB.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/2448
//	Kind:     deadlock (two goroutines each blocked on a send to the other)
//
// The MultiRaft loop sent every committed membership change to the store on
// an unbuffered events channel. The store handled an event by running its
// callback, which sends on a callback channel that only the MultiRaft loop
// reads. If a second entry committed while the store was still busy with the
// first, MultiRaft blocked sending the second event and the store blocked
// sending the callback. The fix queues events inside the MultiRaft loop and
// offers the whole batch as one more case of its select, so the loop keeps
// serving callbacks while events are waiting.
package cockroach2448

import "github.com/cB-Sigma/gotlaplus/tla"

const commits = 2

// Model runs the MultiRaft loop and the store's processRaft loop for two
// committed membership changes, then stops both. With fixed true events are
// queued and delivered in batches.
func Model(fixed bool) func() {
	return func() {
		stopper := tla.NewChan[struct{}]("stopper", 0)
		// Each message is the number of events it carries: always one in
		// the buggy design, a batch in the fixed one.
		events := tla.NewChan[int]("multiraft.Events", 0)
		callbacks := tla.NewChan[struct{}]("multiraft.callbackChan", 0)
		applied := tla.NewWaitGroup("callbacksApplied")
		applied.Add(commits)

		tla.GoNamed("multiraft", func() {
			committed, pendingEvents := 0, 0
			for {
				stopped := false
				cases := []tla.Case{
					stopper.OnRecv(func(struct{}, bool) { stopped = true }),
					callbacks.OnRecv(func(struct{}, bool) { applied.Done() }),
				}
				if pendingEvents > 0 {
					cases = append(cases, events.OnSend(pendingEvents, func() { pendingEvents = 0 }))
				}
				if committed < commits {
					// Otherwise there is raft work to do: another
					// membership change commits.
					cases = append(cases, tla.Default(func() {
						committed++
						if fixed {
							pendingEvents++
							return
						}
						tla.Select(
							events.OnSend(1, func() {}),
							stopper.OnRecv(func(struct{}, bool) { stopped = true }),
						)
					}))
				}
				tla.Select(cases...)
				if stopped {
					return
				}
			}
		})

		tla.GoNamed("store.processRaft", func() {
			for {
				stopped := false
				batch := 0
				tla.Select(
					events.OnRecv(func(n int, _ bool) { batch = n }),
					stopper.OnRecv(func(struct{}, bool) { stopped = true }),
				)
				for i := 0; i < batch && !stopped; i++ {
					// Apply the change, then hand the callback back to
					// the MultiRaft loop.
					tla.Select(
						callbacks.OnSend(struct{}{}, func() {}),
						stopper.OnRecv(func(struct{}, bool) { stopped = true }),
					)
				}
				if stopped {
					return
				}
			}
		})

		// The node shuts down once both changes have been fully applied.
		applied.Wait()
		stopper.Close()
	}
}
