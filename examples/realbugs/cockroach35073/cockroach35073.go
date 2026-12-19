// Package cockroach35073 models a blocked producer fixed in CockroachDB's
// DistSQL outbox.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/35073
//	Kind:     deadlock (a producer blocked on a channel its consumer abandoned)
//
// An outbox reads rows from a buffered RowChannel and forwards them to
// another node. Producers may start pushing as soon as the outbox is
// started. If the outbox failed to connect during startup it returned
// before it had arranged to mark the channel as closed by its consumer, so
// a producer that had filled the buffer stayed blocked on its next push.
// The fix defers ConsumerClosed at the very top of the outbox's main loop,
// so every exit path releases the producers.
package cockroach35073

import "github.com/cB-Sigma/gotlaplus/tla"

const (
	rows       = 3
	bufferSize = 1
)

// Model is one producer pushing rows into an outbox that may fail to
// connect. With fixed true the outbox always calls ConsumerClosed.
func Model(fixed bool) func() {
	return func() {
		data := tla.NewChan[int]("rowChannel.dataChan", bufferSize)
		consumerClosed := tla.NewVar("consumerClosed", false)

		closeConsumer := func() {
			consumerClosed.Store(true)
			// Take one message out, to release a producer blocked on a
			// full buffer.
			tla.Select(data.OnRecv(func(int, bool) {}), tla.Default(func() {}))
		}

		tla.GoNamed("producer", func() {
			for row := 0; row < rows; row++ {
				if consumerClosed.Load() {
					break
				}
				data.Send(row)
			}
			data.Close() // ProducerDone
		})

		tla.GoNamed("outbox", func() {
			if connected := tla.Choose(true, false); !connected {
				if fixed {
					closeConsumer()
				}
				return
			}
			for range data.All() {
				// forward the row to the remote node
			}
			closeConsumer()
		})
	}
}
