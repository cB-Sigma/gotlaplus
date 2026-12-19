// Package cockroach13755 models a goroutine leak fixed in CockroachDB's
// tests.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/13755
//	Kind:     goroutine leak (waiting on a context nobody cancels)
//
// database/sql starts a goroutine for every query result that waits for the
// result's context to be cancelled, and closing the rows is what cancels it.
// A schema change test returned early with an error when the columns were
// not the expected ones, and on that path it never closed the rows, so the
// goroutine stayed behind. The fix closes the rows before returning the
// error.
package cockroach13755

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one query whose result is checked by the test. With fixed true
// the early error return closes the rows first.
func Model(fixed bool) func() {
	return func() {
		closeMu := tla.NewMutex("rows.closemu")
		closed := tla.NewVar("rows.closed", false)
		rowsDone := tla.NewChan[struct{}]("rows.ctx.Done", 0)

		closeRows := func() {
			closeMu.Lock()
			defer closeMu.Unlock()
			if closed.Load() {
				return
			}
			closed.Store(true)
			rowsDone.Close()
		}

		// The query returns rows and starts the goroutine that closes them
		// if the context ends first.
		tla.GoNamed("awaitDone", func() {
			rowsDone.Recv()
			closeRows()
		})

		// The schema change may or may not have taken effect yet.
		if columnsMatch := tla.Choose(true, false); !columnsMatch {
			if fixed {
				closeRows()
			}
			return // "incorrect columns"
		}
		closeRows()
	}
}
