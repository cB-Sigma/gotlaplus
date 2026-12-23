// etcdc0b77b42 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/0b77b42cad99623940c93c5d3b80503de665c198
//
// A standby node periodically syncs the cluster configuration and records
// the current leader's id and address in two plain fields. Its HTTP handler
// reads both fields to redirect client requests to the leader. Nothing
// synchronised the two, so a redirect could read the fields while a sync was
// writing them.
//
// want: data race
package main

import "sync"

type standby struct {
	leader     int64
	leaderAddr string
}

// syncCluster asks the cluster for its configuration and its leader.
func (s *standby) syncCluster() {
	s.leader = 2
	s.leaderAddr = "http://node2:7001"
}

// ServeHTTP redirects a client request to the leader.
func (s *standby) ServeHTTP() string {
	if s.leader == 0 {
		return "no leader in the cluster"
	}
	return "redirect to " + s.leaderAddr
}

func main() {
	s := &standby{leader: 1, leaderAddr: "http://node1:7001"}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.syncCluster()
	}()
	_ = s.ServeHTTP()
	wg.Wait()
}
