// etcd3077 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/3077
//
// The raft node made its own stopped and done channels as the first thing in
// its run loop. The server loop that started the node uses those two fields
// when it shuts down, and nothing ordered the node's assignments before the
// server's reads. A server stopped right after starting could read the
// fields while they were being written, or see them still nil.
//
// want: data race
package main

type raftNode struct {
	stopped chan struct{}
	done    chan struct{}
}

func (r *raftNode) run() {
	r.stopped = make(chan struct{})
	r.done = make(chan struct{})
	<-r.stopped
	close(r.done)
}

type EtcdServer struct {
	r    raftNode
	stop chan struct{}
	done chan struct{}
}

func (s *EtcdServer) run() {
	go s.r.run()

	<-s.stop

	// Shutdown: tell the raft node to stop and wait for it.
	s.r.stopped <- struct{}{}
	<-s.r.done
	close(s.done)
}

func (s *EtcdServer) Stop() {
	s.stop <- struct{}{}
	<-s.done
}

func main() {
	s := &EtcdServer{
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	go s.run()
	s.Stop()
}
