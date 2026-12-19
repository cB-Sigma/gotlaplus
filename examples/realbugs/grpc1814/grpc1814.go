// Package grpc1814 models a data race on a client stream's compression
// field in grpc-go's HTTP/2 client transport.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1814
//	Kind:     data race (a field written after its "ready" channel was closed)
//
// A stream's headerChan is closed once the response headers are in, and
// from then on the header fields, recvCompress among them, are read without
// a lock. Closing a stream that has no headers yet also closes headerChan
// and marks the headers as done. operateHeaders skipped the rest of the
// header handling in that case, but it still assigned recvCompress first,
// so headers arriving while the stream was being closed were written under
// a reader that had just been released. The fix moves the assignment inside
// the "headers not done yet" branch.
package grpc1814

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model delivers the response headers while the stream is being closed and
// an RPC is waiting to learn the compression in use.
func Model(fixed bool) func() {
	return func() {
		recvCompress := race.New("s.recvCompress")
		mu := tla.NewMutex("s.mu")
		headerDone := tla.NewVar("s.headerDone", false)
		headerChan := tla.NewChan[struct{}]("s.headerChan", 0)

		tla.GoNamed("operateHeaders", func() {
			mu.Lock()
			if !fixed {
				recvCompress.Write()
			}
			if !headerDone.Load() {
				if fixed {
					recvCompress.Write()
				}
				headerChan.Close()
				headerDone.Store(true)
			}
			mu.Unlock()
		})

		tla.GoNamed("CloseStream", func() {
			mu.Lock()
			if !headerDone.Load() {
				headerChan.Close()
				headerDone.Store(true)
			}
			mu.Unlock()
		})

		tla.GoNamed("RecvCompress", func() {
			headerChan.Recv()
			recvCompress.Read()
		})
	}
}
