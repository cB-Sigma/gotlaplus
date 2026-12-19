// Package etcdc5ee85be models a data race on the progress map of etcd's
// watch server.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/5ee85bea7ca62fe4bf4ab5866ff9862abb42a6bc
//	Kind:     data race (a map shared by a stream's receive and send loops)
//
// Each server watch stream runs a receive loop and a send loop. The stream
// keeps a map of the watch ids that may need a progress notification. The
// receive loop deleted an id from it when the client cancelled a watch,
// and the send loop looked ids up and cleared their flag whenever it sent
// events, with nothing guarding the map. The fix adds a mutex and takes it
// around both accesses.
package etcdc5ee85be

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one cancel request arriving while one watch response is sent.
func Model(fixed bool) func() {
	return func() {
		progress := race.New("serverWatchStream.progress")
		mu := tla.NewMutex("serverWatchStream.mu")

		lock := func() {
			if fixed {
				mu.Lock()
			}
		}
		unlock := func() {
			if fixed {
				mu.Unlock()
			}
		}

		tla.GoNamed("recvLoop", func() {
			// cancel request: delete(sws.progress, id)
			lock()
			progress.Write()
			unlock()
		})

		tla.GoNamed("sendLoop", func() {
			// events sent: if the id is tracked, clear its flag
			lock()
			progress.Read()
			progress.Write()
			unlock()
		})
	}
}
