// Package grpc1275 models a stream reader left blocked by CloseStream in
// grpc-go's HTTP/2 client transport.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1275
//	Kind:     goroutine leak (a reader nobody wakes up)
//
// Stream.Read blocks until something is put into the stream's receive
// buffer. CloseStream removed the stream from the transport without putting
// anything there, so a Read that was already in flight was never woken. The
// fix writes the closing error into the receive buffer before deleting the
// stream, which makes the pending Read return that error.
package grpc1275

import "github.com/cB-Sigma/gotlaplus/tla"

// Model closes a stream while another goroutine is reading from it.
func Model(fixed bool) func() {
	return func() {
		// The real receive buffer is unbounded; one slot is enough for
		// the single message this model ever writes.
		recvBuffer := tla.NewChan[string]("stream.recvBuffer", 1)
		readDone := tla.NewChan[struct{}]("readDone", 0)

		tla.GoNamed("reader", func() {
			recvBuffer.Recv() // Stream.Read
			readDone.Close()
		})

		// CloseStream
		if fixed {
			recvBuffer.Send("client connection is closing")
		}

		// The caller waits for the reader, but not for ever.
		tla.Select(
			readDone.OnRecv(func(struct{}, bool) {}),
			tla.Default(func() {}), // timed out
		)
	}
}
