// kubernetes58107 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/58107
//
// Each resource quota worker took the read side of workerLock and then
// blocked in queue.Get until an item arrived, so an idle worker kept its read
// lock for as long as its queue stayed empty. Sync takes the write side to
// pause the workers, so it could not proceed until every idle worker had been
// given something to do. The
// fix takes the read lock only after an item has been popped.
//
// want: ok
package main

import "sync"

type ResourceQuotaController struct {
	workerLock        sync.RWMutex
	queue             chan string
	missingUsageQueue chan string
	synced            int
}

func (rq *ResourceQuotaController) syncHandler(key string) {
	rq.synced++
}

// worker processes one queue. The work queues are channels here: Get is a
// receive and ShutDown is a close.
func (rq *ResourceQuotaController) worker(queue chan string) {
	for {
		key, ok := <-queue // blocks while the queue is empty
		if !ok {
			return
		}
		rq.workerLock.RLock()
		rq.syncHandler(key)
		rq.workerLock.RUnlock()
	}
}

// Sync pauses the workers while the monitors are resynced.
func (rq *ResourceQuotaController) Sync() {
	rq.workerLock.Lock()
	rq.synced = 0
	rq.workerLock.Unlock()
}

func main() {
	rq := &ResourceQuotaController{
		queue:             make(chan string, 1),
		missingUsageQueue: make(chan string, 1),
	}
	rq.missingUsageQueue <- "quota"

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		rq.worker(rq.queue)
	}()
	go func() {
		defer wg.Done()
		rq.worker(rq.missingUsageQueue)
	}()

	rq.Sync()

	// The controller stops. Nothing was ever added to the first queue.
	close(rq.queue)
	close(rq.missingUsageQueue)
	wg.Wait()
}
