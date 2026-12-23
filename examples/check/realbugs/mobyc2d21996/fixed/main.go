// mobyc2d21996 reproduces a data race that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/2d21996eec8d3e6100f19fa0d0fa7adad25285ca
//
// The volume store kept its volumes in a map guarded by a mutex. Increment
// and Decrement took the mutex, but Count and List read the map without it,
// so a lookup could run while another goroutine was inserting.
// The fix takes the mutex in Count and List as well.
//
// want: ok
package main

import "sync"

type volumeCounter struct {
	count int
}

type volumeStore struct {
	vols map[string]*volumeCounter
	mu   sync.Mutex
}

func (s *volumeStore) Increment(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	vc, exists := s.vols[name]
	if !exists {
		s.vols[name] = &volumeCounter{count: 1}
		return
	}
	vc.count++
}

func (s *volumeStore) Count(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	vc, exists := s.vols[name]
	if !exists {
		return 0
	}
	return vc.count
}

func main() {
	s := &volumeStore{vols: make(map[string]*volumeCounter)}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.Increment("data")
	}()
	go func() {
		defer wg.Done()
		s.Count("data")
	}()
	wg.Wait()
}
