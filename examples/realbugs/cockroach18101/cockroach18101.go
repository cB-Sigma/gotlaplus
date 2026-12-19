// Package cockroach18101 models a goroutine leak fixed in CockroachDB's
// RESTORE.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/18101
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// RESTORE split and scattered ranges in one goroutine and handed each
// finished span over a buffered channel to the loop that imports them. When
// the context was cancelled the import loop returned, but the sender did not
// look at the context and blocked once the buffer was full. The fix makes
// the send a select that also watches the context.
package cockroach18101

import "github.com/cB-Sigma/gotlaplus/tla"

const (
	spans      = 3
	bufferSize = 1
)

// Model is one restore whose context may be cancelled at any moment. With
// fixed true the sender gives up when the context is done.
func Model(fixed bool) func() {
	return func() {
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)
		readyForImport := tla.NewChan[int]("readyForImportCh", bufferSize)

		tla.GoNamed("splitAndScatter", func() {
			defer readyForImport.Close()
			for span := 0; span < spans; span++ {
				if !fixed {
					readyForImport.Send(span)
					continue
				}
				cancelled := false
				tla.Select(
					ctxDone.OnRecv(func(struct{}, bool) { cancelled = true }),
					readyForImport.OnSend(span, func() {}),
				)
				if cancelled {
					return
				}
			}
		})

		tla.GoNamed("cancel", func() {
			ctxDone.Close()
		})

		// The import loop stops at the first span it handles after the
		// context has been cancelled.
		for range readyForImport.All() {
			cancelled := false
			tla.Select(
				ctxDone.OnRecv(func(struct{}, bool) { cancelled = true }),
				tla.Default(func() {}),
			)
			if cancelled {
				return
			}
		}
	}
}
