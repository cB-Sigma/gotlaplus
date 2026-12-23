// kubernetesc6d8f2dd reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/6d8f2dddec9b2693fce1488c61fd60e3b2212ded
//
// The federation cluster controller keeps maps of known clusters and their
// clients. The cluster informer's add and delete handlers update those maps
// from the informer goroutine, and UpdateClusterStatus, which runs
// periodically in another goroutine, reads and updates the same maps. There
// was no lock at all.
//
// want: data race
package main

type ClusterController struct {
	clusterKubeClientMap map[string]string
}

func (cc *ClusterController) addToClusterSet(name string) {
	cc.clusterKubeClientMap[name] = "client for " + name
}

func (cc *ClusterController) delFromClusterSet(name string) {
	delete(cc.clusterKubeClientMap, name)
}

func (cc *ClusterController) UpdateClusterStatus(clusters []string) {
	for _, name := range clusters {
		// Add clusters it has not seen yet.
		if _, found := cc.clusterKubeClientMap[name]; !found {
			cc.addToClusterSet(name)
		}
		// Look up the client to query the cluster's status.
		_ = cc.clusterKubeClientMap[name]
	}
}

func main() {
	cc := &ClusterController{clusterKubeClientMap: map[string]string{}}

	// The informer sees the cluster come and go.
	go func() {
		cc.addToClusterSet("c1")
		cc.delFromClusterSet("c1")
	}()

	cc.UpdateClusterStatus([]string{"c1"})
}
