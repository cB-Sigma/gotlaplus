// etcdcae062a0 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/ae062a0825a4100d0cf9ac7c8bb0fa1ca69c6814
//
// Sync refreshes the v2 cluster client's endpoint list from the members API.
// It took the client's write lock first and then listed the members, but the
// members API sends its request through that same client, whose Do method
// takes the read lock to pick an endpoint. Sync therefore blocked on itself.
// The fix lists the members first and takes the write lock only to install
// the new endpoints.
//
// want: ok
package main

import "sync"

type httpClusterClient struct {
	sync.RWMutex
	endpoints []string
}

// Do copies the endpoints under the read lock and then tries them.
func (c *httpClusterClient) Do() []string {
	c.RLock()
	eps := c.endpoints
	c.RUnlock()
	return eps
}

type membersAPI struct {
	client *httpClusterClient
}

// List asks the cluster for its members through the client.
func (m *membersAPI) List() []string {
	m.client.Do()
	return []string{"a", "b"}
}

func (c *httpClusterClient) Sync() {
	mAPI := &membersAPI{client: c}
	ms := mAPI.List()
	c.Lock()
	defer c.Unlock()
	c.endpoints = ms
}

func main() {
	c := &httpClusterClient{endpoints: []string{"a"}}
	c.Sync()
}
