// Package moby7559 models a missing unlock in Docker's userland UDP proxy.
//
//	Upstream: https://github.com/moby/moby/pull/7559
//	Kind:     deadlock (a mutex is not released before continuing a loop)
//
// For every datagram the proxy takes the connection tracking lock and, for a
// new client, dials the backend. When the dial failed the loop went on to the
// next datagram without unlocking, and locked the same mutex again at the top
// of the loop. The fix unlocks before the continue.
package moby7559

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is the proxy loop handling two datagrams from new clients. With
// fixed true the failed dial path unlocks.
func Model(fixed bool) func() {
	return func() {
		connTrack := tla.NewMutex("connTrack")

		for datagram := 0; datagram < 2; datagram++ {
			connTrack.Lock()
			if dialFailed := tla.Choose(false, true); dialFailed {
				if fixed {
					connTrack.Unlock()
				}
				continue
			}
			// Remember the new connection, then forward the datagram.
			connTrack.Unlock()
		}
	}
}
