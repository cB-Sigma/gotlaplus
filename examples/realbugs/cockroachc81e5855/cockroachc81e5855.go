// Package cockroachc81e5855 models a data race fixed in CockroachDB's node
// startup.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/81e5855770d4f80dd9919278049aee5cb4afe47c
//	Kind:     data race (an object owned by one goroutine used from another)
//
// A gossip resolver is not safe for concurrent use: GetAddress marks the
// resolver as exhausted. Gossip owns the resolvers and calls GetAddress from
// its bootstrap goroutine, under the gossip mutex. To detect a node told to
// join itself, initStores also called GetAddress on the first resolver, from
// the goroutine starting the node and without that mutex. The fix compares
// the resolver's configured address string instead, which never changes.
package cockroachc81e5855

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is a node starting while gossip bootstraps. With fixed true
// initStores only looks at the resolver's immutable address.
func Model(fixed bool) func() {
	return func() {
		exhausted := race.New("socketResolver.exhausted")
		gossipMu := tla.NewMutex("gossip")

		tla.GoNamed("gossip bootstrap", func() {
			gossipMu.Lock()
			exhausted.Read()  // IsExhausted
			exhausted.Write() // GetAddress
			gossipMu.Unlock()
		})

		// initStores: is the only resolver pointing at this node?
		if !fixed {
			exhausted.Write() // GetAddress
		}
		// With the fix this is resolver.Addr(), a field set once when the
		// resolver was created.
	}
}
