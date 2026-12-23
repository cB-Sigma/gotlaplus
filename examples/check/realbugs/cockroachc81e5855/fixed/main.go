// cockroachc81e5855 reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/81e5855770d4f80dd9919278049aee5cb4afe47c
//
// A gossip resolver is not safe for concurrent use: GetAddress marks the
// resolver as exhausted. Gossip owns the resolvers and calls GetAddress from
// its bootstrap goroutine, under the gossip mutex. To detect a node told to
// join itself, initStores also called GetAddress on the first resolver, from
// the goroutine starting the node and without that mutex.
// The fix compares the resolver's configured address string instead, which
// never changes.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

type socketResolver struct {
	addr      string
	exhausted bool
}

func (sr *socketResolver) Addr() string { return sr.addr }

func (sr *socketResolver) IsExhausted() bool { return sr.exhausted }

// GetAddress returns the address and marks the resolver as used up.
func (sr *socketResolver) GetAddress() string {
	sr.exhausted = true
	return sr.addr
}

type Gossip struct {
	mu        sync.Mutex
	resolvers []*socketResolver
}

func (g *Gossip) bootstrap() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, r := range g.resolvers {
		if !r.IsExhausted() {
			_ = r.GetAddress()
		}
	}
}

type Node struct {
	addr string
}

// initStores refuses to start a node that was told to join itself.
func (n *Node) initStores(resolvers []*socketResolver) error {
	if len(resolvers) == 1 && resolvers[0].Addr() == n.addr {
		return errors.New("cannot join self")
	}
	return nil
}

func main() {
	resolvers := []*socketResolver{{addr: "node2:26257"}}
	g := &Gossip{resolvers: resolvers}
	n := &Node{addr: "node1:26257"}

	go g.bootstrap()
	_ = n.initStores(resolvers)
}
