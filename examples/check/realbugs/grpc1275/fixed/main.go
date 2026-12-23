// grpc1275 reproduces a goroutine leak that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1275
//
// Stream.Read blocks until something is put into the stream's receive
// buffer. CloseStream in the HTTP/2 client transport removed the stream
// without putting anything there, so a Read that was already in flight was
// never woken. The fix writes the closing error into the receive buffer
// before deleting the stream.
//
// want: ok
package main

import (
	"errors"
	"time"
)

type Stream struct {
	id int
	// buf stands for the unbounded receive buffer; one slot is enough for
	// the single item ever written here.
	buf chan error
}

func (s *Stream) Read() error {
	return <-s.buf
}

type http2Client struct {
	activeStreams map[int]*Stream
}

func (t *http2Client) CloseStream(s *Stream, err error) {
	s.buf <- err
	delete(t.activeStreams, s.id)
}

func main() {
	s := &Stream{id: 1, buf: make(chan error, 1)}
	t := &http2Client{activeStreams: map[int]*Stream{1: s}}
	readDone := make(chan struct{})
	go func() {
		s.Read()
		close(readDone)
	}()

	t.CloseStream(s, errors.New("client connection is closing"))

	// The caller waits for the reader, but not for ever.
	select {
	case <-readDone:
	case <-time.After(time.Second):
	}
}
