// Package cockroach13197 models a goroutine leak fixed in CockroachDB's
// tests.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/13197
//	Kind:     goroutine leak (waiting on a context nobody cancels)
//
// Since Go 1.8, database/sql starts a goroutine for every transaction that
// waits for the transaction's context to be cancelled, and Commit or
// Rollback is what cancels it. A few tests began a transaction and returned
// without finishing it, so that goroutine stayed behind and the leak checker
// failed the test. The fix adds the missing Rollback calls.
package cockroach13197

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a test that begins a transaction and uses it. With fixed true it
// rolls the transaction back before returning.
func Model(fixed bool) func() {
	return func() {
		// Begin derives a cancellable context for the transaction and
		// starts the goroutine that watches it.
		txDone := tla.NewChan[struct{}]("tx.ctx.Done", 0)
		tla.GoNamed("awaitDone", func() {
			txDone.Recv()
		})

		// ... the test runs its statements here ...

		if fixed {
			// Rollback closes the transaction, which cancels its context.
			txDone.Close()
		}
	}
}
