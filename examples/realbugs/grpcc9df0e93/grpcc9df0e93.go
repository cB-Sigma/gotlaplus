// Package grpcc9df0e93 models a data race on the stream quota pool of
// grpc-go's HTTP/2 client transport.
//
//	Upstream: https://github.com/grpc/grpc-go/commit/9df0e935c037988e64e30498b6ecf3c7a99411a2
//	Kind:     data race (a field assigned after the mutex was released)
//
// The transport has no stream quota pool until the server first announces
// a limit on concurrent streams. handleSettings checked under the transport
// mutex whether the pool existed, unlocked, and then created and assigned
// it. NewStream looks at the same field under the mutex to decide whether
// it has to wait for quota, so its read could overlap that assignment. The
// fix creates the pool before the mutex is released.
package grpcc9df0e93

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model receives the first SETTINGS frame with a stream limit while an RPC
// is opening a stream.
func Model(fixed bool) func() {
	return func() {
		streamsQuota := race.New("t.streamsQuota")
		mu := tla.NewMutex("t.mu")
		maxStreams := tla.NewVar("t.maxStreams", 0)

		tla.GoNamed("handleSettings", func() {
			mu.Lock()
			streamsQuota.Read() // reset := t.streamsQuota != nil; it is nil
			if fixed {
				streamsQuota.Write()
			}
			maxStreams.Store(100)
			mu.Unlock()
			if !fixed {
				streamsQuota.Write()
			}
		})

		tla.GoNamed("NewStream", func() {
			mu.Lock()
			streamsQuota.Read() // checkStreamsQuota := t.streamsQuota != nil
			mu.Unlock()
		})
	}
}
