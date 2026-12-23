// etcdc0b77b42 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/0b77b42cad99623940c93c5d3b80503de665c198
//
// A standby node periodically syncs the cluster configuration and records
// the current leader's id and address in two plain fields. Its HTTP handler
// reads both fields to redirect client requests to the leader. Nothing
// synchronised the two, so a redirect could read the fields while a sync was
// writing them.
// The fix adds a read-write mutex and accessors that set and get the pair
// under it.
//
// want: ok
package main

import "sync"

type standby struct {
	leader     int64
	leaderAddr string
	mu         sync.RWMutex
}

func (s *standby) leaderInfo() (int64, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.leader, s.leaderAddr
}

func (s *standby) setLeaderInfo(leader int64, leaderAddr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leader, s.leaderAddr = leader, leaderAddr
}

// syncCluster asks the cluster for its configuration and its leader.
func (s *standby) syncCluster() {
	s.setLeaderInfo(2, "http://node2:7001")
}

// ServeHTTP redirects a client request to the leader.
func (s *standby) ServeHTTP() string {
	leader, leaderAddr := s.leaderInfo()
	if leader == 0 {
		return "no leader in the cluster"
	}
	return "redirect to " + leaderAddr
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
