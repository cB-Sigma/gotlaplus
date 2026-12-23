// etcd6708 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/6708
//
// With the PrioritizeLeader endpoint selection mode, the v2 HTTP client's
// Sync took the cluster client's write lock and then called SetEndpoints,
// which asked the members API for the leader. That request went out through
// the same client, whose Do method takes the read lock, so Sync blocked on
// itself.
//
// want: deadlock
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
	c.endpoints = eps
	c.pinned = 0
	if c.selectionMode == EndpointSelectionPrioritizeLeader {
		leader := c.getLeaderEndpoint()
		for i, ep := range c.endpoints {
			if ep == leader {
				c.pinned = i
			}
		}
	}
}

func (c *httpClusterClient) Sync() {
	// The members API reports the cluster's current endpoints.
	eps := []string{"http://a:2379", "http://b:2379"}

	c.Lock()
	defer c.Unlock()
	c.SetEndpoints(eps)
}

func main() {
	c := &httpClusterClient{
		endpoints:     []string{"http://a:2379"},
		selectionMode: EndpointSelectionPrioritizeLeader,
	}
	c.Sync()
}
