// Package kubernetesc6d8f2dd models a data race in the federation cluster
// controller.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/6d8f2dddec9b2693fce1488c61fd60e3b2212ded
//	Kind:     data race (maps shared by two goroutines without a lock)
//
// The controller keeps maps of known clusters, their clients and their last
// status. The cluster informer's add and delete handlers update those maps
// from the informer goroutine, and UpdateClusterStatus, which runs
// periodically in another goroutine, reads and updates the same maps. There
// was no lock at all. The fix adds a RWMutex and takes it around each access.
package kubernetesc6d8f2dd

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs the informer's add and delete handlers for one cluster against
// one pass of UpdateClusterStatus. With fixed true every access to the client
// map is made under the controller's mutex.
func Model(fixed bool) func() {
	return func() {
		clients := race.New("clusterKubeClientMap")
		mu := tla.NewRWMutex("ClusterController.mu")

		write := func() {
			if fixed {
				mu.Lock()
			}
			clients.Write()
			if fixed {
				mu.Unlock()
			}
		}
		read := func() {
			if fixed {
				mu.RLock()
			}
			clients.Read()
			if fixed {
				mu.RUnlock()
			}
		}

		tla.GoNamed("informer", func() {
			write() // addToClusterSet
			write() // delFromClusterSet
		})

		// UpdateClusterStatus
		write() // add clusters it has not seen yet
		read()  // look up the client to query the cluster's status
	}
}
