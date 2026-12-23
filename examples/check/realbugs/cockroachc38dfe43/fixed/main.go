// cockroachc38dfe43 reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/38dfe4326de2a1c4d2881f227b94923017d95ce7
//
// A storage test installed a global command filter and deferred two things:
// first stopping the test store, then resetting the filter to nil. Deferred
// calls run last in, first out, so the filter was cleared while the store was
// still running, and a command that was still executing read the global at
// the same time.
// The fix swaps the two defers, so the store is stopped before the filter is
// cleared.
//
// want: ok
package main

import "sync"

// TestingCommandFilter may be set by tests to intercept commands.
var TestingCommandFilter func() error

type Store struct {
	stopper sync.WaitGroup
}

func (s *Store) Stop() {
	s.stopper.Wait()
}

func (s *Store) executeCmd() error {
	defer s.stopper.Done()
	if filter := TestingCommandFilter; filter != nil {
		return filter()
	}
	return nil
}

func main() {
	store := &Store{}
	TestingCommandFilter = func() error { return nil }
	defer func() { TestingCommandFilter = nil }()
	defer store.Stop()

	// A command is still in flight when the test body returns.
	store.stopper.Add(1)
	go store.executeCmd()
}
