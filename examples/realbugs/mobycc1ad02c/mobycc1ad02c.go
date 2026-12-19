// Package mobycc1ad02c models a data race in the CloudWatch Logs mock used
// by Docker's awslogs driver tests.
//
//	Upstream: https://github.com/moby/moby/commit/c1ad02ccc8791b3c517aa37223d27792863cbf17
//	Kind:     data race (a buffer is handed to another goroutine and then reused)
//
// The mock client passed the PutLogEvents input it was given straight to the
// test over a channel. The input's event slice belongs to the driver's
// batching goroutine, which reuses it for the next batch as soon as the call
// returns, while the test is still inspecting what it received. The fix has
// the mock copy the events before handing them over.
package mobycc1ad02c

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model publishes one batch and starts collecting the next.
func Model(fixed bool) func() {
	return func() {
		events := race.New("batch events")
		argument := tla.NewChan[struct{}]("putLogEventsArgument", 1)
		result := tla.NewChan[struct{}]("putLogEventsResult", 1)

		tla.GoNamed("batcher", func() {
			events.Write() // collect a batch
			// PutLogEvents on the mock.
			if fixed {
				events.Read() // copy the events
			}
			argument.Send(struct{}{})
			result.Recv()
			events.Write() // reuse the slice for the next batch
		})

		// The test.
		argument.Recv()
		result.Send(struct{}{})
		if !fixed {
			// Look at the events it was handed; with the fix these are
			// a private copy.
			events.Read()
		}
	}
}
