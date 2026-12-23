// cockroach18101 reproduces a goroutine leak that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/18101
//
// RESTORE split and scattered ranges in one goroutine and handed each
// finished span over a buffered channel to the loop that imports them. When
// the context was cancelled the import loop returned, but the sender did not
// look at the context and blocked once the buffer was full.
// The fix makes the send a select that also watches the context.
//
// want: ok
package main

import "context"

const spans = 3

func splitAndScatter(ctx context.Context, readyForImportCh chan int) {
	defer close(readyForImportCh)
	for span := 0; span < spans; span++ {
		select {
		case <-ctx.Done():
			return
		case readyForImportCh <- span:
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	readyForImportCh := make(chan int, 1)

	go splitAndScatter(ctx, readyForImportCh)

	// The restore may be cancelled at any moment.
	go cancel()

	// The import loop stops at the first span it handles after the context
	// has been cancelled.
	for range readyForImportCh {
		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}
