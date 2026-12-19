// Package grpcc0be94ab models a data race on the transport field of
// grpc-go's client connection.
//
//	Upstream: https://github.com/grpc/grpc-go/commit/0be94ab3f591b9b6ba5b3c5702c0701e92b4bc28
//	Kind:     data race (a field read after the mutex was released)
//
// Conn.Wait checks under the connection mutex whether the connection is
// ready and, if so, returns its transport. It unlocked the mutex first and
// read the transport field afterwards. The goroutine that reconnects
// replaces that field while holding the mutex, so the read could overlap
// the write. The fix copies the field into a local variable before
// unlocking.
package grpcc0be94ab

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model has an RPC ask a ready connection for its transport while the
// connection is being re-established.
func Model(fixed bool) func() {
	return func() {
		transport := race.New("cc.transport")
		mu := tla.NewMutex("cc.mu")
		ready := tla.NewVar("cc.state == Ready", false)

		// resetTransport installs a freshly created transport.
		resetTransport := func() {
			mu.Lock()
			ready.Store(true)
			transport.Write()
			mu.Unlock()
		}

		// The first connection is up before anything else happens.
		resetTransport()

		tla.GoNamed("reconnect", func() {
			// The old transport failed; a new one replaces it.
			resetTransport()
		})

		tla.GoNamed("Wait", func() {
			mu.Lock()
			if !ready.Load() {
				mu.Unlock()
				return
			}
			if fixed {
				transport.Read()
				mu.Unlock()
				return
			}
			mu.Unlock()
			transport.Read()
		})
	}
}
