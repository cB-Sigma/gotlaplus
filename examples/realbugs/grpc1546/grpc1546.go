// Package grpc1546 models concurrent WriteStatus calls closing a channel
// twice in grpc-go's http.Handler based server transport.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1546
//	Kind:     double close / send on closed channel (a check and its flag update split apart)
//
// WriteStatus checks a streamDone flag under a mutex, hands the status to
// the handler goroutine through the writes channel, closes that channel and
// only then sets streamDone. Two calls at the same time, which happens when
// two SendMsg calls on one stream both fail, could both see the flag unset.
// The second then sent on or closed a channel the first had already closed,
// and the server panicked. The fix sets streamDone in the same critical
// section as the check.
package grpc1546

import "github.com/cB-Sigma/gotlaplus/tla"

// Model calls WriteStatus from two goroutines. The transport's own closed
// channel is left out because nothing closes the transport here.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("ht.mu")
		streamDone := tla.NewVar("ht.streamDone", false)
		writes := tla.NewChan[string]("ht.writes", 0)

		tla.GoNamed("runStream", func() {
			// The handler goroutine runs what it is given until the
			// channel is closed.
			for range writes.All() {
			}
		})

		writeStatus := func() {
			mu.Lock()
			if streamDone.Load() {
				mu.Unlock()
				return
			}
			if fixed {
				streamDone.Store(true)
			}
			mu.Unlock()

			writes.Send("write status and trailers") // ht.do
			writes.Close()

			if !fixed {
				mu.Lock()
				streamDone.Store(true)
				mu.Unlock()
			}
		}

		tla.GoNamed("SendMsg1", writeStatus)
		tla.GoNamed("SendMsg2", writeStatus)
	}
}
