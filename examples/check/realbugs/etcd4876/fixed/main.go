// etcd4876 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/4876
//
// A watch test shortened v3rpc.ProgressReportInterval after it had already
// started the cluster and opened a watcher. Each watch stream on the server
// reads that variable when its send loop starts, so the test's write could
// land in the middle of a read.
// The fix moves the assignment to the top of the test, before the cluster
// exists, and restores the old value only after the cluster has been
// terminated.
//
// want: ok
package main

import (
	"sync"
	"time"
)

// ProgressReportInterval is how often an idle watcher is sent a progress
// notification.
var ProgressReportInterval = 100 * time.Millisecond

type ClusterV3 struct {
	streams sync.WaitGroup
}

// sendLoop serves one watch stream.
func (c *ClusterV3) sendLoop() {
	defer c.streams.Done()
	progressTicker := time.NewTicker(ProgressReportInterval)
	defer progressTicker.Stop()
}

// Watch opens a watch stream, for which the server starts a send loop.
func (c *ClusterV3) Watch() {
	c.streams.Add(1)
	go c.sendLoop()
}

func (c *ClusterV3) Terminate() {
	c.streams.Wait()
}

func main() {
	oldpi := ProgressReportInterval
	ProgressReportInterval = 3 * time.Millisecond
	defer func() { ProgressReportInterval = oldpi }()

	clus := &ClusterV3{}
	defer clus.Terminate()

	clus.Watch()
}
