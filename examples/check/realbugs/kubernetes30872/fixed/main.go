// kubernetes30872 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/30872
//
// The federated informer's cluster controller pops items from its DeltaFIFO
// and runs the handler with the queue lock held; the handler for a new
// cluster, addCluster, takes the federated informer's lock. ClustersSynced
// went the other way: it took the federated informer's lock and then asked
// the controller HasSynced, which takes the queue lock. A reconcile that
// checked for sync while a cluster was being added deadlocked with the
// controller. The fix stops holding the informer lock while calling
// HasSynced.
//
// want: ok
package main

import "sync"

type DeltaFIFO struct {
	lock      sync.RWMutex
	populated bool
}

// Pop runs process on the next item with the queue lock held.
func (f *DeltaFIFO) Pop(process func(cluster string)) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.populated = true
	process("cluster-1")
}

func (f *DeltaFIFO) HasSynced() bool {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.populated
}

type federatedInformerImpl struct {
	sync.Mutex
	queue    *DeltaFIFO
	clusters map[string]bool
}

func (f *federatedInformerImpl) addCluster(cluster string) {
	f.Lock()
	defer f.Unlock()
	f.clusters[cluster] = true
}

// ClustersSynced reports whether the cluster list has been fetched.
func (f *federatedInformerImpl) ClustersSynced() bool {
	return f.queue.HasSynced()
}

func (f *federatedInformerImpl) Start(wg *sync.WaitGroup) {
	f.Lock()
	defer f.Unlock()
	wg.Add(1)
	// The cluster controller.
	go func() {
		defer wg.Done()
		f.queue.Pop(f.addCluster)
	}()
}

func main() {
	f := &federatedInformerImpl{
		queue:    &DeltaFIFO{},
		clusters: map[string]bool{},
	}
	var wg sync.WaitGroup
	f.Start(&wg)

	// A reconcile checks whether the clusters are synced.
	f.ClustersSynced()
	wg.Wait()
}
