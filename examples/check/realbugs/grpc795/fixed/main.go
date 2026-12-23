// grpc795 reproduces a deadlock that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/795
//
// Server.GracefulStop takes the server mutex and returns early if the server
// is already draining. On that early return the code called Lock a second
// time instead of Unlock, so a second GracefulStop blocked on a mutex its
// own goroutine held. The fix is the one-word change to Unlock.
//
// want: ok
package main

import "sync"

type Server struct {
	mu    sync.Mutex
	drain bool
	conns int
}

func (s *Server) Serve() {
	s.mu.Lock()
	s.conns++
	s.mu.Unlock()
}

func (s *Server) GracefulStop() {
	s.mu.Lock()
	if s.drain {
		s.mu.Unlock()
		return
	}
	s.drain = true
	s.mu.Unlock()
}

func main() {
	s := &Server{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.Serve()
	}()
	s.GracefulStop()
	s.GracefulStop()
	wg.Wait()
}
