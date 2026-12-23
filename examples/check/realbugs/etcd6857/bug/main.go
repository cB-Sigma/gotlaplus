// etcd6857 reproduces a goroutine leak that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/6857
//
// raft's Node.Status hands a reply channel to the node's event loop and
// waits for the answer. Once the node has been stopped the loop is gone, so
// a Status call that arrives afterwards blocks on its send for ever.
//
// want: goroutine leak
package main

type Status struct {
	ID uint64
}

type node struct {
	status chan chan Status
	stop   chan struct{}
	done   chan struct{}
}

func (n *node) run() {
	for {
		select {
		case c := <-n.status:
			c <- Status{ID: 1}
		case <-n.stop:
			close(n.done)
			return
		}
	}
}

func (n *node) Status() Status {
	c := make(chan Status)
	n.status <- c
	return <-c
}

func (n *node) Stop() {
	select {
	case n.stop <- struct{}{}:
	case <-n.done:
		return
	}
	<-n.done
}

func main() {
	n := &node{
		status: make(chan chan Status),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	go n.run()
	go func() {
		_ = n.Status()
	}()
	n.Stop()
}
