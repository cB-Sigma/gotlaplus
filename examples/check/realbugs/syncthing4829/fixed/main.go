// syncthing4829 reproduces a deadlock that was fixed in Syncthing.
//
// Upstream: https://github.com/syncthing/syncthing/pull/4829
//
// In the NAT mapping code, clearAddresses write-locked the mapping,
// collected the addresses it had removed and called notify to tell
// subscribers. notify read-locks the same mutex, which can never succeed
// while the caller holds the write lock, so removing a mapping that had any
// external address hung. The fix unlocks the mapping before calling notify.
//
// want: ok
package main

import "sync"

type Mapping struct {
	extAddresses map[string]string
	subscribers  int
	mut          sync.RWMutex
}

func (m *Mapping) notify(removed []string) {
	m.mut.RLock()
	for i := 0; i < m.subscribers; i++ {
		// subscriber(m, added, removed)
	}
	m.mut.RUnlock()
}

func (m *Mapping) clearAddresses() {
	m.mut.Lock()
	var removed []string
	for id, addr := range m.extAddresses {
		removed = append(removed, addr)
		delete(m.extAddresses, id)
	}
	m.mut.Unlock()
	if len(removed) > 0 {
		m.notify(removed)
	}
}

type Service struct {
	mappings []*Mapping
	mut      sync.RWMutex
}

func (s *Service) RemoveMapping(mapping *Mapping) {
	s.mut.Lock()
	defer s.mut.Unlock()
	for _, existing := range s.mappings {
		if existing == mapping {
			mapping.clearAddresses()
		}
	}
	s.mappings = nil
}

func main() {
	mapping := &Mapping{extAddresses: map[string]string{"NAT-PMP": "192.168.0.1:1024"}}
	s := &Service{mappings: []*Mapping{mapping}}
	s.RemoveMapping(mapping)
}
