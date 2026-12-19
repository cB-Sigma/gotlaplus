// Package kubernetes30872 models a lock-order deadlock in the federation
// controllers' federated informer.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/30872
//	Kind:     deadlock (two locks taken in opposite orders)
//
// The cluster informer's controller pops items from its DeltaFIFO and runs
// the handler with the queue lock held; the handler for a new cluster,
// addCluster, takes the federated informer's lock. ClustersSynced went the
// other way: it took the federated informer's lock and then asked the
// controller HasSynced, which takes the queue lock. A reconcile that checked
// for sync while a cluster was being added deadlocked with the controller.
// The fix stops holding the informer lock while calling HasSynced.
package kubernetes30872

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one Pop that adds a cluster against one reconcile that checks
// whether the clusters are synced. With fixed true ClustersSynced no longer
// takes the informer lock.
func Model(fixed bool) func() {
	return func() {
		informerLock := tla.NewMutex("federatedInformer")
		queueLock := tla.NewRWMutex("deltaFIFO")

		addCluster := func() {
			informerLock.Lock()
			informerLock.Unlock()
		}

		hasSynced := func() {
			queueLock.Lock()
			queueLock.Unlock()
		}

		clustersSynced := func() {
			if !fixed {
				informerLock.Lock()
				defer informerLock.Unlock()
			}
			hasSynced()
		}

		// Start: the controller is launched with the informer lock held.
		informerLock.Lock()
		tla.GoNamed("clusterController", func() {
			// Pop runs the handler under the queue lock.
			queueLock.Lock()
			addCluster()
			queueLock.Unlock()
		})
		informerLock.Unlock()

		tla.GoNamed("reconcile", clustersSynced)
	}
}
