// etcd6708 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/6708
//
// With the PrioritizeLeader endpoint selection mode, the v2 HTTP client's
// Sync took the cluster client's write lock and then called SetEndpoints,
// which asked the members API for the leader. That request went out through
// the same client, whose Do method takes the read lock, so Sync blocked on
// itself.
// The fix looks the leader up through a private copy of the client before
// taking the write lock, and only installs the result under the lock.
//
// want: ok
package main

import "sync"

const (
	EndpointSelectionRandom = iota
	EndpointSelectionPrioritizeLeader
)

type httpClusterClient struct {
	sync.RWMutex
	endpoints     []string
	pinned        int
	selectionMode int
}

// Do sends one HTTP request to the pinned endpoint.
func (c *httpClusterClient) Do() string {
	c.RLock()
	ep := c.endpoints[c.pinned]
	c.RUnlock()
	return ep
}

// getLeaderEndpoint asks the members API, through c, which endpoint is the
// leader.
func (c *httpClusterClient) getLeaderEndpoint() string {
	return c.Do()
}

func (c *httpClusterClient) SetEndpoints(eps []string) {
	pinned := 0
	if c.selectionMode == EndpointSelectionPrioritizeLeader {
		// Ask through a copy, so the request does not need c's lock.
		clientCopy := &httpClusterClient{endpoints: eps}
		leader := clientCopy.getLeaderEndpoint()
		for i, ep := range eps {
			if ep == leader {
				pinned = i
			}
		}
	}

	c.Lock()
	defer c.Unlock()
	c.endpoints = eps
	c.pinned = pinned
}

func (c *httpClusterClient) Sync() {
	// The members API reports the cluster's current endpoints.
	eps := []string{"http://a:2379", "http://b:2379"}

	c.SetEndpoints(eps)
}

func main() {
	c := &httpClusterClient{
		endpoints:     []string{"http://a:2379"},
		selectionMode: EndpointSelectionPrioritizeLeader,
	}
	c.Sync()
}
