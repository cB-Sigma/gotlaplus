// mobycabfdaca reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/abfdaca3f86d7951693697fbd849078d6b406478
//
// LogEvent appended every event to the server's events slice, and the events
// API handler read the same slice to replay history, neither under a lock.
// An event logged while a client was asking for past events raced with that
// read. The fix turns the server's mutex into a read-write mutex and goes
// through AddEvent and GetEvents, which take it.
//
// want: ok
package main

import "sync"

type Server struct {
	sync.RWMutex
	events []string
}

func (srv *Server) AddEvent(action string) {
	srv.Lock()
	defer srv.Unlock()
	srv.events = append(srv.events, action)
}

func (srv *Server) GetEvents() []string {
	srv.RLock()
	defer srv.RUnlock()
	return srv.events
}

func (srv *Server) LogEvent(action string) {
	srv.AddEvent(action)
}

// getEvents replays the history to a client.
func (srv *Server) getEvents() int {
	sent := 0
	for range srv.GetEvents() {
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
