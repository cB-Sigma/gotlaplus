// etcdc2c83362 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/2c83362e63e6b796ea988442483673056c567455
//
// When a request of the v3 KV client failed, switchRemote passed the KV's
// current connection to the client's retryConnection and only afterwards
// took the KV mutex to install the new connection. Two requests failing
// together could have one reading kv.conn, outside the mutex, while the
// other was writing it.
// The fix takes the mutex at the top of switchRemote, so the read, the
// redial and the write happen under it.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

type ClientConn struct {
	id int
}

type Client struct {
	mu   sync.RWMutex
	conn *ClientConn
}

// retryConnection redials unless another caller has already replaced
// oldConn.
func (c *Client) retryConnection(oldConn *ClientConn, err error) *ClientConn {
	c.mu.Lock()
	defer c.mu.Unlock()
	if oldConn != c.conn {
		return c.conn
	}
	c.conn = &ClientConn{id: oldConn.id + 1}
	return c.conn
}

type kv struct {
	c *Client

	mu   sync.Mutex
	conn *ClientConn
}

func (kv *kv) switchRemote(prevErr error) {
	kv.mu.Lock()
	defer kv.mu.Unlock()

	newConn := kv.c.retryConnection(kv.conn, prevErr)
	kv.conn = newConn
}

func main() {
	conn := &ClientConn{id: 1}
	kv := &kv{c: &Client{conn: conn}, conn: conn}
	errHalted := errors.New("connection halted")

	// Two requests see the connection fail at the same time.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			kv.switchRemote(errHalted)
		}()
	}
	wg.Wait()
}
