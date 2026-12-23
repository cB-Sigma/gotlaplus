// etcd5509 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/5509
//
// remoteClient.acquire returns holding the client's read lock so the caller
// can use the connection. When it found the client already closed it
// returned ErrConnClosed but kept the read lock, and the caller, seeing an
// error, never released it. Client.Close drops its lock half way through and
// takes it again, so a Get that slipped into that window left Close waiting
// for the write lock for ever.
// The fix releases the read lock before returning the error.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

var ErrConnClosed = errors.New("grpc: the client connection is closing")

type Client struct {
	mu     sync.RWMutex
	cancel func()
}

func (c *Client) Close() {
	c.mu.Lock()
	c.cancel = nil
	c.mu.Unlock()
	// Close waits for the watcher, the lessor and the reconnect loop here,
	// then takes the lock again to drop the connection.
	c.mu.Lock()
	c.mu.Unlock()
}

type remoteClient struct {
	client *Client
	mu     sync.Mutex
}

// acquire gets the client's read lock; on success the caller must call
// release.
func (r *remoteClient) acquire() error {
	r.mu.Lock()
	r.client.mu.RLock()
	closed := r.client.cancel == nil
	r.mu.Unlock()
	if closed {
		r.client.mu.RUnlock()
		return ErrConnClosed
	}
	return nil
}

func (r *remoteClient) release() {
	r.client.mu.RUnlock()
}

type kv struct {
	rc *remoteClient
}

func (kv *kv) Get() error {
	if err := kv.rc.acquire(); err != nil {
		return err
	}
	// Issue the RPC, then release the connection.
	kv.rc.release()
	return nil
}

func main() {
	c := &Client{cancel: func() {}}
	kv := &kv{rc: &remoteClient{client: c}}

	getDone := make(chan struct{})
	go func() {
		_ = kv.Get()
		close(getDone)
	}()

	c.Close()
	<-getDone
}
