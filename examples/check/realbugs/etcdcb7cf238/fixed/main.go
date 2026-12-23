// etcdcb7cf238 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/b7cf2385e6874d07f32f183007e50f4448b7e3a2
//
// raftexample served client proposals and raft's Ready updates from a single
// select loop. Propose blocks until the raft node accepts the proposal, and
// a node without a leader accepts none: it only offers Ready, and needs it
// handled to get a leader elected. If the loop picked up a proposal first it
// blocked in Propose and stopped reading Ready, while the node was blocked
// writing Ready. The fix moves proposing into its own goroutine so the loop
// keeps draining Ready.
//
// want: ok
package main

import "sync"

type node struct {
	propc  chan string
	readyc chan string
}

// run is a node that has no leader until its first Ready has been handled.
func (n *node) run() {
	n.readyc <- "election"
	<-n.propc
}

// Propose returns once raft took the entry.
func (n *node) Propose(prop string) {
	n.propc <- prop
}

func (n *node) Ready() <-chan string { return n.readyc }

type raftNode struct {
	proposeC chan string
	node     *node
}

func (rc *raftNode) serveChannels(wg *sync.WaitGroup) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		prop := <-rc.proposeC
		rc.node.Propose(prop)
	}()
	<-rc.node.Ready()
}

func main() {
	rc := &raftNode{
		proposeC: make(chan string),
		node:     &node{propc: make(chan string), readyc: make(chan string)},
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		rc.node.run()
	}()
	go func() {
		defer wg.Done()
		// The client.
		rc.proposeC <- "put k v"
	}()
	rc.serveChannels(&wg)
	wg.Wait()
}
