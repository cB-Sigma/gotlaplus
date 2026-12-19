// Package cockroach35931 models a deadlock during flow cancellation fixed
// in CockroachDB's DistSQL.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/35931
//	Kind:     deadlock (cancellation blocked on a full channel)
//
// A processor with two inputs was waiting for a row on one of them while
// the other input's channel was full. Cancelling the flow pushed a
// cancellation message into each inbound stream in turn. When the full
// stream came first the push blocked, the stream the processor was reading
// never got its message, and neither side could move. The fix pushes each
// cancellation message from its own goroutine.
package cockroach35931

import "github.com/cB-Sigma/gotlaplus/tla"

const (
	row = iota
	cancelled
)

// Model is a two-input processor whose flow gets cancelled. With fixed true
// the cancellation messages are pushed concurrently.
func Model(fixed bool) func() {
	return func() {
		registryMu := tla.NewMutex("flowRegistry")
		left := tla.NewChan[int]("left", 1)
		right := tla.NewChan[int]("right", 1)

		// The left input already holds a row the processor has not asked
		// for yet.
		left.Send(row)

		tla.GoNamed("processor", func() {
			// It wants its next row from the right input.
			for {
				if msg, _ := right.Recv(); msg == cancelled {
					break
				}
			}
			// Told to stop, it drains its other input.
			for {
				if msg, _ := left.Recv(); msg == cancelled {
					break
				}
			}
		})

		// Flow.cancel: collect the pending streams under the registry lock.
		// They live in a map, so the order is up to the runtime.
		registryMu.Lock()
		receivers := []*tla.Chan[int]{left, right}
		if tla.Choose(false, true) {
			receivers = []*tla.Chan[int]{right, left}
		}
		registryMu.Unlock()

		for _, receiver := range receivers {
			if fixed {
				tla.GoNamed("pushCancel", func() { receiver.Send(cancelled) })
			} else {
				receiver.Send(cancelled)
			}
		}
	}
}
