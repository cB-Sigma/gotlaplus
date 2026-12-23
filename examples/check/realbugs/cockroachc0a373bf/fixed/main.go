// cockroachc0a373bf reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/0a373bf1c1761d3ed1b18a58b9007161ac1d84ab
//
// The transaction coordinator keeps the spans a transaction has written, and
// the commit request it sends carries that same slice. When the client's
// context was cancelled while the commit was on its way, the heartbeat loop
// called tryAsyncAbort, which merged the spans in place under the
// coordinator's lock. The goroutine sending the commit does not hold that
// lock, so it could read the slice while it was being rewritten. The fix
// copies the slice before merging it.
//
// want: ok
package main

import (
	"context"
	"sync"
)

type Span struct {
	Key, EndKey int
}

type TxnCoordSender struct {
	sync.Mutex
	keys []Span
}

// MergeSpans sorts the spans it is given and merges them, rewriting the
// slice in place.
func MergeSpans(spans []Span) []Span {
	if spans[0].Key > spans[1].Key {
		spans[0], spans[1] = spans[1], spans[0]
	}
	return spans
}

func (tc *TxnCoordSender) tryAsyncAbort() {
	tc.Lock()
	// Clone the intents and merge the copy, which nobody else can see.
	intentSpans := make([]Span, len(tc.keys))
	copy(intentSpans, tc.keys)
	intentSpans = MergeSpans(intentSpans)
	tc.Unlock()
	_ = intentSpans
}

// heartbeatLoop aborts the transaction once the client's context is done.
func (tc *TxnCoordSender) heartbeatLoop(ctx context.Context) {
	<-ctx.Done()
	tc.tryAsyncAbort()
}

func main() {
	tc := &TxnCoordSender{keys: []Span{{Key: 2, EndKey: 3}, {Key: 1, EndKey: 2}}}
	ctx, cancel := context.WithCancel(context.Background())
	go tc.heartbeatLoop(ctx)

	// The commit request carries the coordinator's slice.
	intentSpans := tc.keys
	cancel()
	// The request is read on its way out.
	_ = intentSpans[0].Key
}
