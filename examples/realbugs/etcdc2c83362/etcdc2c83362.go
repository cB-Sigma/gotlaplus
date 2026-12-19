// Package etcdc2c83362 models a data race in the reconnection logic of
// etcd's v3 KV client.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/2c83362e63e6b796ea988442483673056c567455
//	Kind:     data race (a field read before the lock that guards its writes is taken)
//
// When a request failed, switchRemote passed the KV's current connection to
// the client's retryConnection and only afterwards took the KV mutex to
// install the new connection. Two requests failing together could have one
// reading kv.conn, outside the mutex, while the other was writing it. The
// fix takes the mutex at the top of switchRemote, so the read, the redial
// and the write happen under it.
package etcdc2c83362

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is two requests that both see the connection fail and call
// switchRemote.
func Model(fixed bool) func() {
	return func() {
		conn := race.New("kv.conn")
		kvMu := tla.NewMutex("kv.mu")
		clientMu := tla.NewMutex("Client.mu")

		switchRemote := func() {
			if fixed {
				kvMu.Lock()
				defer kvMu.Unlock()
			}
			conn.Read() // argument of retryConnection
			clientMu.Lock()
			clientMu.Unlock()
			if !fixed {
				kvMu.Lock()
				defer kvMu.Unlock()
			}
			conn.Write()
		}

		tla.GoNamed("request 1", switchRemote)
		tla.GoNamed("request 2", switchRemote)
	}
}
