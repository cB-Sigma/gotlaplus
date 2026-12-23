// grpc1814 reproduces a data race that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1814
//
// A client stream's headerChan is closed once the response headers are in,
// and from then on the header fields, recvCompress among them, are read
// without a lock. Closing a stream that has no headers yet also closes
// headerChan and marks the headers as done. operateHeaders skipped the rest
// of the header handling in that case but still assigned recvCompress first,
// under a reader that had just been released. The fix moves the assignment
// inside the "headers not done yet" branch.
//
// want: ok
package main

import "sync"

type Stream struct {
	mu           sync.Mutex
	headerChan   chan struct{}
	headerDone   bool
	recvCompress string
}

// RecvCompress waits for the headers and returns the compression in use.
func (s *Stream) RecvCompress() string {
	<-s.headerChan
	return s.recvCompress
}

// operateHeaders handles the response headers of the stream.
func operateHeaders(s *Stream, encoding string) {
	s.mu.Lock()
	if !s.headerDone {
		s.recvCompress = encoding
		close(s.headerChan)
		s.headerDone = true
	}
	s.mu.Unlock()
}

func CloseStream(s *Stream) {
	s.mu.Lock()
	if !s.headerDone {
		close(s.headerChan)
		s.headerDone = true
	}
	s.mu.Unlock()
}

func main() {
	s := &Stream{headerChan: make(chan struct{})}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		operateHeaders(s, "gzip")
	}()
	go func() {
		defer wg.Done()
		CloseStream(s)
	}()
	go func() {
		defer wg.Done()
		s.RecvCompress()
	}()
	wg.Wait()
}
