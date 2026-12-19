// Package etcdc0b77b42 models a data race on the leader fields of etcd's
// standby mode.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/0b77b42cad99623940c93c5d3b80503de665c198
//	Kind:     data race (a pair of fields written by one goroutine and read by another)
//
// A standby node periodically syncs the cluster configuration and records
// the current leader's id and address in two plain fields. Its HTTP handler
// reads both fields to redirect client requests to the leader. Nothing
// synchronised the two, so a redirect could read the fields while a sync
// was writing them. The fix adds a read-write mutex and accessors that set
// and get the pair under it.
package etcdc0b77b42

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one cluster sync next to one redirected request.
func Model(fixed bool) func() {
	return func() {
		leaderInfo := race.New("standby.leader and leaderAddr")
		mu := tla.NewRWMutex("standby.mu")

		tla.GoNamed("syncCluster", func() {
			if fixed {
				mu.Lock()
				defer mu.Unlock()
			}
			leaderInfo.Write()
		})

		tla.GoNamed("serveRedirect", func() {
			if fixed {
				mu.RLock()
				defer mu.RUnlock()
			}
			leaderInfo.Read()
		})
	}
}
