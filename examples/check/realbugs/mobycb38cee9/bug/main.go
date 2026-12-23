// mobycb38cee9 reproduces an order violation that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/b38cee9f9c79d1f12001348303b78462d99664ed
//
// To have a timer variable even when the client gave no "until" time, the
// events handler created a timer with duration zero and stopped it on the
// next line. A zero timer can fire before Stop runs, which leaves a value in
// its channel, and the handler's select then took that as the deadline and
// ended the stream at once.
//
// want: panic: the stream ended on a deadline nobody asked for
package main

import (
	"context"
	"time"
)

func getEvents(ctx context.Context) {
	timer := time.NewTimer(0)
	timer.Stop()

	select {
	case <-timer.C:
		panic("the stream ended on a deadline nobody asked for")
	case <-ctx.Done():
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	// The client goes away at some point.
	go cancel()
	getEvents(ctx)
}
