// cockroach584 reproduces a goroutine leak that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/584
//
// The gossip bootstrap and manage loops lock the gossip mutex on every
// iteration and leave the loop when they find the instance closed. That
// exit path did not unlock the mutex, so whichever loop noticed the
// shutdown first left the other one blocked on the lock.
// The fix adds the unlock before the break.
//
// want: ok
package main

import "sync"

type Gossip struct {
	mu     sync.Mutex
	closed bool
}

func (g *Gossip) bootstrap() {
	for i := 0; i < 2; i++ {
		g.mu.Lock()
		if g.closed {
			g.mu.Unlock()
			break
		}
		// Pick a bootstrap address and connect to it.
		g.mu.Unlock()
	}
}

func (g *Gossip) manage() {
	for i := 0; i < 2; i++ {
		g.mu.Lock()
		if g.closed {
			g.mu.Unlock()
			break
		}
		// Cull the least useful peer.
		g.mu.Unlock()
	}
}

func (g *Gossip) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
}

func main() {
	g := &Gossip{}
	go g.bootstrap()
	go g.manage()
	g.Close()
}
