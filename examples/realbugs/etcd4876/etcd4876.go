// Package etcd4876 models a data race on a package variable fixed in etcd.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/4876
//	Kind:     data race (test changes a global while server goroutines read it)
//
// A watch test shortened v3rpc.ProgressReportInterval after it had already
// started the cluster and opened a watcher. Each watch stream on the server
// reads that variable when its send loop starts, so the test's write could
// land in the middle of a read. The fix moves the assignment to the top of
// the test, before the cluster exists, and restores the old value only after
// the cluster has been terminated. It also turns the store into an atomic
// one, but the send loop's read stayed a plain read, so it is the new order
// that the model relies on.
package etcd4876

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the progress-notify test: one cluster with one watch stream. With
// fixed true the interval is set before the cluster starts.
func Model(fixed bool) func() {
	return func() {
		interval := race.New("ProgressReportInterval")
		var cluster tla.WaitGroup

		if fixed {
			interval.Write()
		}

		// NewClusterV3 and the first watch: the server starts a send loop
		// for the stream, which reads the interval to build its ticker.
		cluster.Go(func() {
			interval.Read()
		})

		if !fixed {
			interval.Write()
		}

		// Deferred calls: terminate the cluster, then put the old value back.
		cluster.Wait()
		interval.Write()
	}
}
