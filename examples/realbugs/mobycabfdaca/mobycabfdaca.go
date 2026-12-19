// Package mobycabfdaca models a data race on the event history of an early
// Docker server.
//
//	Upstream: https://github.com/moby/moby/commit/abfdaca3f86d7951693697fbd849078d6b406478
//	Kind:     data race (a slice is appended to and read without a lock)
//
// LogEvent appended every event to the server's events slice, and the events
// API handler read the same slice to replay history, neither under a lock.
// An event logged while a client was asking for past events raced with that
// read. The fix turns the server's mutex into a read-write mutex and goes
// through AddEvent and GetEvents, which take it.
package mobycabfdaca

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model logs one event while one client reads the history.
func Model(fixed bool) func() {
	return func() {
		events := race.New("srv.events")
		mu := tla.NewRWMutex("srv")

		var wg tla.WaitGroup
		wg.Go(func() { // LogEvent
			if fixed {
				mu.Lock()
				defer mu.Unlock()
			}
			events.Write()
		})
		wg.Go(func() { // getEvents
			if fixed {
				mu.RLock()
				defer mu.RUnlock()
			}
			events.Read()
		})
		wg.Wait()
	}
}
