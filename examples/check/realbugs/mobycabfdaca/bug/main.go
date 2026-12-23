// mobycabfdaca reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/abfdaca3f86d7951693697fbd849078d6b406478
//
// LogEvent appended every event to the server's events slice, and the events
// API handler read the same slice to replay history, neither under a lock.
// An event logged while a client was asking for past events raced with that
// read.
//
// want: data race
package main

import "sync"

type Server struct {
	sync.Mutex
	events []string
}

func (srv *Server) LogEvent(action string) {
	srv.events = append(srv.events, action)
}

// getEvents replays the history to a client.
func (srv *Server) getEvents() int {
	sent := 0
	for range srv.events {
		sent++
	}
	return sent
}

func main() {
	srv := &Server{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		srv.LogEvent("create")
	}()
	go func() {
		defer wg.Done()
		srv.getEvents()
	}()
	wg.Wait()
}
