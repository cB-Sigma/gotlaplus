// Package cockroach25456 models a blocking bug fixed in CockroachDB's
// consistency queue.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/25456
//	Kind:     deadlock (a blocking receive where a poll was meant)
//
// When a consistency check failed, the queue wanted to know whether the
// store was shutting down, to decide if the error was worth logging. It
// asked by receiving from the stopper's quiesce channel, which blocks until
// the store really is shutting down, so the queue stopped processing after
// the first failed check. The fix turns the receive into a select with a
// default case.
package cockroach25456

import "github.com/cB-Sigma/gotlaplus/tla"

// Model processes two replicas and then shuts the store down. With fixed
// true the shutdown check does not block.
func Model(fixed bool) func() {
	return func() {
		quiesce := tla.NewChan[struct{}]("stopper.shouldQuiesce", 0)
		processed := tla.NewChan[struct{}]("processed", 0)

		tla.GoNamed("consistencyQueue", func() {
			for replica := 0; replica < 2; replica++ {
				if checkFailed := tla.Choose(false, true); !checkFailed {
					continue
				}
				if !fixed {
					quiesce.Recv()
					continue
				}
				tla.Select(
					quiesce.OnRecv(func(struct{}, bool) {}), // shutting down: stay quiet
					tla.Default(func() {}),                  // log and return the error
				)
			}
			processed.Close()
		})

		// The store only shuts down after the queue has done its work.
		processed.Recv()
		quiesce.Close()
	}
}
