// Package cockroachc0a373bf models a data race fixed in CockroachDB's
// transaction coordinator.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/0a373bf1c1761d3ed1b18a58b9007161ac1d84ab
//	Kind:     data race (a slice sorted in place while a request still reads it)
//
// The coordinator keeps the spans a transaction has written, and the commit
// request it sends carries that same slice. When the client's context was
// cancelled while the commit was on its way, the heartbeat loop called
// tryAsyncAbort, which merged the spans in place under the coordinator's
// lock. The goroutine sending the commit does not hold that lock, so it could
// read the slice while it was being rewritten. The fix copies the slice
// before merging it.
package cockroachc0a373bf

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one commit whose context is cancelled as it is sent. With fixed
// true tryAsyncAbort merges a private copy of the spans.
func Model(fixed bool) func() {
	return func() {
		spans := race.New("intent spans")
		coordMu := tla.NewMutex("coordinator")
		cancelled := tla.NewChan[struct{}]("ctx.Done", 0)

		tla.GoNamed("heartbeat", func() {
			// The heartbeat loop notices the cancelled context and aborts
			// the transaction.
			cancelled.Recv()
			coordMu.Lock()
			if fixed {
				// Copy the spans, then merge the copy, which nobody else
				// can see.
				spans.Read()
			} else {
				// MergeSpans sorts and rewrites the slice it is given.
				spans.Write()
			}
			coordMu.Unlock()
		})

		// The client cancels its context and sends the commit anyway. The
		// request holds the coordinator's slice and is read on its way out.
		cancelled.Close()
		spans.Read()
	}
}
