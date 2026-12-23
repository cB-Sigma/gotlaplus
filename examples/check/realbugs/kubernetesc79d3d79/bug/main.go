// kubernetesc79d3d79 reproduces an order violation that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/79d3d795b512de861c01847fe75c4fc43d2d4f2d
//
// The ResourceConsumer of the autoscaling e2e tests runs background
// goroutines that keep sending "consume" requests until they are told to stop
// through a channel. CleanUp signalled the stop and carried on at once with
// deleting the consumer's service and controller. A goroutine that had
// already decided to send its next request did so afterwards.
//
// want: panic: consume request sent after CleanUp deleted the consumer
package main

import (
	"sync/atomic"
	"time"
)

type ResourceConsumer struct {
	cpu     chan int
	stopCPU chan int
	deleted atomic.Bool
}

func (rc *ResourceConsumer) sendConsumeCPURequest(millicores int) {
	if rc.deleted.Load() {
		panic("consume request sent after CleanUp deleted the consumer")
	}
}

func (rc *ResourceConsumer) makeConsumeCPURequests() {
	millicores := 0
	for {
		select {
		case millicores = <-rc.cpu:
		case <-time.After(time.Second):
			rc.sendConsumeCPURequest(millicores)
		case <-rc.stopCPU:
			return
		}
	}
}

func (rc *ResourceConsumer) CleanUp() {
	close(rc.stopCPU)
	// Delete the service and the replication controller.
	rc.deleted.Store(true)
}

func main() {
	rc := &ResourceConsumer{cpu: make(chan int), stopCPU: make(chan int)}
	go rc.makeConsumeCPURequests()
	// The constructor sets the initial load.
	rc.cpu <- 100
	rc.CleanUp()
}
