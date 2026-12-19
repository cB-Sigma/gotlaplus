// Package etcd5509 models a leaked read lock in the etcd v3 client.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/5509
//	Kind:     deadlock (a read lock is never released on an error path)
//
// remoteClient.acquire returns holding the client's read lock so the caller
// can use the connection. When it found the client already closed it
// returned ErrConnClosed but kept the read lock, and the caller, seeing an
// error, never released it. Client.Close drops its lock half way through
// and takes it again, so a Get that slipped into that window left Close
// waiting for the write lock for ever. The fix releases the read lock before
// returning the error.
package etcd5509

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one KV.Get against a client that is being closed.
func Model(fixed bool) func() {
	return func() {
		clientMu := tla.NewRWMutex("client.mu")
		remoteMu := tla.NewMutex("remote.mu")
		open := tla.NewVar("client open", true) // client.cancel != nil
		getDone := tla.NewChan[struct{}]("getDone", 0)

		// acquire reports whether it succeeded. On success the caller
		// holds client.mu for reading.
		acquire := func() bool {
			if !fixed {
				clientMu.RLock()
				closed := !open.Load()
				remoteMu.Lock()
				remoteMu.Unlock()
				if closed {
					return false // the read lock is still held
				}
				return true
			}
			remoteMu.Lock()
			clientMu.RLock()
			closed := !open.Load()
			remoteMu.Unlock()
			if closed {
				clientMu.RUnlock()
				return false
			}
			return true
		}

		tla.GoNamed("get", func() {
			if acquire() {
				// Issue the RPC, then release the connection.
				clientMu.RUnlock()
			}
			getDone.Close()
		})

		// Client.Close
		clientMu.Lock()
		open.Store(false)
		clientMu.Unlock()
		// Close waits for the watcher, the lessor and the reconnect
		// loop here, then takes the lock again to drop the connection.
		clientMu.Lock()
		clientMu.Unlock()

		getDone.Recv()
	}
}
